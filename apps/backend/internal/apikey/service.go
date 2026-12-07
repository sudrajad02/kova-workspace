package apikey

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"todoflow/backend/internal/auth"
	"todoflow/backend/internal/platform/crypto"
	"todoflow/backend/internal/platform/db"
	"todoflow/backend/internal/platform/db/sqlcgen"
	"todoflow/backend/internal/platform/errs"
)

// AuthPrincipal represents the authenticated caller of an MCP request (either PAT or scoped sandbox Run Token).
type AuthPrincipal struct {
	Kind        string // "api_key" | "run_token"
	WorkspaceID uuid.UUID
	UserID      uuid.UUID
	Scopes      []string
	RunIssueID  uuid.UUID
	RunID       uuid.UUID
}

func (p AuthPrincipal) HasScope(scope string) bool {
	return slices.Contains(p.Scopes, scope)
}

type Service struct {
	store  *db.Store
	tokens *auth.TokenManager
}

func NewService(store *db.Store, tokens *auth.TokenManager) *Service {
	return &Service{store: store, tokens: tokens}
}

func (s *Service) List(ctx context.Context, workspaceID uuid.UUID) ([]APIKeyDTO, error) {
	rows, err := s.store.Queries.ListAPIKeysByWorkspace(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	out := make([]APIKeyDTO, 0, len(rows))
	for _, r := range rows {
		out = append(out, APIKeyDTO{
			ID:          r.ID,
			WorkspaceID: r.WorkspaceID,
			UserID:      r.UserID,
			Name:        r.Name,
			KeyPrefix:   r.KeyPrefix,
			Scopes:      r.Scopes,
			LastUsedAt:  r.LastUsedAt,
			ExpiresAt:   r.ExpiresAt,
			RevokedAt:   r.RevokedAt,
			CreatedAt:   r.CreatedAt,
		})
	}
	return out, nil
}

func (s *Service) Create(ctx context.Context, workspaceID, userID uuid.UUID, req CreateAPIKeyRequest) (APIKeyCreatedDTO, error) {
	scopes := sanitizeScopes(req.Scopes)
	plain, prefix, hash, err := crypto.RandomToken(LiveKeyPrefix, 24)
	if err != nil {
		return APIKeyCreatedDTO{}, err
	}

	row, err := s.store.Queries.CreateAPIKey(ctx, sqlcgen.CreateAPIKeyParams{
		ID:          crypto.NewID(),
		WorkspaceID: workspaceID,
		UserID:      userID,
		Name:        strings.TrimSpace(req.Name),
		KeyPrefix:   prefix,
		KeyHash:     hash,
		Scopes:      scopes,
		ExpiresAt:   nil,
	})
	if err != nil {
		return APIKeyCreatedDTO{}, err
	}

	return APIKeyCreatedDTO{
		APIKey:       toDTO(row),
		PlaintextKey: plain,
	}, nil
}

func (s *Service) Revoke(ctx context.Context, workspaceID, keyID uuid.UUID) error {
	affected, err := s.store.Queries.RevokeAPIKey(ctx, sqlcgen.RevokeAPIKeyParams{
		ID:          keyID,
		WorkspaceID: workspaceID,
	})
	if err != nil {
		return err
	}
	if affected == 0 {
		return errs.New(errs.ErrNotFound, "api key not found or already revoked")
	}
	return nil
}

// AuthenticateMCPToken verifies either a Personal API Key (tf_live_...) or a Sandbox Run Token (tfr_...).
func (s *Service) AuthenticateMCPToken(ctx context.Context, rawToken string) (*AuthPrincipal, error) {
	token := strings.TrimSpace(rawToken)
	if token == "" {
		return nil, errs.New(errs.ErrUnauthorized, "missing mcp bearer token")
	}

	if strings.HasPrefix(token, auth.RunTokenPrefix) {
		scope, err := s.tokens.ParseRunToken(token)
		if err != nil {
			return nil, errs.New(errs.ErrUnauthorized, "invalid or expired run token")
		}
		return &AuthPrincipal{
			Kind:        "run_token",
			WorkspaceID: scope.WorkspaceID,
			Scopes:      []string{"issues:read", "issues:write"},
			RunIssueID:  scope.IssueID,
			RunID:       scope.RunID,
		}, nil
	}

	if !strings.HasPrefix(token, LiveKeyPrefix) {
		return nil, errs.New(errs.ErrUnauthorized, "invalid api key format")
	}

	hash := crypto.SHA256Hex(token)
	key, err := s.store.Queries.GetActiveAPIKeyByHash(ctx, hash)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, errs.New(errs.ErrUnauthorized, "invalid or revoked api key")
		}
		return nil, err
	}

	// Best-effort touch last used timestamp
	_ = s.store.Queries.TouchAPIKeyLastUsed(ctx, key.ID)

	return &AuthPrincipal{
		Kind:        "api_key",
		WorkspaceID: key.WorkspaceID,
		UserID:      key.UserID,
		Scopes:      key.Scopes,
	}, nil
}

func sanitizeScopes(input []string) []string {
	if len(input) == 0 {
		return append([]string(nil), DefaultScopes...)
	}
	valid := map[string]bool{
		"issues:read":  true,
		"issues:write": true,
		"agents:run":   true,
	}
	seen := make(map[string]bool)
	var out []string
	for _, s := range input {
		s = strings.TrimSpace(s)
		if valid[s] && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	if len(out) == 0 {
		return append([]string(nil), DefaultScopes...)
	}
	return out
}
