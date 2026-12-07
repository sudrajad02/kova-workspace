package main

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/hibiken/asynq"
	"github.com/joho/godotenv"

	"todoflow/backend/internal/auth"
	"todoflow/backend/internal/config"
	"todoflow/backend/internal/github"
	"todoflow/backend/internal/issue"
	"todoflow/backend/internal/orchestrator"
	"todoflow/backend/internal/platform/db"
	"todoflow/backend/internal/platform/redis"
	"todoflow/backend/internal/workspace"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo})))

	_ = godotenv.Load("../../.env")
	_ = godotenv.Load()

	cfg, err := config.Load()
	if err != nil {
		slog.Error("invalid worker configuration", "err", err)
		os.Exit(1)
	}

	ctx := context.Background()
	store, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		slog.Error("failed to connect postgres", "err", err)
		os.Exit(1)
	}
	defer store.Close()

	if err := db.RunMigrations(cfg.DatabaseURL); err != nil {
		slog.Error("failed to apply database migrations", "err", err)
		os.Exit(1)
	}

	rds, err := redis.Connect(ctx, cfg.RedisURL)
	if err != nil {
		slog.Error("failed to connect redis", "err", err)
		os.Exit(1)
	}
	defer rds.Close()

	gitProvider, err := github.NewHybridGitProvider(cfg.GitHubAppID, cfg.GitHubAppPrivateKey)
	if err != nil {
		slog.Warn("github app provider disabled due to invalid key", "err", err)
		gitProvider, _ = github.NewHybridGitProvider(0, "")
	}

	tokenMgr := auth.NewTokenManager(cfg.JWTSecret, cfg.JWTAccessTTL, cfg.JWTRefreshTTL)
	wsSvc := workspace.NewService(store, cfg.EncryptionKey)
	issueSvc := issue.NewService(store)

	localProvider := orchestrator.NewLocalWorktreeProvider(cfg.LocalRepoAllowedRoots, cfg.WorktreeBaseDir)
	dockerProvider := orchestrator.NewDockerSandboxProvider(cfg.SandboxDockerImage)

	executor := orchestrator.NewExecutor(
		cfg,
		store,
		rds,
		tokenMgr,
		wsSvc,
		issueSvc,
		gitProvider,
		localProvider,
		dockerProvider,
	)

	asynqOpt, err := asynq.ParseRedisURI(cfg.RedisURL)
	if err != nil {
		slog.Error("invalid redis url for asynq worker", "err", err)
		os.Exit(1)
	}

	srv := asynq.NewServer(asynqOpt, asynq.Config{
		Concurrency: 4,
	})

	mux := asynq.NewServeMux()
	mux.HandleFunc(redis.TaskTypeAgentRunExecute, func(taskCtx context.Context, t *asynq.Task) error {
		var payload redis.AgentRunTaskPayload
		if err := json.Unmarshal(t.Payload(), &payload); err != nil {
			return err
		}
		slog.Info("executing agent run task",
			"run_id", payload.AgentRunID,
			"issue_id", payload.IssueID,
		)
		return executor.Execute(taskCtx, payload)
	})

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	hbCtx, stopHB := context.WithCancel(context.Background())
	defer stopHB()
	hostname, _ := os.Hostname()
	_ = rds.SetWorkerHeartbeat(hbCtx, hostname)
	go func() {
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-hbCtx.Done():
				return
			case <-ticker.C:
				_ = rds.SetWorkerHeartbeat(hbCtx, hostname)
			}
		}
	}()

	go func() {
		<-quit
		slog.Info("shutting down worker")
		stopHB()
		srv.Shutdown()
	}()

	slog.Info("todoflow hybrid agent worker started",
		"worktree_dir", cfg.WorktreeBaseDir,
		"docker_image", cfg.SandboxDockerImage,
	)
	if err := srv.Run(mux); err != nil {
		slog.Error("worker stopped with error", "err", err)
		os.Exit(1)
	}
}
