package workspace

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"serpentmaster/internal/auth"
	"serpentmaster/internal/database/generated"
)

const maxMarkdownBytes = 16 << 20

type Service struct {
	queries  *generated.Queries
	accounts *auth.Service
	logger   *slog.Logger
}

func New(queries *generated.Queries, accounts *auth.Service, logger *slog.Logger) *Service {
	return &Service{queries: queries, accounts: accounts, logger: logger}
}

type folder struct {
	ID       string  `json:"id" format:"uuid"`
	ParentID *string `json:"parent_id" format:"uuid"`
	Name     string  `json:"name"`
}

type pageSummary struct {
	ID       string  `json:"id" format:"uuid"`
	FolderID *string `json:"folder_id" format:"uuid"`
	Title    string  `json:"title"`
}

type page struct {
	ID       string  `json:"id" format:"uuid"`
	FolderID *string `json:"folder_id" format:"uuid"`
	Title    string  `json:"title"`
	Markdown string  `json:"markdown"`
	Revision int32   `json:"revision"`
}

type workspaceResponse struct {
	Body struct {
		Folders []folder      `json:"folders"`
		Pages   []pageSummary `json:"pages"`
	}
}

type createFolderInput struct {
	Body struct {
		ParentID *string `json:"parent_id,omitempty" format:"uuid"`
		Name     string  `json:"name" minLength:"1" maxLength:"120"`
	}
}

type createPageInput struct {
	Body struct {
		FolderID *string `json:"folder_id,omitempty" format:"uuid"`
		Title    string  `json:"title" minLength:"1" maxLength:"120"`
	}
}

type getPageInput struct {
	ID string `path:"id" format:"uuid"`
}

type updatePageInput struct {
	ID   string `path:"id" format:"uuid"`
	Body struct {
		FolderID *string `json:"folder_id" format:"uuid"`
		Title    string  `json:"title" minLength:"1" maxLength:"120"`
		Markdown string  `json:"markdown"`
		Revision int32   `json:"revision" minimum:"1"`
	}
}

type folderResponse struct{ Body folder }
type pageResponse struct{ Body page }

func Register(api huma.API, service *Service) {
	if service == nil {
		service = &Service{}
	}
	huma.Register(api, huma.Operation{
		OperationID: "list-workspace", Method: http.MethodGet, Path: "/api/v1/workspace",
		Errors: []int{401},
	}, service.list)
	huma.Register(api, huma.Operation{
		OperationID: "create-folder", Method: http.MethodPost, Path: "/api/v1/folders",
		DefaultStatus: http.StatusCreated, MaxBodyBytes: 4096, Errors: []int{401, 404},
	}, service.createFolder)
	huma.Register(api, huma.Operation{
		OperationID: "create-page", Method: http.MethodPost, Path: "/api/v1/pages",
		DefaultStatus: http.StatusCreated, MaxBodyBytes: 4096, Errors: []int{401, 404},
	}, service.createPage)
	huma.Register(api, huma.Operation{
		OperationID: "get-page", Method: http.MethodGet, Path: "/api/v1/pages/{id}",
		Errors: []int{401, 404},
	}, service.getPage)
	huma.Register(api, huma.Operation{
		OperationID: "update-page", Method: http.MethodPut, Path: "/api/v1/pages/{id}",
		MaxBodyBytes: 6*maxMarkdownBytes + 4096, Errors: []int{401, 404, 409, 413},
	}, service.updatePage)
}

func (s *Service) owner(ctx context.Context) (pgtype.UUID, error) {
	if s.accounts == nil {
		return pgtype.UUID{}, huma.Error401Unauthorized("Sign in to continue.")
	}
	return s.accounts.RequireUserID(ctx)
}

func (s *Service) list(ctx context.Context, _ *struct{}) (*workspaceResponse, error) {
	owner, err := s.owner(ctx)
	if err != nil {
		return nil, err
	}
	pages, err := s.queries.ListPages(ctx, owner)
	if err != nil {
		return nil, s.databaseError(ctx, "list pages", err)
	}
	folders, err := s.queries.ListFolders(ctx, owner)
	if err != nil {
		return nil, s.databaseError(ctx, "list folders", err)
	}
	out := &workspaceResponse{}
	out.Body.Folders = make([]folder, 0, len(folders))
	out.Body.Pages = make([]pageSummary, 0, len(pages))
	for _, f := range folders {
		out.Body.Folders = append(out.Body.Folders, folder{f.ID.String(), optionalID(f.ParentID), f.Name})
	}
	for _, p := range pages {
		out.Body.Pages = append(out.Body.Pages, pageSummary{p.ID.String(), optionalID(p.FolderID), p.Title})
	}
	return out, nil
}

func (s *Service) createFolder(ctx context.Context, input *createFolderInput) (*folderResponse, error) {
	owner, err := s.owner(ctx)
	if err != nil {
		return nil, err
	}
	name, err := cleanName(input.Body.Name)
	if err != nil {
		return nil, err
	}
	parent, err := parseID(input.Body.ParentID)
	if err != nil {
		return nil, err
	}
	f, err := s.queries.CreateFolder(ctx, generated.CreateFolderParams{OwnerID: owner, ParentID: parent, Name: name})
	if err != nil {
		return nil, s.databaseError(ctx, "create folder", err)
	}
	return &folderResponse{Body: folder{f.ID.String(), optionalID(f.ParentID), f.Name}}, nil
}

func (s *Service) createPage(ctx context.Context, input *createPageInput) (*pageResponse, error) {
	owner, err := s.owner(ctx)
	if err != nil {
		return nil, err
	}
	title, err := cleanName(input.Body.Title)
	if err != nil {
		return nil, err
	}
	folderID, err := parseID(input.Body.FolderID)
	if err != nil {
		return nil, err
	}
	p, err := s.queries.CreatePage(ctx, generated.CreatePageParams{OwnerID: owner, FolderID: folderID, Title: title})
	if err != nil {
		return nil, s.databaseError(ctx, "create page", err)
	}
	return respondPage(p), nil
}

func (s *Service) getPage(ctx context.Context, input *getPageInput) (*pageResponse, error) {
	owner, err := s.owner(ctx)
	if err != nil {
		return nil, err
	}
	id, err := parseID(&input.ID)
	if err != nil {
		return nil, err
	}
	p, err := s.queries.GetPage(ctx, generated.GetPageParams{OwnerID: owner, ID: id})
	if err != nil {
		return nil, s.databaseError(ctx, "get page", err)
	}
	return respondPage(p), nil
}

func (s *Service) updatePage(ctx context.Context, input *updatePageInput) (*pageResponse, error) {
	owner, err := s.owner(ctx)
	if err != nil {
		return nil, err
	}
	id, err := parseID(&input.ID)
	if err != nil {
		return nil, err
	}
	title, err := cleanName(input.Body.Title)
	if err != nil {
		return nil, err
	}
	folderID, err := parseID(input.Body.FolderID)
	if err != nil {
		return nil, err
	}
	if len(input.Body.Markdown) > maxMarkdownBytes {
		return nil, huma.NewError(http.StatusRequestEntityTooLarge, "Page Markdown must be 16 MiB or smaller.")
	}
	if strings.ContainsRune(input.Body.Markdown, 0) {
		return nil, huma.Error422UnprocessableEntity("Page Markdown cannot contain NUL characters.")
	}
	p, err := s.queries.UpdatePage(ctx, generated.UpdatePageParams{
		OwnerID: owner, ID: id, Revision: input.Body.Revision,
		Title: title, FolderID: folderID, Markdown: input.Body.Markdown,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		_, err = s.queries.GetPage(ctx, generated.GetPageParams{OwnerID: owner, ID: id})
		if err == nil {
			return nil, huma.Error409Conflict("This page changed since you opened it. Download your edits before reopening the page.")
		}
	}
	if err != nil {
		return nil, s.databaseError(ctx, "update page", err)
	}
	return respondPage(p), nil
}

func respondPage(p generated.Page) *pageResponse {
	return &pageResponse{Body: page{
		ID: p.ID.String(), FolderID: optionalID(p.FolderID), Title: p.Title,
		Markdown: p.Markdown, Revision: p.Revision,
	}}
}

func parseID(value *string) (pgtype.UUID, error) {
	var id pgtype.UUID
	if value != nil && id.Scan(*value) != nil {
		return id, huma.Error422UnprocessableEntity("Invalid ID.")
	}
	return id, nil
}

func optionalID(id pgtype.UUID) *string {
	if !id.Valid {
		return nil
	}
	value := id.String()
	return &value
}

func cleanName(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" || strings.ContainsRune(value, 0) {
		return "", huma.Error422UnprocessableEntity("Enter a name without NUL characters.")
	}
	return value, nil
}

func (s *Service) databaseError(ctx context.Context, action string, err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return huma.Error404NotFound("Page not found.")
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		if pgErr.Code == "23503" {
			return huma.Error404NotFound("Folder not found.")
		}
		// PostgreSQL error detail may contain page text.
		s.logger.ErrorContext(ctx, action, "sqlstate", pgErr.Code)
	} else {
		s.logger.ErrorContext(ctx, action)
	}
	return huma.Error500InternalServerError("Workspace service unavailable.")
}
