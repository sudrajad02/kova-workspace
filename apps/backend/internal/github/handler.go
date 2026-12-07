package github

import (
	"context"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"todoflow/backend/internal/platform/errs"
	"todoflow/backend/internal/platform/middleware"
	"todoflow/backend/internal/platform/response"
)

type SecretReader interface {
	GetDecryptedSecret(ctx context.Context, workspaceID uuid.UUID, provider string) (string, error)
}

type VerifyResult struct {
	AuthMode     string       `json:"auth_mode"`
	AccountLogin string       `json:"account_login"`
	Repositories []Repository `json:"repositories"`
}

type Handler struct {
	provider *HybridGitProvider
	secrets  SecretReader
}

func NewHandler(provider *HybridGitProvider, secrets SecretReader) *Handler {
	return &Handler{provider: provider, secrets: secrets}
}

func (h *Handler) RegisterRoutes(ws *gin.RouterGroup) {
	ws.POST("/github/verify", middleware.RequireRoles("owner", "admin"), h.verify)
}

func (h *Handler) verify(c *gin.Context) {
	if h.provider == nil || h.secrets == nil {
		response.Error(c, http.StatusServiceUnavailable, "github provider is unavailable", nil)
		return
	}

	wsID := middleware.WorkspaceID(c)
	pat, err := h.secrets.GetDecryptedSecret(c.Request.Context(), wsID, "github_pat")
	if err != nil || strings.TrimSpace(pat) == "" {
		response.HandleError(c, errs.New(errs.ErrBadInput, "save a github_pat secret in Settings -> LLM Keys (BYOK) before verifying"))
		return
	}

	login, err := h.provider.GetAuthenticatedUser(c.Request.Context(), pat)
	if err != nil {
		response.HandleError(c, errs.Wrap(errs.ErrBadInput, "GitHub PAT verification failed: "+err.Error(), err))
		return
	}

	repos, err := h.provider.ListRepositories(c.Request.Context(), Installation{
		AuthMode:    "pat_fallback",
		AccessToken: pat,
	})
	if err != nil {
		response.HandleError(c, errs.Wrap(errs.ErrBadInput, "failed to list repositories: "+err.Error(), err))
		return
	}

	response.Success(c, http.StatusOK, "GitHub connection verified", VerifyResult{
		AuthMode:     "pat_fallback",
		AccountLogin: login,
		Repositories: repos,
	})
}
