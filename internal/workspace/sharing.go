package workspace

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"serpentmaster/internal/database/generated"
)

type sharedItem struct {
	ID        string  `json:"id" format:"uuid"`
	ParentID  *string `json:"parent_id" format:"uuid"`
	Label     string  `json:"label"`
	IsFolder  bool    `json:"is_folder"`
	CanEdit   bool    `json:"can_edit"`
	OwnerName string  `json:"owner_name"`
}

type ShareTarget struct {
	Kind string `path:"kind" enum:"page,folder"`
	ID   string `path:"id" format:"uuid"`
}

type shareInput struct {
	ShareTarget
	Body struct {
		Username  string     `json:"username,omitempty" maxLength:"120"`
		SingleUse bool       `json:"single_use,omitempty"`
		ExpiresAt *time.Time `json:"expires_at,omitempty"`
		Role      string     `json:"role" enum:"view,edit"`
	}
}

type shareEntry struct {
	ID        string     `json:"id" format:"uuid"`
	Username  string     `json:"username"`
	Role      string     `json:"role" enum:"view,edit"`
	SingleUse bool       `json:"single_use"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
	Consumed  bool       `json:"consumed"`
}

type shareResponse struct{ Body shareEntry }

type sharesResponse struct {
	Body struct {
		Shares []shareEntry `json:"shares"`
	}
}

type revokeShareInput struct {
	ShareTarget
	ShareID string `path:"shareId" format:"uuid"`
}

type updateShareRoleInput struct {
	ShareTarget
	ShareID string `path:"shareId" format:"uuid"`
	Body    struct {
		Role string `json:"role" enum:"view,edit"`
	}
}

type redeemShareInput struct {
	Body struct {
		Token string `json:"token" format:"uuid"`
	}
}

type redeemShareResponse struct {
	Body struct {
		ID    string `json:"id" format:"uuid"`
		Kind  string `json:"kind" enum:"page,folder"`
		Label string `json:"label"`
	}
}

func (s *Service) registerSharing(api huma.API) {
	const target = "/api/v1/shares/{kind}/{id}"
	huma.Register(api, huma.Operation{
		OperationID: "list-shares", Method: http.MethodGet, Path: target, Errors: []int{401, 404},
	}, s.listShares)
	huma.Register(api, huma.Operation{
		OperationID: "create-share", Method: http.MethodPost, Path: target, DefaultStatus: 201,
		MaxBodyBytes: 4096, Errors: []int{401, 404},
	}, s.createShare)
	huma.Register(api, huma.Operation{
		OperationID: "update-share-role", Method: http.MethodPut, Path: target + "/{shareId}",
		DefaultStatus: 204, MaxBodyBytes: 4096, Errors: []int{401, 404},
	}, s.updateShareRole)
	huma.Register(api, huma.Operation{
		OperationID: "revoke-share", Method: http.MethodDelete, Path: target + "/{shareId}",
		DefaultStatus: 204, Errors: []int{401, 404},
	}, s.revokeShare)
	huma.Register(api, huma.Operation{
		OperationID: "redeem-share", Method: http.MethodPost, Path: "/api/v1/shares/redeem",
		MaxBodyBytes: 4096, Errors: []int{401, 404},
	}, s.redeemShare)
}

func (s *Service) ownedShareTarget(ctx context.Context, input ShareTarget) (generated.OwnsShareTargetParams, error) {
	owner, err := s.owner(ctx)
	if err != nil {
		return generated.OwnsShareTargetParams{}, err
	}
	id, err := parseID(&input.ID)
	if err != nil {
		return generated.OwnsShareTargetParams{}, err
	}
	target := generated.OwnsShareTargetParams{OwnerID: owner, Kind: input.Kind, ID: id}
	ok, err := s.queries.OwnsShareTarget(ctx, target)
	if err != nil {
		return target, s.databaseError(ctx, "check share target", err)
	}
	if !ok {
		return target, huma.Error404NotFound("Item not found.")
	}
	return target, nil
}

func (s *Service) listShares(ctx context.Context, input *ShareTarget) (*sharesResponse, error) {
	target, err := s.ownedShareTarget(ctx, *input)
	if err != nil {
		return nil, err
	}
	rows, err := s.queries.ListShares(ctx, generated.ListSharesParams(target))
	if err != nil {
		return nil, s.databaseError(ctx, "list shares", err)
	}
	out := &sharesResponse{}
	out.Body.Shares = make([]shareEntry, 0, len(rows))
	for _, row := range rows {
		entry := shareEntry{ID: row.ID.String(), Username: row.Username, Role: row.Role, SingleUse: row.SingleUse, Consumed: row.Consumed}
		if row.ExpiresAt.Valid {
			entry.ExpiresAt = &row.ExpiresAt.Time
		}
		out.Body.Shares = append(out.Body.Shares, entry)
	}
	return out, nil
}

func (s *Service) createShare(ctx context.Context, input *shareInput) (*shareResponse, error) {
	target, err := s.ownedShareTarget(ctx, input.ShareTarget)
	if err != nil {
		return nil, err
	}
	role, username := input.Body.Role, strings.TrimSpace(input.Body.Username)
	link := generated.CreateShareLinkParams{OwnerID: target.OwnerID, Kind: target.Kind, ID: target.ID, Role: role}
	if input.Body.Username == "" {
		link.SingleUse = input.Body.SingleUse
		if expires := input.Body.ExpiresAt; expires != nil {
			if !expires.After(time.Now()) {
				return nil, huma.Error422UnprocessableEntity("Choose a future expiration time.")
			}
			link.ExpiresAt = pgtype.Timestamptz{Time: *expires, Valid: true}
		}
		id, err := s.queries.CreateShareLink(ctx, link)
		if err != nil {
			return nil, s.databaseError(ctx, "create invitation", err)
		}
		return &shareResponse{Body: shareEntry{ID: id.String(), Role: role, SingleUse: link.SingleUse, ExpiresAt: input.Body.ExpiresAt}}, nil
	}
	id, err := s.queries.ShareWithAccount(ctx, generated.ShareWithAccountParams{
		OwnerID: target.OwnerID, Kind: target.Kind, ID: target.ID, Role: role, Username: username,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, huma.Error404NotFound("Enter another active account’s username.")
	}
	if err != nil {
		return nil, s.databaseError(ctx, "share with account", err)
	}
	return &shareResponse{Body: shareEntry{ID: id.String(), Role: role, Username: username}}, nil
}

func (s *Service) updateShareRole(ctx context.Context, input *updateShareRoleInput) (*struct{}, error) {
	target, err := s.ownedShareTarget(ctx, input.ShareTarget)
	if err != nil {
		return nil, err
	}
	id, err := parseID(&input.ShareID)
	if err != nil {
		return nil, err
	}
	count, err := s.queries.UpdateShareRole(ctx, generated.UpdateShareRoleParams{
		OwnerID: target.OwnerID, Kind: target.Kind, TargetID: target.ID, ShareID: id, Role: input.Body.Role,
	})
	if err != nil {
		return nil, s.databaseError(ctx, "update share permission", err)
	}
	if count == 0 {
		return nil, huma.Error404NotFound("Recipient share not found.")
	}
	return nil, nil
}

func (s *Service) revokeShare(ctx context.Context, input *revokeShareInput) (*struct{}, error) {
	target, err := s.ownedShareTarget(ctx, input.ShareTarget)
	if err != nil {
		return nil, err
	}
	id, err := parseID(&input.ShareID)
	if err != nil {
		return nil, err
	}
	count, err := s.queries.RevokeShare(ctx, generated.RevokeShareParams{
		OwnerID: target.OwnerID, Kind: target.Kind, ID: target.ID, ID_2: id,
	})
	if err != nil {
		return nil, s.databaseError(ctx, "revoke share", err)
	}
	if count == 0 {
		return nil, huma.Error404NotFound("Share not found.")
	}
	return nil, nil
}

func (s *Service) redeemShare(ctx context.Context, input *redeemShareInput) (*redeemShareResponse, error) {
	account, err := s.owner(ctx)
	if err != nil {
		return nil, err
	}
	id, err := parseID(&input.Body.Token)
	if err != nil {
		return nil, err
	}
	lookup := generated.GetShareDestinationParams{AccountID: account, ShareID: id}
	row, err := s.queries.GetShareDestination(ctx, lookup)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, huma.Error404NotFound("This share link is unavailable.")
	}
	if err != nil {
		return nil, s.databaseError(ctx, "look up share link", err)
	}
	if row.CurrentRole == "" || (row.CurrentRole == "view" && row.LinkRole == "edit") {
		count, err := s.queries.RedeemShare(ctx, generated.RedeemShareParams(lookup))
		if err != nil {
			return nil, s.databaseError(ctx, "redeem share link", err)
		}
		if count == 0 {
			// Used or expired links still open items the recipient can already access.
			row, err = s.queries.GetShareDestination(ctx, lookup)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return nil, s.databaseError(ctx, "look up share link", err)
			}
			if err != nil || row.CurrentRole == "" {
				return nil, huma.Error404NotFound("This share link has expired, been used, or was revoked.")
			}
		}
	}
	out := &redeemShareResponse{}
	out.Body.ID, out.Body.Kind, out.Body.Label = row.ID.String(), row.Kind, row.Label
	return out, nil
}
