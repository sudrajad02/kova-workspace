package main

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"

	"todoflow/backend/internal/agentrun"
	"todoflow/backend/internal/apikey"
	"todoflow/backend/internal/auth"
	"todoflow/backend/internal/config"
	"todoflow/backend/internal/github"
	"todoflow/backend/internal/issue"
	"todoflow/backend/internal/mcpserver"
	"todoflow/backend/internal/platform/db"
	"todoflow/backend/internal/platform/middleware"
	"todoflow/backend/internal/platform/redis"
	"todoflow/backend/internal/project"
	"todoflow/backend/internal/workspace"
)

func setupRouter(cfg config.Config, store *db.Store, rds *redis.Client) *gin.Engine {
	if cfg.AppEnv == "production" {
		gin.SetMode(gin.ReleaseMode)
	}
	router := gin.New()
	router.Use(gin.Recovery())
	router.Use(middleware.RequestLogger())
	router.Use(cors.New(cors.Config{
		AllowOrigins:     cfg.CORSAllowedOrigins,
		AllowMethods:     []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Authorization", "Accept", "Mcp-Session-Id", "MCP-Protocol-Version"},
		ExposeHeaders:    []string{"Mcp-Session-Id"},
		AllowCredentials: true,
		MaxAge:           12 * time.Hour,
	}))

	router.GET("/healthz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	router.GET("/readyz", func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()
		if err := store.Pool.Ping(ctx); err != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"status": "postgres down"})
			return
		}
		if err := rds.RDB.Ping(ctx).Err(); err != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"status": "redis down"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	tokenMgr := auth.NewTokenManager(cfg.JWTSecret, cfg.JWTAccessTTL, cfg.JWTRefreshTTL)

	gitProvider, err := github.NewHybridGitProvider(cfg.GitHubAppID, cfg.GitHubAppPrivateKey)
	if err != nil {
		slog.Warn("github app provider disabled due to invalid key", "err", err)
		gitProvider, _ = github.NewHybridGitProvider(0, "")
	}

	authSvc := auth.NewService(store, tokenMgr)
	wsSvc := workspace.NewService(store, cfg.EncryptionKey)
	apiKeySvc := apikey.NewService(store, tokenMgr)
	projSvc := project.NewService(store)
	projSvc.SetAllowedRepoRoots(cfg.LocalRepoAllowedRoots)
	issueSvc := issue.NewService(store)
	agentRunSvc := agentrun.NewService(store, rds)
	agentRunSvc.Configure(rds, wsSvc, gitProvider, cfg.LocalRepoAllowedRoots)
	issueSvc.SetAutoDispatcher(agentRunSvc)

	authHandler := auth.NewHandler(authSvc)
	wsHandler := workspace.NewHandler(wsSvc)
	apiKeyHandler := apikey.NewHandler(apiKeySvc)
	projHandler := project.NewHandler(projSvc)
	issueHandler := issue.NewHandler(issueSvc)
	agentRunHandler := agentrun.NewHandler(agentRunSvc)
	githubHandler := github.NewHandler(gitProvider, wsSvc)

	authRequired := middleware.Auth(tokenMgr)
	wsMember := middleware.WorkspaceMember(store.Queries)

	api := router.Group("/api/v1")
	authHandler.RegisterRoutes(api, authRequired)
	wsHandler.RegisterRoutes(api, authRequired, wsMember)

	wsGroup := api.Group("/workspaces/:workspaceId", authRequired, wsMember)
	apiKeyHandler.RegisterRoutes(wsGroup)
	projHandler.RegisterRoutes(wsGroup)
	issueHandler.RegisterRoutes(wsGroup)
	agentRunHandler.RegisterRoutes(wsGroup)
	githubHandler.RegisterRoutes(wsGroup)

	// Streamable HTTP MCP Endpoint (authenticated via tf_live_... API key or tfr_... run token)
	mcpHandler := mcpserver.NewHandler(store, apiKeySvc, projSvc, issueSvc, agentRunSvc)
	router.Any("/mcp", gin.WrapH(mcpHandler))

	return router
}
