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
	"github.com/jackc/pgx/v5/pgxpool"

	"serpentmaster/internal/auth"
	"serpentmaster/internal/database/generated"
)

const maxMarkdownBytes = 16 << 20

type Service struct {
	pool     *pgxpool.Pool
	queries  *generated.Queries
	accounts *auth.Service
	logger   *slog.Logger
}

func New(pool *pgxpool.Pool, accounts *auth.Service, logger *slog.Logger) *Service {
	return &Service{pool: pool, queries: generated.New(pool), accounts: accounts, logger: logger}
}

type folder struct {
	ID        string  `json:"id" format:"uuid"`
	ParentID  *string `json:"parent_id" format:"uuid"`
	Name      string  `json:"name"`
	Archived  bool    `json:"archived"`
	SortOrder *int64  `json:"sort_order"`
}

type pageSummary struct {
	ID        string  `json:"id" format:"uuid"`
	FolderID  *string `json:"folder_id" format:"uuid"`
	Title     string  `json:"title"`
	SortOrder *int64  `json:"sort_order"`
}

type page struct {
	Access    string  `json:"access" enum:"owner,edit,view"`
	ID        string  `json:"id" format:"uuid"`
	FolderID  *string `json:"folder_id" format:"uuid"`
	Title     string  `json:"title"`
	Markdown  string  `json:"markdown"`
	Revision  int32   `json:"revision"`
	Archived  bool    `json:"archived"`
	SortOrder *int64  `json:"sort_order"`
}

type workspaceResponse struct {
	Body struct {
		SharedItems   []sharedItem  `json:"shared_items"`
		Folders       []folder      `json:"folders"`
		Pages         []pageSummary `json:"pages"`
		ArchivedPages []pageSummary `json:"archived_pages"`
	}
}

type reorderInput struct {
	Body struct {
		Kind          string   `json:"kind" enum:"folder,page"`
		ItemID        string   `json:"item_id" format:"uuid"`
		SourceID      *string  `json:"source_id" format:"uuid"`
		DestinationID *string  `json:"destination_id" format:"uuid"`
		ItemIDs       []string `json:"item_ids" minItems:"1"`
	}
}

type reorderResponse struct {
	Body struct {
		Revision int32 `json:"revision"`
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

type renamePageInput struct {
	ID   string `path:"id" format:"uuid"`
	Body struct {
		Title    string `json:"title" minLength:"1" maxLength:"120"`
		Revision int32  `json:"revision" minimum:"1"`
	}
}

type renameFolderInput struct {
	ID   string `path:"id" format:"uuid"`
	Body struct {
		Name string `json:"name" minLength:"1" maxLength:"120"`
	}
}

type setPageArchivedInput struct {
	ID   string `path:"id" format:"uuid"`
	Body struct {
		Archived bool  `json:"archived"`
		Revision int32 `json:"revision" minimum:"1"`
	}
}

type deletePageInput struct {
	ID       string `path:"id" format:"uuid"`
	Revision int32  `query:"revision" required:"true" minimum:"1"`
}

type folderIDInput struct {
	ID string `path:"id" format:"uuid"`
}

type setFolderArchivedInput struct {
	ID   string `path:"id" format:"uuid"`
	Body struct {
		Archived bool `json:"archived"`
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
		OperationID: "reorder-workspace", Method: http.MethodPut, Path: "/api/v1/workspace/order",
		Errors: []int{401, 409},
	}, service.reorder)
	huma.Register(api, huma.Operation{
		OperationID: "create-folder", Method: http.MethodPost, Path: "/api/v1/folders",
		DefaultStatus: http.StatusCreated, MaxBodyBytes: 4096, Errors: []int{401, 404},
	}, service.createFolder)
	huma.Register(api, huma.Operation{
		OperationID: "rename-folder", Method: http.MethodPut, Path: "/api/v1/folders/{id}/name",
		MaxBodyBytes: 4096, Errors: []int{401, 404},
	}, service.renameFolder)
	huma.Register(api, huma.Operation{
		OperationID: "set-folder-archived", Method: http.MethodPut, Path: "/api/v1/folders/{id}/archive",
		MaxBodyBytes: 4096, Errors: []int{401, 404},
	}, service.setFolderArchived)
	huma.Register(api, huma.Operation{
		OperationID: "delete-folder", Method: http.MethodDelete, Path: "/api/v1/folders/{id}",
		DefaultStatus: http.StatusNoContent, Errors: []int{401, 404},
	}, service.deleteFolder)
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
		MaxBodyBytes: 6*maxMarkdownBytes + 4096, Errors: []int{401, 403, 404, 409, 413},
	}, service.updatePage)
	huma.Register(api, huma.Operation{
		OperationID: "rename-page", Method: http.MethodPut, Path: "/api/v1/pages/{id}/name",
		MaxBodyBytes: 4096, Errors: []int{401, 404, 409},
	}, service.renamePage)
	huma.Register(api, huma.Operation{
		OperationID: "set-page-archived", Method: http.MethodPut, Path: "/api/v1/pages/{id}/archive",
		MaxBodyBytes: 4096, Errors: []int{401, 404, 409},
	}, service.setPageArchived)
	huma.Register(api, huma.Operation{
		OperationID: "delete-page", Method: http.MethodDelete, Path: "/api/v1/pages/{id}",
		DefaultStatus: http.StatusNoContent, Errors: []int{401, 404, 409},
	}, service.deletePage)
	service.registerSharing(api)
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
	items, err := s.queries.ListWorkspaceItems(ctx, owner)
	if err != nil {
		return nil, s.databaseError(ctx, "list workspace", err)
	}
	shared, err := s.queries.ListSharedWorkspace(ctx, owner)
	if err != nil {
		return nil, s.databaseError(ctx, "list shared workspace", err)
	}
	out := &workspaceResponse{}
	out.Body.SharedItems = make([]sharedItem, 0, len(shared))
	for _, item := range shared {
		out.Body.SharedItems = append(out.Body.SharedItems, sharedItem{
			ID: item.ID.String(), ParentID: optionalID(item.ParentID), Label: item.Label,
			IsFolder: item.IsFolder, CanEdit: item.CanEdit, OwnerName: item.OwnerName,
		})
	}
	out.Body.Folders = []folder{}
	out.Body.Pages = []pageSummary{}
	out.Body.ArchivedPages = []pageSummary{}
	for _, item := range items {
		if item.IsFolder {
			out.Body.Folders = append(out.Body.Folders, folder{
				ID: item.ID.String(), ParentID: optionalID(item.ParentID), Name: item.Label,
				Archived: item.Archived, SortOrder: optionalSortOrder(item.SortOrder),
			})
			continue
		}
		summary := pageSummary{
			ID: item.ID.String(), FolderID: optionalID(item.ParentID), Title: item.Label,
			SortOrder: optionalSortOrder(item.SortOrder),
		}
		if item.Archived {
			out.Body.ArchivedPages = append(out.Body.ArchivedPages, summary)
		} else {
			out.Body.Pages = append(out.Body.Pages, summary)
		}
	}
	return out, nil
}

func (s *Service) reorder(ctx context.Context, input *reorderInput) (*reorderResponse, error) {
	owner, err := s.owner(ctx)
	if err != nil {
		return nil, err
	}
	source, err := parseID(input.Body.SourceID)
	if err != nil {
		return nil, err
	}
	destination, err := parseID(input.Body.DestinationID)
	if err != nil {
		return nil, err
	}
	item, err := parseID(&input.Body.ItemID)
	if err != nil {
		return nil, err
	}
	ids := make([]pgtype.UUID, 0, len(input.Body.ItemIDs))
	containsItem := false
	for _, value := range input.Body.ItemIDs {
		id, err := parseID(&value)
		if err != nil {
			return nil, err
		}
		containsItem = containsItem || id == item
		ids = append(ids, id)
	}
	if !containsItem {
		return nil, huma.Error422UnprocessableEntity("Invalid workspace order.")
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, s.databaseError(ctx, "begin workspace reorder", err)
	}
	defer tx.Rollback(ctx)
	queries := s.queries.WithTx(tx)
	// Serialize drag operations even when two items are moved into an empty folder.
	if _, err := queries.LockWorkspaceOrder(ctx, owner); err != nil {
		return nil, s.databaseError(ctx, "lock workspace order", err)
	}

	revision, err := queries.ReorderWorkspace(ctx, generated.ReorderWorkspaceParams{
		OwnerID: owner, ItemID: item, SourceID: source, DestinationID: destination,
		ItemIds: ids, IsFolder: input.Body.Kind == "folder",
	})
	if err != nil {
		return nil, s.databaseError(ctx, "reorder workspace", err)
	}
	if revision < 0 {
		return nil, huma.Error409Conflict("The item could not be moved to that location. The workspace will be refreshed.")
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, s.databaseError(ctx, "commit workspace order", err)
	}
	out := &reorderResponse{}
	out.Body.Revision = revision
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
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, huma.Error404NotFound("Folder not found.")
	}
	if err != nil {
		return nil, s.databaseError(ctx, "create folder", err)
	}
	return &folderResponse{Body: folder{
		ID: f.ID.String(), ParentID: optionalID(f.ParentID), Name: f.Name,
		Archived: f.Archived, SortOrder: optionalSortOrder(f.SortOrder),
	}}, nil
}

func (s *Service) renameFolder(ctx context.Context, input *renameFolderInput) (*folderResponse, error) {
	owner, err := s.owner(ctx)
	if err != nil {
		return nil, err
	}
	id, err := parseID(&input.ID)
	if err != nil {
		return nil, err
	}
	name, err := cleanName(input.Body.Name)
	if err != nil {
		return nil, err
	}
	f, err := s.queries.RenameFolder(ctx, generated.RenameFolderParams{OwnerID: owner, ID: id, Name: name})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, huma.Error404NotFound("Folder not found.")
	}
	if err != nil {
		return nil, s.databaseError(ctx, "rename folder", err)
	}
	return &folderResponse{Body: folder{
		ID: f.ID.String(), ParentID: optionalID(f.ParentID), Name: f.Name,
		Archived: f.Archived, SortOrder: optionalSortOrder(f.SortOrder),
	}}, nil
}

func (s *Service) setFolderArchived(ctx context.Context, input *setFolderArchivedInput) (*folderResponse, error) {
	owner, err := s.owner(ctx)
	if err != nil {
		return nil, err
	}
	id, err := parseID(&input.ID)
	if err != nil {
		return nil, err
	}
	f, err := s.queries.SetFolderArchived(ctx, generated.SetFolderArchivedParams{
		OwnerID: owner, ID: id, Archived: input.Body.Archived,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, huma.Error404NotFound("Folder not found.")
	}
	if err != nil {
		return nil, s.databaseError(ctx, "change folder archive state", err)
	}
	return &folderResponse{Body: folder{
		ID: f.ID.String(), ParentID: optionalID(f.ParentID), Name: f.Name,
		Archived: f.Archived, SortOrder: optionalSortOrder(f.SortOrder),
	}}, nil
}

func (s *Service) deleteFolder(ctx context.Context, input *folderIDInput) (*struct{}, error) {
	owner, err := s.owner(ctx)
	if err != nil {
		return nil, err
	}
	id, err := parseID(&input.ID)
	if err != nil {
		return nil, err
	}
	deleted, err := s.queries.DeleteFolder(ctx, generated.DeleteFolderParams{OwnerID: owner, ID: id})
	if err != nil {
		return nil, s.databaseError(ctx, "delete folder", err)
	}
	if deleted == 0 {
		return nil, huma.Error404NotFound("Folder not found.")
	}
	return nil, nil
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
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, huma.Error404NotFound("Folder not found.")
	}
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
	row, err := s.queries.GetAccessiblePage(ctx, generated.GetAccessiblePageParams{AccountID: owner, ID: id})
	if err != nil {
		return nil, s.databaseError(ctx, "get page", err)
	}
	out := respondPage(row.Page)
	out.Body.Access = row.Role
	return out, nil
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
	access := generated.GetAccessiblePageParams{AccountID: owner, ID: id}
	current, err := s.queries.GetAccessiblePage(ctx, access)
	if err != nil {
		return nil, s.databaseError(ctx, "get page", err)
	}
	if current.Role == "view" {
		return nil, huma.Error403Forbidden("You have view access to this page.")
	}
	var p generated.Page
	if current.Role == "owner" {
		p, err = s.queries.UpdatePage(ctx, generated.UpdatePageParams{
			OwnerID: owner, ID: id, Revision: input.Body.Revision,
			Title: title, FolderID: folderID, Markdown: input.Body.Markdown,
		})
	} else {
		if current.Page.Revision == input.Body.Revision && folderID != current.Page.FolderID {
			return nil, huma.Error403Forbidden("Only the owner can move this page.")
		}
		p, err = s.queries.UpdateSharedPage(ctx, generated.UpdateSharedPageParams{
			AccountID: owner, ID: id, Revision: input.Body.Revision, Title: title, Markdown: input.Body.Markdown,
		})
	}
	if errors.Is(err, pgx.ErrNoRows) {
		latest, lookupErr := s.queries.GetAccessiblePage(ctx, access)
		if lookupErr != nil {
			return nil, s.databaseError(ctx, "get page after save", lookupErr)
		}
		if latest.Role == "view" {
			return nil, huma.Error403Forbidden("You have view access to this page.")
		}
		return nil, huma.Error409Conflict("This page changed since you opened it.")
	}
	if err != nil {
		return nil, s.databaseError(ctx, "update page", err)
	}
	out := respondPage(p)
	out.Body.Access = current.Role
	return out, nil
}

func (s *Service) renamePage(ctx context.Context, input *renamePageInput) (*pageResponse, error) {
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
	p, err := s.queries.RenamePage(ctx, generated.RenamePageParams{
		OwnerID: owner, ID: id, Title: title, Revision: input.Body.Revision,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, s.pageMutationConflict(ctx, owner, id)
	}
	if err != nil {
		return nil, s.databaseError(ctx, "rename page", err)
	}
	return respondPage(p), nil
}

func (s *Service) setPageArchived(ctx context.Context, input *setPageArchivedInput) (*pageResponse, error) {
	owner, err := s.owner(ctx)
	if err != nil {
		return nil, err
	}
	id, err := parseID(&input.ID)
	if err != nil {
		return nil, err
	}
	p, err := s.queries.SetPageArchived(ctx, generated.SetPageArchivedParams{
		OwnerID: owner, ID: id, Revision: input.Body.Revision, Archived: input.Body.Archived,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, s.pageMutationConflict(ctx, owner, id)
	}
	if err != nil {
		return nil, s.databaseError(ctx, "change page archive state", err)
	}
	return respondPage(p), nil
}

func (s *Service) deletePage(ctx context.Context, input *deletePageInput) (*struct{}, error) {
	owner, err := s.owner(ctx)
	if err != nil {
		return nil, err
	}
	id, err := parseID(&input.ID)
	if err != nil {
		return nil, err
	}
	deleted, err := s.queries.DeletePage(ctx, generated.DeletePageParams{
		OwnerID: owner, ID: id, Revision: input.Revision,
	})
	if err != nil {
		return nil, s.databaseError(ctx, "delete page", err)
	}
	if deleted == 0 {
		return nil, s.pageMutationConflict(ctx, owner, id)
	}
	return nil, nil
}

func (s *Service) pageMutationConflict(ctx context.Context, owner, id pgtype.UUID) error {
	_, err := s.queries.GetPage(ctx, generated.GetPageParams{OwnerID: owner, ID: id})
	if err != nil {
		return s.databaseError(ctx, "get page", err)
	}
	return huma.Error409Conflict("This page changed since you opened it. Reopen it and try again.")
}

func respondPage(p generated.Page) *pageResponse {
	return &pageResponse{Body: page{
		Access: "owner", ID: p.ID.String(), FolderID: optionalID(p.FolderID), Title: p.Title,
		Markdown: p.Markdown, Revision: p.Revision, Archived: p.Archived, SortOrder: optionalSortOrder(p.SortOrder),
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

func optionalSortOrder(order pgtype.Int8) *int64 {
	if !order.Valid {
		return nil
	}
	return &order.Int64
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
