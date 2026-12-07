package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"todoflow/backend/internal/platform/response"
)

const ctxUserID = "user_id"

type AccessTokenParser interface {
	ParseAccess(token string) (uuid.UUID, error)
}

func Auth(parser AccessTokenParser) gin.HandlerFunc {
	return func(c *gin.Context) {
		raw := strings.TrimSpace(c.GetHeader("Authorization"))
		if raw == "" || !strings.HasPrefix(strings.ToLower(raw), "bearer ") {
			response.Error(c, http.StatusUnauthorized, "missing or invalid authorization header", nil)
			c.Abort()
			return
		}
		token := strings.TrimSpace(raw[len("bearer "):])
		userID, err := parser.ParseAccess(token)
		if err != nil {
			response.Error(c, http.StatusUnauthorized, "invalid or expired token", nil)
			c.Abort()
			return
		}
		c.Set(ctxUserID, userID)
		c.Next()
	}
}

func UserID(c *gin.Context) uuid.UUID {
	val, exists := c.Get(ctxUserID)
	if !exists {
		return uuid.Nil
	}
	id, _ := val.(uuid.UUID)
	return id
}
