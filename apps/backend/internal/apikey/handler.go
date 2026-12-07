package apikey

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"todoflow/backend/internal/platform/middleware"
	"todoflow/backend/internal/platform/response"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) RegisterRoutes(ws *gin.RouterGroup) {
	g := ws.Group("/api-keys")
	g.GET("", h.list)
	g.POST("", h.create)
	g.DELETE("/:keyId", h.revoke)
}

func (h *Handler) list(c *gin.Context) {
	items, err := h.svc.List(c.Request.Context(), middleware.WorkspaceID(c))
	if err != nil {
		response.HandleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "api keys retrieved", items)
}

func (h *Handler) create(c *gin.Context) {
	var req CreateAPIKeyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "invalid api key payload", err.Error())
		return
	}
	created, err := h.svc.Create(c.Request.Context(), middleware.WorkspaceID(c), middleware.UserID(c), req)
	if err != nil {
		response.HandleError(c, err)
		return
	}
	response.Success(c, http.StatusCreated, "api key created", created)
}

func (h *Handler) revoke(c *gin.Context) {
	keyID, err := uuid.Parse(c.Param("keyId"))
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid keyId UUID", nil)
		return
	}
	if err := h.svc.Revoke(c.Request.Context(), middleware.WorkspaceID(c), keyID); err != nil {
		response.HandleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "api key revoked", nil)
}
