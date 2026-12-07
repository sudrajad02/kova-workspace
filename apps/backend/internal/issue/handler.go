package issue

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
	ws.GET("/projects/:projectId/issues", h.listByProject)
	ws.POST("/projects/:projectId/issues", h.create)

	ws.GET("/issues/:issueId", h.get)
	ws.PATCH("/issues/:issueId", h.update)
	ws.DELETE("/issues/:issueId", h.delete)
	ws.POST("/issues/:issueId/comments", h.addComment)
}

func (h *Handler) listByProject(c *gin.Context) {
	projectID, err := uuid.Parse(c.Param("projectId"))
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid projectId UUID", nil)
		return
	}
	items, err := h.svc.ListByProject(c.Request.Context(), middleware.WorkspaceID(c), projectID, ListFilter{
		Status:   c.Query("status"),
		Priority: c.Query("priority"),
		Search:   c.Query("search"),
	})
	if err != nil {
		response.HandleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "issues retrieved", items)
}

func (h *Handler) create(c *gin.Context) {
	projectID, err := uuid.Parse(c.Param("projectId"))
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid projectId UUID", nil)
		return
	}
	var req CreateIssueRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "invalid issue payload", err.Error())
		return
	}
	userID := middleware.UserID(c)
	item, err := h.svc.Create(c.Request.Context(), middleware.WorkspaceID(c), projectID, &userID, req)
	if err != nil {
		response.HandleError(c, err)
		return
	}
	response.Success(c, http.StatusCreated, "issue created", item)
}

func (h *Handler) get(c *gin.Context) {
	issueID, err := uuid.Parse(c.Param("issueId"))
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid issueId UUID", nil)
		return
	}
	detail, err := h.svc.GetDetail(c.Request.Context(), middleware.WorkspaceID(c), issueID)
	if err != nil {
		response.HandleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "issue detail retrieved", detail)
}

func (h *Handler) update(c *gin.Context) {
	issueID, err := uuid.Parse(c.Param("issueId"))
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid issueId UUID", nil)
		return
	}
	var req UpdateIssueRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "invalid issue update payload", err.Error())
		return
	}
	item, err := h.svc.Update(c.Request.Context(), middleware.WorkspaceID(c), issueID, req)
	if err != nil {
		response.HandleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "issue updated", item)
}

func (h *Handler) delete(c *gin.Context) {
	issueID, err := uuid.Parse(c.Param("issueId"))
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid issueId UUID", nil)
		return
	}
	if err := h.svc.Delete(c.Request.Context(), middleware.WorkspaceID(c), issueID); err != nil {
		response.HandleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "issue deleted", nil)
}

func (h *Handler) addComment(c *gin.Context) {
	issueID, err := uuid.Parse(c.Param("issueId"))
	if err != nil {
		response.Error(c, http.StatusBadRequest, "invalid issueId UUID", nil)
		return
	}
	var req AddCommentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "invalid comment payload", err.Error())
		return
	}
	userID := middleware.UserID(c)
	comment, err := h.svc.AddComment(c.Request.Context(), middleware.WorkspaceID(c), issueID, "user", &userID, nil, req.Body)
	if err != nil {
		response.HandleError(c, err)
		return
	}
	response.Success(c, http.StatusCreated, "comment added", comment)
}
