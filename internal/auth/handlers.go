package auth

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/alexedwards/scs/v2"
	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"serpentmaster/internal/database/generated"
)

const userIDKey = "user_id"
const sessionVersionKey = "session_version"

var usernamePattern = regexp.MustCompile(`^[A-Za-z0-9_]{3,32}$`)

type Service struct {
	queries             *generated.Queries
	sessions            *scs.SessionManager
	logger              *slog.Logger
	registrationEnabled bool
	dummyHash           string
	limits              authLimits
}

func New(queries *generated.Queries, sessions *scs.SessionManager, logger *slog.Logger, registrationEnabled bool) (*Service, error) {
	dummyHash, err := hashPassword("unused account placeholder")
	if err != nil {
		return nil, err
	}
	return &Service{
		queries: queries, sessions: sessions, logger: logger, registrationEnabled: registrationEnabled, dummyHash: dummyHash,
		limits: authLimits{clients: make(map[string]clientLimit), work: make(chan struct{}, 2)},
	}, nil
}

type credentials struct {
	Body struct {
		Username string `json:"username" minLength:"1" maxLength:"64"`
		Password string `json:"password" minLength:"1" maxLength:"256"`
	}
}

type publicUser struct {
	ID                 string    `json:"id" format:"uuid"`
	Username           string    `json:"username"`
	IsAdmin            bool      `json:"is_admin"`
	MustChangePassword bool      `json:"must_change_password"`
	CreatedAt          time.Time `json:"created_at"`
}

type userResponse struct {
	Body publicUser
}

type optionsResponse struct {
	Body struct {
		RegistrationEnabled bool `json:"registration_enabled"`
	}
}

func Register(api huma.API, service *Service) {
	// A nil service is used when exporting OpenAPI without a database.
	if service == nil {
		service = &Service{}
	}
	huma.Get(api, "/api/v1/auth/options", service.options)
	huma.Register(api, huma.Operation{
		OperationID: "register-user", Method: http.MethodPost, Path: "/api/v1/auth/register",
		DefaultStatus: http.StatusCreated, MaxBodyBytes: 4096,
		Errors: []int{403, 409, 429}, Middlewares: huma.Middlewares{service.limit(api)},
	}, service.register)
	huma.Register(api, huma.Operation{
		OperationID: "login", Method: http.MethodPost, Path: "/api/v1/auth/login",
		MaxBodyBytes: 4096, Errors: []int{401, 429}, Middlewares: huma.Middlewares{service.limit(api)},
	}, service.login)
	huma.Register(api, huma.Operation{
		OperationID: "logout", Method: http.MethodPost, Path: "/api/v1/auth/logout",
		DefaultStatus: http.StatusNoContent,
	}, service.logout)
	huma.Register(api, huma.Operation{
		OperationID: "logout-everywhere", Method: http.MethodPost, Path: "/api/v1/auth/logout-everywhere",
		DefaultStatus: http.StatusNoContent, Errors: []int{401},
	}, service.logoutEverywhere)
	huma.Register(api, huma.Operation{
		OperationID: "current-user", Method: http.MethodGet, Path: "/api/v1/auth/me", Errors: []int{401},
	}, service.me)
}

// RedactCredentialErrors prevents Huma's validation details from reflecting submitted passwords.
func RedactCredentialErrors(ctx huma.Context, _ string, value any) (any, error) {
	switch ctx.Operation().OperationID {
	case "register-user", "login", "connect-jellyfin":
		if problem, ok := value.(*huma.ErrorModel); ok {
			problem.Errors = nil
		}
	}
	return value, nil
}

func (s *Service) limit(api huma.API) func(huma.Context, func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {
		if !s.limits.allowClient(ctx.RemoteAddr()) {
			ctx.SetHeader("Retry-After", "10")
			_ = huma.WriteErr(api, ctx, http.StatusTooManyRequests, "Too many authentication attempts. Try again shortly.")
			return
		}
		select {
		case s.limits.work <- struct{}{}:
			defer func() { <-s.limits.work }()
		default:
			ctx.SetHeader("Retry-After", "1")
			_ = huma.WriteErr(api, ctx, http.StatusTooManyRequests, "Authentication is busy. Try again shortly.")
			return
		}
		next(ctx)
	}
}

func (s *Service) options(context.Context, *struct{}) (*optionsResponse, error) {
	result := &optionsResponse{}
	result.Body.RegistrationEnabled = s.registrationEnabled
	return result, nil
}

func (s *Service) register(ctx context.Context, input *credentials) (*userResponse, error) {
	if !s.registrationEnabled {
		return nil, huma.Error403Forbidden("Registration is disabled.")
	}
	username := strings.TrimSpace(input.Body.Username)
	if !usernamePattern.MatchString(username) {
		return nil, huma.Error422UnprocessableEntity("Use 3 to 32 letters, digits, or underscores for the username.")
	}
	if len([]rune(input.Body.Password)) < 15 {
		return nil, huma.Error422UnprocessableEntity("Use at least 15 characters for the password.")
	}
	hash, err := hashPassword(input.Body.Password)
	if err != nil {
		return nil, s.internal(ctx, "hash registration password", err)
	}
	user, err := s.queries.CreateUser(ctx, generated.CreateUserParams{
		Username: strings.ToLower(username), PasswordHash: hash,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, huma.Error409Conflict("Account could not be registered with that username.")
	}
	if err != nil {
		return nil, s.internal(ctx, "create account", err)
	}
	return responseFor(user), nil
}

func (s *Service) login(ctx context.Context, input *credentials) (*userResponse, error) {
	username := strings.ToLower(strings.TrimSpace(input.Body.Username))
	user, err := s.queries.FindUserByUsername(ctx, username)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, s.internal(ctx, "find account", err)
	}
	hash := s.dummyHash
	active := err == nil && user.IsActive
	if active {
		hash = user.PasswordHash
	}
	matches, rehash, err := verifyPassword(input.Body.Password, hash)
	if err != nil {
		s.logger.ErrorContext(ctx, "stored password hash could not be verified", "error", err)
		return nil, invalidCredentials()
	}
	if !active || !matches {
		return nil, invalidCredentials()
	}
	if rehash {
		newHash, err := hashPassword(input.Body.Password)
		if err != nil {
			return nil, s.internal(ctx, "hash updated password parameters", err)
		}
		rows, err := s.queries.RehashPassword(ctx, generated.RehashPasswordParams{
			ID: user.ID, NewHash: newHash, OldHash: hash,
		})
		if err != nil {
			return nil, s.internal(ctx, "save updated password hash", err)
		}
		if rows == 0 {
			return nil, invalidCredentials()
		}
	}
	if err := s.sessions.RenewToken(ctx); err != nil {
		return nil, s.internal(ctx, "renew session", err)
	}
	s.sessions.Put(ctx, userIDKey, user.ID.String())
	s.sessions.Put(ctx, sessionVersionKey, user.SessionVersion)
	return responseFor(user), nil
}

func (s *Service) logout(ctx context.Context, _ *struct{}) (*struct{}, error) {
	if err := s.sessions.Destroy(ctx); err != nil {
		return nil, s.internal(ctx, "destroy session", err)
	}
	return nil, nil
}

func (s *Service) logoutEverywhere(ctx context.Context, _ *struct{}) (*struct{}, error) {
	user, err := s.currentUser(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.queries.RevokeUserSessions(ctx, user.ID); err != nil {
		return nil, s.internal(ctx, "revoke sessions", err)
	}
	if err := s.sessions.Destroy(ctx); err != nil {
		return nil, s.internal(ctx, "destroy session", err)
	}
	return nil, nil
}

func (s *Service) me(ctx context.Context, _ *struct{}) (*userResponse, error) {
	user, err := s.currentUser(ctx)
	if err != nil {
		return nil, err
	}
	return responseFor(user), nil
}

func (s *Service) RequireUserID(ctx context.Context) (pgtype.UUID, error) {
	user, err := s.currentUser(ctx)
	return user.ID, err
}

func (s *Service) currentUser(ctx context.Context) (generated.User, error) {
	var id pgtype.UUID
	if s.sessions == nil || id.Scan(s.sessions.GetString(ctx, userIDKey)) != nil || !id.Valid {
		return generated.User{}, huma.Error401Unauthorized("Sign in to continue.")
	}
	user, err := s.queries.GetUser(ctx, id)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return generated.User{}, s.internal(ctx, "load session account", err)
	}
	if err != nil || !user.IsActive || s.sessions.GetInt64(ctx, sessionVersionKey) != user.SessionVersion {
		if err := s.sessions.Destroy(ctx); err != nil {
			return generated.User{}, s.internal(ctx, "destroy inactive account session", err)
		}
		return generated.User{}, huma.Error401Unauthorized("Sign in to continue.")
	}
	// Refresh the persistent cookie during use; browsers may cap its lifetime.
	s.sessions.SetDeadline(ctx, time.Now().Add(s.sessions.Lifetime))
	return user, nil
}

func invalidCredentials() error {
	return huma.Error401Unauthorized("Invalid username or password.")
}

func responseFor(user generated.User) *userResponse {
	return &userResponse{Body: publicUser{
		ID: user.ID.String(), Username: user.Username, IsAdmin: user.IsAdmin,
		MustChangePassword: user.MustChangePassword, CreatedAt: user.CreatedAt.Time.UTC(),
	}}
}

func (s *Service) internal(ctx context.Context, action string, err error) error {
	s.logger.ErrorContext(ctx, action, "error", err)
	return huma.Error500InternalServerError("Authentication service unavailable.")
}
