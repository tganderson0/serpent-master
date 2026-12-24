package jellyfin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/jackc/pgx/v5"

	"serpentmaster/internal/auth"
	"serpentmaster/internal/database/generated"
)

const connectionPath = "/api/v1/jellyfin"
const idPattern = "^(?:[a-fA-F0-9]{32}|[a-fA-F0-9]{8}(?:-[a-fA-F0-9]{4}){3}-[a-fA-F0-9]{12})$"

var itemID = regexp.MustCompile(idPattern)

type Service struct {
	queries  *generated.Queries
	accounts *auth.Service
	servers  []string
	client   *http.Client
}

func New(queries *generated.Queries, accounts *auth.Service, allowed string) (*Service, error) {
	s := &Service{queries: queries, accounts: accounts, servers: []string{}}
	for _, entry := range strings.Split(allowed, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		base, err := url.Parse(entry)
		if err != nil || (base.Scheme != "https" && base.Scheme != "http") ||
			base.Hostname() == "" || base.User != nil || base.RawQuery != "" || base.ForceQuery ||
			strings.Contains(entry, "#") {
			return nil, errors.New("JELLYFIN_SERVERS must contain HTTP(S) base URLs without credentials, queries, or fragments")
		}
		s.servers = append(s.servers, strings.TrimRight(base.String(), "/"))
	}

	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.ResponseHeaderTimeout = 5 * time.Second
	s.client = &http.Client{
		Transport: transport,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	return s, nil
}

type settingsResponse struct {
	Body struct {
		Servers   []string `json:"servers"`
		ServerURL string   `json:"server_url"`
	}
}

type connectInput struct {
	Body struct {
		ServerURL string `json:"server_url" maxLength:"2048"`
		Username  string `json:"username" minLength:"1" maxLength:"256"`
		Password  string `json:"password" maxLength:"1024" writeOnly:"true"`
	}
}

type tracksInput struct {
	Search string `query:"search" maxLength:"150"`
	Offset int    `query:"offset" minimum:"0" maximum:"2147483647"`
}

type Track struct {
	ID       string `json:"id"`
	Kind     string `json:"kind" enum:"song,playlist"`
	Name     string `json:"name"`
	Artist   string `json:"artist"`
	Album    string `json:"album"`
	HasCover bool   `json:"has_cover"`
	coverID  string
}

type tracksResponse struct {
	Body struct {
		Tracks     []Track `json:"tracks"`
		NextOffset *int    `json:"next_offset"`
	}
}

type MediaPath struct {
	ID string `path:"id" pattern:"^(?:[a-fA-F0-9]{32}|[a-fA-F0-9]{8}(?:-[a-fA-F0-9]{4}){3}-[a-fA-F0-9]{12})$"`
}

type playlistInput struct {
	MediaPath
	Offset int `query:"offset" minimum:"0" maximum:"2147483647"`
}

type coverResponse struct {
	ContentType    string `header:"Content-Type"`
	NoSniff        string `header:"X-Content-Type-Options"`
	ResourcePolicy string `header:"Cross-Origin-Resource-Policy"`
	Body           []byte
}

type streamInput struct {
	MediaPath
	Range string `header:"Range" maxLength:"128"`
}

func Register(api huma.API, service *Service) {
	if service == nil {
		service = &Service{accounts: &auth.Service{}}
	}
	huma.Register(api, huma.Operation{
		OperationID: "get-jellyfin-settings", Method: http.MethodGet, Path: connectionPath,
		Errors: []int{401},
	}, service.settings)
	huma.Register(api, huma.Operation{
		OperationID: "connect-jellyfin", Method: http.MethodPut, Path: connectionPath,
		MaxBodyBytes: 16 << 10, Errors: []int{400, 401, 403, 502},
	}, service.connect)
	huma.Register(api, huma.Operation{
		OperationID: "disconnect-jellyfin", Method: http.MethodDelete, Path: connectionPath,
		DefaultStatus: http.StatusNoContent, Errors: []int{401},
	}, service.disconnect)
	huma.Register(api, huma.Operation{
		OperationID: "list-jellyfin-tracks", Method: http.MethodGet, Path: connectionPath + "/tracks",
		Errors: []int{401, 409, 502},
	}, service.tracks)

	huma.Register(api, huma.Operation{
		OperationID: "list-jellyfin-playlist-tracks", Method: http.MethodGet, Path: connectionPath + "/playlists/{id}/tracks",
		Errors: []int{401, 404, 409, 502},
	}, service.playlist)

	huma.Register(api, huma.Operation{
		OperationID: "get-jellyfin-cover", Method: http.MethodGet, Path: connectionPath + "/media/{id}/cover",
		Errors: []int{401, 404, 409, 502},
		Responses: map[string]*huma.Response{
			"200": {Description: "Cover artwork", Content: map[string]*huma.MediaType{
				"image/*": {Schema: &huma.Schema{Type: "string", Format: "binary"}},
			}},
		},
	}, service.cover)

	audio := func(description string) *huma.Response {
		return &huma.Response{Description: description, Content: map[string]*huma.MediaType{
			"audio/*": {Schema: &huma.Schema{Type: "string", Format: "binary"}},
		}}
	}
	huma.Register(api, huma.Operation{
		OperationID: "stream-jellyfin-track", Method: http.MethodGet, Path: connectionPath + "/tracks/{id}/audio",
		Errors: []int{401, 404, 409, 502},
		Responses: map[string]*huma.Response{
			"200": audio("Audio stream"),
			"206": audio("Partial audio stream"),
			"416": {Description: "Requested audio range is unavailable"},
		},
	}, service.stream)
}

func (s *Service) allowed(server string) bool {
	for _, allowed := range s.servers {
		if server == allowed {
			return true
		}
	}
	return false
}

func (s *Service) settings(ctx context.Context, _ *struct{}) (*settingsResponse, error) {
	owner, err := s.accounts.RequireUserID(ctx)
	if err != nil {
		return nil, err
	}
	connection, err := s.queries.GetJellyfinConnection(ctx, owner)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, storageError()
	}
	output := &settingsResponse{}
	output.Body.Servers = s.servers
	output.Body.ServerURL = connection.ServerUrl
	return output, nil
}

func (s *Service) connect(ctx context.Context, input *connectInput) (*settingsResponse, error) {
	owner, err := s.accounts.RequireUserID(ctx)
	if err != nil {
		return nil, err
	}
	server := input.Body.ServerURL
	if !s.allowed(server) {
		return nil, huma.Error400BadRequest("Choose a Jellyfin server from the available list.")
	}

	body, err := json.Marshal(map[string]string{"Username": input.Body.Username, "Pw": input.Body.Password})
	if err != nil {
		return nil, upstreamError()
	}
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	resp, err := s.request(ctx, http.MethodPost, server+"/Users/AuthenticateByName", owner.String(), "", "", bytes.NewReader(body))
	if err != nil {
		return nil, upstreamError()
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return nil, huma.Error403Forbidden("Jellyfin rejected the sign-in. Check your Jellyfin credentials.")
	}
	var login struct {
		AccessToken string
		User        struct{ ID string }
	}
	if resp.StatusCode != http.StatusOK ||
		json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&login) != nil ||
		!itemID.MatchString(login.User.ID) || login.AccessToken == "" ||
		strings.ContainsAny(login.AccessToken, "\"\\\r\n") {
		return nil, upstreamError()
	}

	err = s.queries.SaveJellyfinConnection(ctx, generated.SaveJellyfinConnectionParams{
		OwnerID: owner, ServerUrl: server, JellyfinUserID: login.User.ID, AccessToken: login.AccessToken,
	})
	if err != nil {
		return nil, storageError()
	}
	output := &settingsResponse{}
	output.Body.Servers = s.servers
	output.Body.ServerURL = server
	return output, nil
}

func (s *Service) disconnect(ctx context.Context, _ *struct{}) (*struct{}, error) {
	owner, err := s.accounts.RequireUserID(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.queries.DeleteJellyfinConnection(ctx, owner); err != nil {
		return nil, storageError()
	}
	return nil, nil
}

func (s *Service) connection(ctx context.Context) (generated.JellyfinConnection, error) {
	owner, err := s.accounts.RequireUserID(ctx)
	if err != nil {
		return generated.JellyfinConnection{}, err
	}
	connection, err := s.queries.GetJellyfinConnection(ctx, owner)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return connection, storageError()
	}
	if !s.allowed(connection.ServerUrl) {
		return connection, huma.Error409Conflict("Connect to Jellyfin in Settings to use this player.")
	}
	return connection, nil
}

func (s *Service) request(ctx context.Context, method, endpoint, deviceID, token, byteRange string, body io.Reader) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return nil, err
	}
	authorization := `MediaBrowser Client="Serpentmaster", Device="Serpentmaster", DeviceId="` + deviceID + `", Version="1.0"`
	if token != "" {
		authorization += `, Token="` + token + `"`
	}
	req.Header.Set("Authorization", authorization)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if byteRange != "" {
		req.Header.Set("Range", byteRange)
	}
	return s.client.Do(req)
}

func (s *Service) items(ctx context.Context, connection generated.JellyfinConnection, endpoint string, query url.Values) ([]Track, int, error) {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	query.Set("userId", connection.JellyfinUserID)
	if !query.Has("enableImages") {
		query.Set("enableImages", "false")
	}
	query.Set("fields", "Path")
	resp, err := s.request(ctx, http.MethodGet, connection.ServerUrl+endpoint+"?"+query.Encode(),
		connection.OwnerID.String(), connection.AccessToken, "", nil)
	if err != nil {
		return nil, 0, upstreamError()
	}
	defer resp.Body.Close()
	if endpoint != "/Items" && (resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusForbidden) {
		return nil, 0, huma.Error404NotFound("This playlist is unavailable in your Jellyfin library.")
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return nil, 0, huma.Error409Conflict("Jellyfin access expired or was revoked. Reconnect in Settings.")
	}
	var result struct {
		Items []struct {
			ID, Name, Album, Type, Path, AlbumID, AlbumPrimaryImageTag string
			ImageTags                                                  map[string]string
			Artists                                                    []string
		}
		TotalRecordCount int
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&result) != nil {
		return nil, 0, upstreamError()
	}
	tracks := make([]Track, 0, len(result.Items))
	for _, item := range result.Items {
		if !itemID.MatchString(item.ID) {
			continue
		}
		var coverID string
		if item.Type == "Audio" && itemID.MatchString(item.AlbumID) && item.AlbumPrimaryImageTag != "" {
			coverID = item.AlbumID
		} else if item.ImageTags["Primary"] != "" {
			coverID = item.ID
		}
		switch item.Type {
		case "Audio":
			if isLocalAudioPath(item.Path) {
				tracks = append(tracks, Track{
					ID: item.ID, Kind: "song", Name: item.Name, Artist: strings.Join(item.Artists, ", "), Album: item.Album,
					HasCover: coverID != "", coverID: coverID,
				})
			}
		case "Playlist":
			if endpoint == "/Items" {
				tracks = append(tracks, Track{ID: item.ID, Kind: "playlist", Name: item.Name, HasCover: coverID != "", coverID: coverID})
			}
		}
	}
	return tracks, result.TotalRecordCount, nil
}

func isLocalAudioPath(value string) bool {
	// Jellyfin can expose URL-backed .strm entries as Audio items.
	if strings.Contains(value, "://") || strings.EqualFold(path.Ext(value), ".strm") {
		return false
	}
	return strings.HasPrefix(value, "/") || strings.HasPrefix(value, `\\`) ||
		(len(value) > 2 && value[1] == ':' && (value[2] == '\\' || value[2] == '/'))
}

const pageSize = 25

func (s *Service) tracks(ctx context.Context, input *tracksInput) (*tracksResponse, error) {
	connection, err := s.connection(ctx)
	if err != nil {
		return nil, err
	}
	query := url.Values{
		"recursive": {"true"}, "includeItemTypes": {"Audio,Playlist"}, "enableImages": {"true"}, "sortBy": {"SortName"}, "limit": {strconv.Itoa(pageSize)}, "startIndex": {strconv.Itoa(input.Offset)},
	}
	if search := strings.TrimSpace(input.Search); search != "" {
		query.Set("searchTerm", search)
	}
	return s.mediaPage(ctx, connection, "/Items", query, input.Offset)
}

func (s *Service) playlist(ctx context.Context, input *playlistInput) (*tracksResponse, error) {
	if !itemID.MatchString(input.ID) {
		return nil, huma.Error400BadRequest("Invalid Jellyfin playlist ID.")
	}
	connection, err := s.connection(ctx)
	if err != nil {
		return nil, err
	}
	return s.mediaPage(ctx, connection, "/Playlists/"+input.ID+"/Items", url.Values{
		"limit": {strconv.Itoa(pageSize)}, "startIndex": {strconv.Itoa(input.Offset)},
	}, input.Offset)
}

func (s *Service) mediaPage(ctx context.Context, connection generated.JellyfinConnection, endpoint string, query url.Values, offset int) (*tracksResponse, error) {
	tracks, total, err := s.items(ctx, connection, endpoint, query)
	if err != nil {
		return nil, err
	}
	output := &tracksResponse{}
	output.Body.Tracks = tracks
	if total-offset > pageSize {
		next := offset + pageSize
		output.Body.NextOffset = &next
	}
	return output, nil
}

func sameItem(left, right string) bool {
	return strings.EqualFold(strings.ReplaceAll(left, "-", ""), strings.ReplaceAll(right, "-", ""))
}

func (s *Service) cover(ctx context.Context, input *MediaPath) (*coverResponse, error) {
	connection, err := s.connection(ctx)
	if err != nil {
		return nil, err
	}
	media, _, err := s.items(ctx, connection, "/Items", url.Values{
		"ids": {input.ID}, "limit": {"1"}, "recursive": {"true"},
		"includeItemTypes": {"Audio,Playlist"}, "enableImages": {"true"},
	})
	if err != nil {
		return nil, err
	}
	if len(media) != 1 || !sameItem(media[0].ID, input.ID) || !media[0].HasCover {
		return nil, huma.Error404NotFound("Cover artwork is unavailable.")
	}

	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	endpoint := connection.ServerUrl + "/Items/" + media[0].coverID +
		"/Images/Primary?maxWidth=192&maxHeight=192&quality=85"
	resp, err := s.request(ctx, http.MethodGet, endpoint, connection.OwnerID.String(), connection.AccessToken, "", nil)
	if err != nil {
		return nil, upstreamError()
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, huma.Error404NotFound("Cover artwork is unavailable.")
	}
	if resp.StatusCode != http.StatusOK {
		return nil, upstreamError()
	}
	const maxImageBytes = 512 << 10
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxImageBytes+1))
	if err != nil || len(data) > maxImageBytes {
		return nil, upstreamError()
	}
	contentType := http.DetectContentType(data)
	switch contentType {
	case "image/jpeg", "image/png", "image/webp", "image/gif":
		return &coverResponse{ContentType: contentType, NoSniff: "nosniff", ResourcePolicy: "same-origin", Body: data}, nil
	default:
		return nil, upstreamError()
	}
}

func (s *Service) stream(ctx context.Context, input *streamInput) (*huma.StreamResponse, error) {
	connection, err := s.connection(ctx)
	if err != nil {
		return nil, err
	}
	tracks, _, err := s.items(ctx, connection, "/Items", url.Values{
		"ids": {input.ID}, "limit": {"1"}, "recursive": {"true"}, "includeItemTypes": {"Audio"},
	})
	if err != nil {
		return nil, err
	}
	if len(tracks) != 1 || !sameItem(tracks[0].ID, input.ID) {
		return nil, huma.Error404NotFound("This track is unavailable in your Jellyfin library.")
	}

	resp, err := s.request(ctx, http.MethodGet, connection.ServerUrl+"/Audio/"+tracks[0].ID+"/stream?static=true",
		connection.OwnerID.String(), connection.AccessToken, input.Range, nil)
	if err != nil {
		return nil, upstreamError()
	}
	switch resp.StatusCode {
	case http.StatusOK, http.StatusPartialContent:
		if !strings.HasPrefix(resp.Header.Get("Content-Type"), "audio/") {
			resp.Body.Close()
			return nil, upstreamError()
		}
	case http.StatusRequestedRangeNotSatisfiable:
	default:
		resp.Body.Close()
		return nil, upstreamError()
	}
	return &huma.StreamResponse{Body: func(ctx huma.Context) {
		defer resp.Body.Close()
		_, writer := humachi.Unwrap(ctx)
		writer.Header().Set("X-Content-Type-Options", "nosniff")
		writer.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
		writer.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
		for _, name := range []string{"Accept-Ranges", "Content-Range", "Content-Length", "Content-Type"} {
			if value := resp.Header.Get(name); value != "" && (resp.StatusCode != 416 || name == "Content-Range") {
				writer.Header().Set(name, value)
			}
		}
		output := streamWriter{writer, http.NewResponseController(writer)}
		_ = output.controller.SetWriteDeadline(time.Now().Add(20 * time.Second))
		writer.WriteHeader(resp.StatusCode)
		if resp.StatusCode != http.StatusRequestedRangeNotSatisfiable {
			_, _ = io.Copy(output, resp.Body)
		}
	}}, nil
}

type streamWriter struct {
	io.Writer
	controller *http.ResponseController
}

func (w streamWriter) Write(p []byte) (int, error) {
	_ = w.controller.SetWriteDeadline(time.Now().Add(20 * time.Second))
	return w.Writer.Write(p)
}

func storageError() error {
	return huma.Error500InternalServerError("Jellyfin settings are unavailable.")
}

func upstreamError() error {
	return huma.Error502BadGateway("Jellyfin did not return the requested data.")
}
