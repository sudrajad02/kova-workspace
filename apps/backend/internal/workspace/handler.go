package workspace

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

func (h *Handler) RegisterRoutes(api *gin.RouterGroup, authRequired gin.HandlerFunc, wsMember gin.HandlerFunc) {
	wsRoot := api.Group("/workspaces", authRequired)
	wsRoot.GET("", h.listWorkspaces)
	wsRoot.POST("", h.createWorkspace)

	ws := wsRoot.Group("/:workspaceId", wsMember)
	ws.GET("/members", h.listMembers)
	ws.POST("/members", middleware.RequireRoles("owner", "admin"), h.addMember)
	ws.DELETE("/members/:userId", middleware.RequireRoles("owner", "admin"), h.removeMember)

	ws.GET("/secrets", middleware.RequireRoles("owner", "admin"), h.listSecrets)
	ws.PUT("/secrets", middleware.RequireRoles("owner", "admin"), h.upsertSecret)
	ws.DELETE("/secrets/:secretId", middleware.RequireRoles("owner", "admin"), h.deleteSecret)
}

func (h *Handler) listWorkspaces(c *gin.Context) {
	items, err := h.svc.ListForUser(c.Request.Context(), middleware.UserID(c))
	if err != nil {
		response.HandleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "workspaces retrieved", items)
}

func (h *Handler) createWorkspace(c *gin.Context) {
	var req CreateWorkspaceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "invalid workspace payload", err.Error())
		return
	}
	ws, err := h.svc.Create(c.Request.Context(), middleware.UserID(c), req)
	if err != nil {
		response.HandleError(c, err)
		return
	}
	response.Success(c, http.StatusCreated, "workspace created", ws)
}

func (h *Handler) listMembers(c *gin.Context) {
	members, err := h.svc.ListMembers(c.Request.Context(), middleware.WorkspaceID(c))
	if err != nil {
		response.HandleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "members retrieved", members)
}

func (h *Handler) addMember(c *gin.Context) {
	var req AddMemberRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "invalid member request", err.Error())
		return
	}
	member, err := h.svc.AddMember(c.Request.Context(), middleware.WorkspaceID(c), req)
	if err != nil {
		response.HandleError(c, err)
		return
	}
	response.Success(c, http.StatusCreated, "member added", member)
}

func (h *Handler) removeMember(c *gin.Context) {
	targetID, err := uuid.Parse(c.Param("userId"))
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid userId UUID", nil)
		return
	}
	if err := h.svc.RemoveMember(c.Request.Context(), middleware.WorkspaceID(c), targetID); err != nil {
		response.HandleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "member removed", nil)
}

func (h *Handler) listSecrets(c *gin.Context) {
	secrets, err := h.svc.ListSecrets(c.Request.Context(), middleware.WorkspaceID(c))
	if err != nil {
		response.HandleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "secrets retrieved", secrets)
}

func (h *Handler) upsertSecret(c *gin.Context) {
	var req UpsertSecretRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "invalid secret payload", err.Error())
		return
	}
	sec, err := h.svc.UpsertSecret(c.Request.Context(), middleware.WorkspaceID(c), middleware.UserID(c), req)
	if err != nil {
		response.HandleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "secret saved", sec)
}

func (h *Handler) deleteSecret(c *gin.Context) {
	secretID, err := uuid.Parse(c.Param("secretId"))
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid secretId UUID", nil)
		return
	}
	if err := h.svc.DeleteSecret(c.Request.Context(), middleware.WorkspaceID(c), secretID); err != nil {
		response.HandleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "secret deleted", nil)
}
