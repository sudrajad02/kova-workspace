package response

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"todoflow/backend/internal/platform/errs"
)

type APIResponse struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
	Error   any    `json:"error,omitempty"`
}

func Success(c *gin.Context, statusCode int, message string, data any) {
	c.JSON(statusCode, APIResponse{
		Success: true,
		Message: message,
		Data:    data,
	})
}

func Error(c *gin.Context, statusCode int, message string, detail any) {
	c.JSON(statusCode, APIResponse{
		Success: false,
		Message: message,
		Error:   detail,
	})
}

// HandleError maps domain sentinel errors to consistent HTTP status codes.
func HandleError(c *gin.Context, err error) {
	status := http.StatusInternalServerError
	msg := "internal server error"

	switch {
	case errors.Is(err, errs.ErrBadInput):
		status = http.StatusBadRequest
		msg = err.Error()
	case errors.Is(err, errs.ErrUnauthorized):
		status = http.StatusUnauthorized
		msg = err.Error()
	case errors.Is(err, errs.ErrForbidden):
		status = http.StatusForbidden
		msg = err.Error()
	case errors.Is(err, errs.ErrNotFound):
		status = http.StatusNotFound
		msg = err.Error()
	case errors.Is(err, errs.ErrConflict):
		status = http.StatusConflict
		msg = err.Error()
	default:
		slog.Error("unhandled request error", "path", c.Request.URL.Path, "err", err)
	}

	Error(c, status, msg, nil)
}
