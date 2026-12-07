package workspace

import (
	"context"
	"errors"
	"regexp"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"todoflow/backend/internal/platform/crypto"
	"todoflow/backend/internal/platform/db"
	"todoflow/backend/internal/platform/db/sqlcgen"
	"todoflow/backend/internal/platform/errs"
)

var slugClean = regexp.MustCompile(`[^a-z0-9-]+`)

type Service struct {
	store         *db.Store
	encryptionKey []byte
}

func NewService(store *db.Store, encryptionKey []byte) *Service {
	return &Service{store: store, encryptionKey: encryptionKey}
}

func (s *Service) ListForUser(ctx context.Context, userID uuid.UUID) ([]WorkspaceDTO, error) {
	rows, err := s.store.Queries.ListWorkspacesForUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]WorkspaceDTO, 0, len(rows))
	for _, r := range rows {
		out = append(out, WorkspaceDTO{
			ID:         r.ID,
			Name:       r.Name,
			Slug:       r.Slug,
			OwnerID:    r.OwnerID,
			MemberRole: r.MemberRole,
			CreatedAt:  r.CreatedAt,
		})
	}
	return out, nil
}

func (s *Service) Create(ctx context.Context, userID uuid.UUID, req CreateWorkspaceRequest) (WorkspaceDTO, error) {
	wsID := crypto.NewID()
	name := strings.TrimSpace(req.Name)
	slug := normalizeSlug(req.Slug)
	if slug == "" {
		slug = normalizeSlug(name) + "-" + strings.Split(wsID.String(), "-")[0]
	}

	var ws sqlcgen.Workspace
	err := s.store.WithTx(ctx, func(q *sqlcgen.Queries) error {
		var txErr error
		ws, txErr = q.CreateWorkspace(ctx, sqlcgen.CreateWorkspaceParams{
			ID:      wsID,
			Name:    name,
			Slug:    slug,
			OwnerID: userID,
		})
		if txErr != nil {
			if isUniqueViolation(txErr) {
				return errs.New(errs.ErrConflict, "workspace slug already exists")
			}
			return txErr
		}
		_, txErr = q.AddWorkspaceMember(ctx, sqlcgen.AddWorkspaceMemberParams{
			WorkspaceID: ws.ID,
			UserID:      userID,
			Role:        "owner",
		})
		return txErr
	})
	if err != nil {
		return WorkspaceDTO{}, err
	}

	return WorkspaceDTO{
		ID:         ws.ID,
		Name:       ws.Name,
		Slug:       ws.Slug,
		OwnerID:    ws.OwnerID,
		MemberRole: "owner",
		CreatedAt:  ws.CreatedAt,
	}, nil
}

func (s *Service) ListMembers(ctx context.Context, workspaceID uuid.UUID) ([]MemberDTO, error) {
	rows, err := s.store.Queries.ListWorkspaceMembers(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	out := make([]MemberDTO, 0, len(rows))
	for _, r := range rows {
		out = append(out, MemberDTO{
			WorkspaceID: r.WorkspaceID,
			UserID:      r.UserID,
			Role:        r.Role,
			FullName:    r.FullName,
			Email:       r.Email,
			AvatarURL:   r.AvatarUrl,
			CreatedAt:   r.CreatedAt,
		})
	}
	return out, nil
}

func (s *Service) AddMember(ctx context.Context, workspaceID uuid.UUID, req AddMemberRequest) (MemberDTO, error) {
	email := strings.ToLower(strings.TrimSpace(req.Email))
	u, err := s.store.Queries.GetUserByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return MemberDTO{}, errs.New(errs.ErrNotFound, "no user registered with that email")
		}
		return MemberDTO{}, err
	}

	m, err := s.store.Queries.AddWorkspaceMember(ctx, sqlcgen.AddWorkspaceMemberParams{
		WorkspaceID: workspaceID,
		UserID:      u.ID,
		Role:        req.Role,
	})
	if err != nil {
		return MemberDTO{}, err
	}
	return MemberDTO{
		WorkspaceID: m.WorkspaceID,
		UserID:      m.UserID,
		Role:        m.Role,
		FullName:    u.FullName,
		Email:       u.Email,
		AvatarURL:   u.AvatarUrl,
		CreatedAt:   m.CreatedAt,
	}, nil
}

func (s *Service) RemoveMember(ctx context.Context, workspaceID, targetUserID uuid.UUID) error {
	ws, err := s.store.Queries.GetWorkspaceByID(ctx, workspaceID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return errs.New(errs.ErrNotFound, "workspace not found")
		}
		return err
	}
	if ws.OwnerID == targetUserID {
		return errs.New(errs.ErrBadInput, "cannot remove the workspace owner")
	}
	return s.store.Queries.RemoveWorkspaceMember(ctx, sqlcgen.RemoveWorkspaceMemberParams{
		WorkspaceID: workspaceID,
		UserID:      targetUserID,
	})
}

func (s *Service) ListSecrets(ctx context.Context, workspaceID uuid.UUID) ([]SecretDTO, error) {
	rows, err := s.store.Queries.ListWorkspaceSecrets(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	out := make([]SecretDTO, 0, len(rows))
	for _, r := range rows {
		out = append(out, SecretDTO{
			ID:          r.ID,
			WorkspaceID: r.WorkspaceID,
			Provider:    r.Provider,
			Label:       r.Label,
			KeyHint:     r.KeyHint,
			CreatedAt:   r.CreatedAt,
			UpdatedAt:   r.UpdatedAt,
		})
	}
	return out, nil
}

func (s *Service) UpsertSecret(ctx context.Context, workspaceID, userID uuid.UUID, req UpsertSecretRequest) (SecretDTO, error) {
	trimmedVal := strings.TrimSpace(req.Value)
	encrypted, err := crypto.EncryptAESGCM(s.encryptionKey, trimmedVal)
	if err != nil {
		return SecretDTO{}, err
	}

	row, err := s.store.Queries.UpsertWorkspaceSecret(ctx, sqlcgen.UpsertWorkspaceSecretParams{
		ID:             crypto.NewID(),
		WorkspaceID:    workspaceID,
		Provider:       req.Provider,
		Label:          strings.TrimSpace(req.Label),
		EncryptedValue: encrypted,
		KeyHint:        crypto.KeyHint(trimmedVal),
		CreatedBy:      userID,
	})
	if err != nil {
		return SecretDTO{}, err
	}

	return SecretDTO{
		ID:          row.ID,
		WorkspaceID: row.WorkspaceID,
		Provider:    row.Provider,
		Label:       row.Label,
		KeyHint:     row.KeyHint,
		CreatedAt:   row.CreatedAt,
		UpdatedAt:   row.UpdatedAt,
	}, nil
}

func (s *Service) DeleteSecret(ctx context.Context, workspaceID, secretID uuid.UUID) error {
	affected, err := s.store.Queries.DeleteWorkspaceSecret(ctx, sqlcgen.DeleteWorkspaceSecretParams{
		ID:          secretID,
		WorkspaceID: workspaceID,
	})
	if err != nil {
		return err
	}
	if affected == 0 {
		return errs.New(errs.ErrNotFound, "secret not found")
	}
	return nil
}

// GetDecryptedSecret retrieves and decrypts the latest workspace secret for a provider (for internal worker/GitHub use).
func (s *Service) GetDecryptedSecret(ctx context.Context, workspaceID uuid.UUID, provider string) (string, error) {
	row, err := s.store.Queries.GetWorkspaceSecretByProvider(ctx, sqlcgen.GetWorkspaceSecretByProviderParams{
		WorkspaceID: workspaceID,
		Provider:    provider,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", errs.New(errs.ErrNotFound, "secret not configured for provider")
		}
		return "", err
	}
	return crypto.DecryptAESGCM(s.encryptionKey, row.EncryptedValue)
}

func normalizeSlug(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	s = strings.ReplaceAll(s, " ", "-")
	s = slugClean.ReplaceAllString(s, "-")
	return strings.Trim(s, "-")
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
