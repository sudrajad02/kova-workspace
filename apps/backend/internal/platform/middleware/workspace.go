package middleware

import (
	"errors"
	"net/http"
	"slices"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"todoflow/backend/internal/platform/db/sqlcgen"
	"todoflow/backend/internal/platform/response"
)

const (
	ctxWorkspaceID   = "workspace_id"
	ctxWorkspaceRole = "workspace_role"
)

func WorkspaceMember(q sqlcgen.Querier) gin.HandlerFunc {
	return func(c *gin.Context) {
		wsID, err := uuid.Parse(c.Param("workspaceId"))
		if err != nil {
			response.Error(c, http.StatusBadRequest, "invalid workspaceId UUID", nil)
			c.Abort()
			return
		}
		userID := UserID(c)
		if userID == uuid.Nil {
			response.Error(c, http.StatusUnauthorized, "unauthorized", nil)
			c.Abort()
			return
		}

		member, err := q.GetWorkspaceMember(c.Request.Context(), sqlcgen.GetWorkspaceMemberParams{
			WorkspaceID: wsID,
			UserID:      userID,
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				response.Error(c, http.StatusForbidden, "you do not have access to this workspace", nil)
				c.Abort()
				return
			}
			response.HandleError(c, err)
			c.Abort()
			return
		}

		c.Set(ctxWorkspaceID, wsID)
		c.Set(ctxWorkspaceRole, member.Role)
		c.Next()
	}
}

func RequireRoles(allowed ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		role := WorkspaceRole(c)
		if !slices.Contains(allowed, role) {
			response.Error(c, http.StatusForbidden, "insufficient workspace permissions", nil)
			c.Abort()
			return
		}
		c.Next()
	}
}

func WorkspaceID(c *gin.Context) uuid.UUID {
	val, _ := c.Get(ctxWorkspaceID)
	id, _ := val.(uuid.UUID)
	return id
}

func WorkspaceRole(c *gin.Context) string {
	val, _ := c.Get(ctxWorkspaceRole)
	role, _ := val.(string)
	return role
}
