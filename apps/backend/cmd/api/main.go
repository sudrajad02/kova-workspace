package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/joho/godotenv"

	"todoflow/backend/internal/config"
	"todoflow/backend/internal/platform/db"
	"todoflow/backend/internal/platform/redis"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo})))

	_ = godotenv.Load("../../.env")
	_ = godotenv.Load()

	cfg, err := config.Load()
	if err != nil {
		slog.Error("invalid configuration", "err", err)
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
	slog.Info("postgres connected and migrations applied")

	rds, err := redis.Connect(ctx, cfg.RedisURL)
	if err != nil {
		slog.Error("failed to connect redis", "err", err)
		os.Exit(1)
	}
	defer rds.Close()
	slog.Info("redis connected")

	router := setupRouter(cfg, store, rds)

	srv := &http.Server{
		Addr:              ":" + cfg.APIPort,
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		slog.Info("todoflow api & mcp server listening", "port", cfg.APIPort, "mcp_url", cfg.MCPPublicURL)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("server crashed", "err", err)
			os.Exit(1)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	slog.Info("shutting down api server")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Error("forced shutdown", "err", err)
		os.Exit(1)
	}
	slog.Info("api server stopped cleanly")
}
