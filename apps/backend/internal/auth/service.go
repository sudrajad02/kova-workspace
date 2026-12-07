package auth

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"todoflow/backend/internal/platform/crypto"
	"todoflow/backend/internal/platform/db"
	"todoflow/backend/internal/platform/db/sqlcgen"
	"todoflow/backend/internal/platform/errs"
)

var nonAlphaNum = regexp.MustCompile(`[^a-z0-9]+`)

type Service struct {
	store  *db.Store
	tokens *TokenManager
}

func NewService(store *db.Store, tokens *TokenManager) *Service {
	return &Service{store: store, tokens: tokens}
}

func (s *Service) Register(ctx context.Context, req RegisterRequest) (*AuthTokensDTO, error) {
	email := normalizeEmail(req.Email)
	fullName := strings.TrimSpace(req.FullName)
	hash, err := HashPassword(req.Password)
	if err != nil {
		return nil, err
	}

	userID := crypto.NewID()
	wsID := crypto.NewID()
	wsName := fmt.Sprintf("%s's Workspace", strings.Split(fullName, " ")[0])
	wsSlug := buildSlug(fullName, userID)

	rawRefresh, _, refreshHash, err := crypto.RandomToken("tfrt_", 32)
	if err != nil {
		return nil, err
	}

	var createdUser sqlcgen.User
	var createdWS sqlcgen.Workspace

	err = s.store.WithTx(ctx, func(q *sqlcgen.Queries) error {
		var txErr error
		createdUser, txErr = q.CreateUser(ctx, sqlcgen.CreateUserParams{
			ID:           userID,
			FullName:     fullName,
			Email:        email,
			PasswordHash: hash,
			AvatarUrl:    "",
		})
		if txErr != nil {
			if isUniqueViolation(txErr) {
				return errs.New(errs.ErrConflict, "email is already registered")
			}
			return txErr
		}

		createdWS, txErr = q.CreateWorkspace(ctx, sqlcgen.CreateWorkspaceParams{
			ID:      wsID,
			Name:    wsName,
			Slug:    wsSlug,
			OwnerID: userID,
		})
		if txErr != nil {
			return txErr
		}

		if _, txErr = q.AddWorkspaceMember(ctx, sqlcgen.AddWorkspaceMemberParams{
			WorkspaceID: wsID,
			UserID:      userID,
			Role:        "owner",
		}); txErr != nil {
			return txErr
		}

		_, txErr = q.CreateRefreshToken(ctx, sqlcgen.CreateRefreshTokenParams{
			ID:        crypto.NewID(),
			UserID:    userID,
			TokenHash: refreshHash,
			ExpiresAt: time.Now().UTC().Add(s.tokens.RefreshTTL()),
		})
		return txErr
	})
	if err != nil {
		return nil, err
	}

	access, err := s.tokens.GenerateAccess(createdUser.ID)
	if err != nil {
		return nil, err
	}

	return &AuthTokensDTO{
		User:         toUserDTO(createdUser),
		AccessToken:  access,
		RefreshToken: rawRefresh,
		TokenType:    "Bearer",
		ExpiresIn:    int(s.tokens.AccessTTL().Seconds()),
		DefaultWorkspace: &WorkspaceDTO{
			ID:         createdWS.ID,
			Name:       createdWS.Name,
			Slug:       createdWS.Slug,
			OwnerID:    createdWS.OwnerID,
			MemberRole: "owner",
			CreatedAt:  createdWS.CreatedAt,
		},
	}, nil
}

func (s *Service) Login(ctx context.Context, req LoginRequest) (*AuthTokensDTO, error) {
	u, err := s.store.Queries.GetUserByEmail(ctx, normalizeEmail(req.Email))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			CheckDummyPassword(req.Password)
			return nil, errs.New(errs.ErrUnauthorized, "invalid email or password")
		}
		return nil, err
	}

	if !CheckPasswordHash(req.Password, u.PasswordHash) {
		return nil, errs.New(errs.ErrUnauthorized, "invalid email or password")
	}

	return s.issueTokens(ctx, u)
}

func (s *Service) Refresh(ctx context.Context, rawRefreshToken string) (*AuthTokensDTO, error) {
	hash := crypto.SHA256Hex(strings.TrimSpace(rawRefreshToken))
	stored, err := s.store.Queries.GetRefreshTokenByHash(ctx, hash)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, errs.New(errs.ErrUnauthorized, "invalid refresh token")
		}
		return nil, err
	}

	if stored.RevokedAt != nil || time.Now().UTC().After(stored.ExpiresAt) {
		return nil, errs.New(errs.ErrUnauthorized, "refresh token expired or revoked")
	}

	u, err := s.store.Queries.GetUserByID(ctx, stored.UserID)
	if err != nil {
		return nil, errs.New(errs.ErrUnauthorized, "user not found")
	}

	newRawRefresh, _, newHash, err := crypto.RandomToken("tfrt_", 32)
	if err != nil {
		return nil, err
	}

	err = s.store.WithTx(ctx, func(q *sqlcgen.Queries) error {
		if txErr := q.RevokeRefreshToken(ctx, stored.ID); txErr != nil {
			return txErr
		}
		_, txErr := q.CreateRefreshToken(ctx, sqlcgen.CreateRefreshTokenParams{
			ID:        crypto.NewID(),
			UserID:    u.ID,
			TokenHash: newHash,
			ExpiresAt: time.Now().UTC().Add(s.tokens.RefreshTTL()),
		})
		return txErr
	})
	if err != nil {
		return nil, err
	}

	access, err := s.tokens.GenerateAccess(u.ID)
	if err != nil {
		return nil, err
	}

	return &AuthTokensDTO{
		User:         toUserDTO(u),
		AccessToken:  access,
		RefreshToken: newRawRefresh,
		TokenType:    "Bearer",
		ExpiresIn:    int(s.tokens.AccessTTL().Seconds()),
	}, nil
}

func (s *Service) Logout(ctx context.Context, rawRefreshToken string) error {
	hash := crypto.SHA256Hex(strings.TrimSpace(rawRefreshToken))
	stored, err := s.store.Queries.GetRefreshTokenByHash(ctx, hash)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	}
	return s.store.Queries.RevokeRefreshToken(ctx, stored.ID)
}

func (s *Service) GetMe(ctx context.Context, userID uuid.UUID) (UserDTO, error) {
	u, err := s.store.Queries.GetUserByID(ctx, userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return UserDTO{}, errs.New(errs.ErrNotFound, "user not found")
		}
		return UserDTO{}, err
	}
	return toUserDTO(u), nil
}

func (s *Service) UpdateMe(ctx context.Context, userID uuid.UUID, req UpdateMeRequest) (UserDTO, error) {
	u, err := s.store.Queries.UpdateUserProfile(ctx, sqlcgen.UpdateUserProfileParams{
		ID:        userID,
		FullName:  strings.TrimSpace(req.FullName),
		AvatarUrl: strings.TrimSpace(req.AvatarURL),
	})
	if err != nil {
		return UserDTO{}, err
	}
	return toUserDTO(u), nil
}

func (s *Service) issueTokens(ctx context.Context, u sqlcgen.User) (*AuthTokensDTO, error) {
	rawRefresh, _, refreshHash, err := crypto.RandomToken("tfrt_", 32)
	if err != nil {
		return nil, err
	}
	if _, err := s.store.Queries.CreateRefreshToken(ctx, sqlcgen.CreateRefreshTokenParams{
		ID:        crypto.NewID(),
		UserID:    u.ID,
		TokenHash: refreshHash,
		ExpiresAt: time.Now().UTC().Add(s.tokens.RefreshTTL()),
	}); err != nil {
		return nil, err
	}

	access, err := s.tokens.GenerateAccess(u.ID)
	if err != nil {
		return nil, err
	}

	return &AuthTokensDTO{
		User:         toUserDTO(u),
		AccessToken:  access,
		RefreshToken: rawRefresh,
		TokenType:    "Bearer",
		ExpiresIn:    int(s.tokens.AccessTTL().Seconds()),
	}, nil
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func buildSlug(name string, id uuid.UUID) string {
	base := strings.Trim(nonAlphaNum.ReplaceAllString(strings.ToLower(name), "-"), "-")
	if base == "" {
		base = "workspace"
	}
	if len(base) > 32 {
		base = base[:32]
	}
	// UUIDv7 encodes the timestamp prefix in the first group and random bits in the final group.
	parts := strings.Split(id.String(), "-")
	suffix := parts[len(parts)-1]
	if len(suffix) > 8 {
		suffix = suffix[len(suffix)-8:]
	}
	return base + "-" + suffix
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
