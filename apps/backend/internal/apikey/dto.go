package apikey

import (
	"time"

	"github.com/google/uuid"

	"todoflow/backend/internal/platform/db/sqlcgen"
)

const LiveKeyPrefix = "tf_live_"

var DefaultScopes = []string{"issues:read", "issues:write", "agents:run"}

type CreateAPIKeyRequest struct {
	Name   string   `json:"name" binding:"required,min=2,max=120"`
	Scopes []string `json:"scopes"`
}

type APIKeyDTO struct {
	ID          uuid.UUID  `json:"id"`
	WorkspaceID uuid.UUID  `json:"workspace_id"`
	UserID      uuid.UUID  `json:"user_id"`
	Name        string     `json:"name"`
	KeyPrefix   string     `json:"key_prefix"`
	Scopes      []string   `json:"scopes"`
	LastUsedAt  *time.Time `json:"last_used_at"`
	ExpiresAt   *time.Time `json:"expires_at"`
	RevokedAt   *time.Time `json:"revoked_at"`
	CreatedAt   time.Time  `json:"created_at"`
}

type APIKeyCreatedDTO struct {
	APIKey       APIKeyDTO `json:"api_key"`
	PlaintextKey string    `json:"plaintext_key"`
}

func toDTO(k sqlcgen.ApiKey) APIKeyDTO {
	return APIKeyDTO{
		ID:          k.ID,
		WorkspaceID: k.WorkspaceID,
		UserID:      k.UserID,
		Name:        k.Name,
		KeyPrefix:   k.KeyPrefix,
		Scopes:      k.Scopes,
		LastUsedAt:  k.LastUsedAt,
		ExpiresAt:   k.ExpiresAt,
		RevokedAt:   k.RevokedAt,
		CreatedAt:   k.CreatedAt,
	}
}
