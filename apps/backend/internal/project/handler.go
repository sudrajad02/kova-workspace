package project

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
	g := ws.Group("/projects")
	g.GET("", h.list)
	g.POST("", h.create)
	g.POST("/inspect-local-repo", h.inspectLocalRepo)
	g.GET("/:projectId", h.get)
	g.GET("/:projectId/local-git-status", h.localGitStatus)
	g.PATCH("/:projectId", h.update)
	g.DELETE("/:projectId", middleware.RequireRoles("owner", "admin"), h.delete)
}

func (h *Handler) list(c *gin.Context) {
	items, err := h.svc.List(c.Request.Context(), middleware.WorkspaceID(c))
	if err != nil {
		response.HandleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "projects retrieved", items)
}

func (h *Handler) create(c *gin.Context) {
	var req CreateProjectRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "invalid project payload", err.Error())
		return
	}
	p, err := h.svc.Create(c.Request.Context(), middleware.WorkspaceID(c), req)
	if err != nil {
		response.HandleError(c, err)
		return
	}
	response.Success(c, http.StatusCreated, "project created", p)
}

func (h *Handler) get(c *gin.Context) {
	projectID, err := uuid.Parse(c.Param("projectId"))
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid projectId UUID", nil)
		return
	}
	p, err := h.svc.Get(c.Request.Context(), middleware.WorkspaceID(c), projectID)
	if err != nil {
		response.HandleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "project retrieved", p)
}

func (h *Handler) update(c *gin.Context) {
	projectID, err := uuid.Parse(c.Param("projectId"))
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid projectId UUID", nil)
		return
	}
	var req UpdateProjectRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "invalid project update payload", err.Error())
		return
	}
	p, err := h.svc.Update(c.Request.Context(), middleware.WorkspaceID(c), projectID, req)
	if err != nil {
		response.HandleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "project updated", p)
}

func (h *Handler) inspectLocalRepo(c *gin.Context) {
	var req InspectLocalRepoRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "invalid inspect local repo payload", err.Error())
		return
	}
	status := h.svc.InspectLocalRepoPath(c.Request.Context(), req.LocalRepoPath)
	response.Success(c, http.StatusOK, "local repository inspected", status)
}

func (h *Handler) localGitStatus(c *gin.Context) {
	projectID, err := uuid.Parse(c.Param("projectId"))
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid projectId UUID", nil)
		return
	}
	status, err := h.svc.GetLocalGitStatus(c.Request.Context(), middleware.WorkspaceID(c), projectID)
	if err != nil {
		response.HandleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "local git status retrieved", status)
}

func (h *Handler) delete(c *gin.Context) {
	projectID, err := uuid.Parse(c.Param("projectId"))
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid projectId UUID", nil)
		return
	}
	if err := h.svc.Delete(c.Request.Context(), middleware.WorkspaceID(c), projectID); err != nil {
		response.HandleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "project deleted", nil)
}
