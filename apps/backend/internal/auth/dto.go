package auth

import (
	"time"

	"github.com/google/uuid"

	"todoflow/backend/internal/platform/db/sqlcgen"
)

type RegisterRequest struct {
	FullName string `json:"full_name" binding:"required,min=2,max=120"`
	Email    string `json:"email" binding:"required,email,max=255"`
	Password string `json:"password" binding:"required,min=8,max=72"`
}

type LoginRequest struct {
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required"`
}

type RefreshRequest struct {
	RefreshToken string `json:"refresh_token" binding:"required"`
}

type LogoutRequest struct {
	RefreshToken string `json:"refresh_token" binding:"required"`
}

type UpdateMeRequest struct {
	FullName  string `json:"full_name" binding:"required,min=2,max=120"`
	AvatarURL string `json:"avatar_url" binding:"max=500"`
}

type UserDTO struct {
	ID        uuid.UUID `json:"id"`
	FullName  string    `json:"full_name"`
	Email     string    `json:"email"`
	AvatarURL string    `json:"avatar_url"`
	CreatedAt time.Time `json:"created_at"`
}

type WorkspaceDTO struct {
	ID         uuid.UUID `json:"id"`
	Name       string    `json:"name"`
	Slug       string    `json:"slug"`
	OwnerID    uuid.UUID `json:"owner_id"`
	MemberRole string    `json:"member_role"`
	CreatedAt  time.Time `json:"created_at"`
}

type AuthTokensDTO struct {
	User             UserDTO       `json:"user"`
	AccessToken      string        `json:"access_token"`
	RefreshToken     string        `json:"refresh_token"`
	TokenType        string        `json:"token_type"`
	ExpiresIn        int           `json:"expires_in"`
	DefaultWorkspace *WorkspaceDTO `json:"default_workspace,omitempty"`
}

func toUserDTO(u sqlcgen.User) UserDTO {
	return UserDTO{
		ID:        u.ID,
		FullName:  u.FullName,
		Email:     u.Email,
		AvatarURL: u.AvatarUrl,
		CreatedAt: u.CreatedAt,
	}
}
