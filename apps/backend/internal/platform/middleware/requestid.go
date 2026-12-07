package middleware

import (
	"log/slog"
	"time"

	"github.com/gin-gonic/gin"

	"todoflow/backend/internal/platform/crypto"
)

const ctxRequestID = "request_id"

func RequestLogger() gin.HandlerFunc {
	return func(c *gin.Context) {
		reqID := c.GetHeader("X-Request-ID")
		if reqID == "" {
			reqID = crypto.NewID().String()
		}
		c.Set(ctxRequestID, reqID)
		c.Header("X-Request-ID", reqID)

		start := time.Now()
		c.Next()
		slog.Info("http_request",
			"request_id", reqID,
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"status", c.Writer.Status(),
			"duration_ms", time.Since(start).Milliseconds(),
		)
	}
}
