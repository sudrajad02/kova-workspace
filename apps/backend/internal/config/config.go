package config

import (
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	AppEnv                string
	APIPort               string
	DatabaseURL           string
	RedisURL              string
	CORSAllowedOrigins    []string
	JWTSecret             string
	JWTAccessTTL          time.Duration
	JWTRefreshTTL         time.Duration
	EncryptionKey         []byte
	MCPPublicURL          string
	MCPSandboxURL         string
	LocalRepoAllowedRoots []string
	WorktreeBaseDir       string
	SandboxDockerImage    string
	SandboxTimeout        time.Duration
	SandboxCPULimitNano   int64
	SandboxMemoryBytes    int64
	GitHubAppID           int64
	GitHubAppPrivateKey   string
}

func Load() (Config, error) {
	accessMins := getEnvInt("JWT_ACCESS_TTL_MINUTES", 15)
	refreshHours := getEnvInt("JWT_REFRESH_TTL_HOURS", 168)

	encRaw := os.Getenv("ENCRYPTION_KEY_BASE64")
	var encKey []byte
	if encRaw != "" {
		decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(encRaw))
		if err != nil {
			return Config{}, fmt.Errorf("invalid ENCRYPTION_KEY_BASE64: %w", err)
		}
		encKey = decoded
	}

	mcpPublicURL := getEnv("MCP_PUBLIC_URL", "http://localhost:8080/mcp")
	mcpSandboxURL := strings.TrimSpace(os.Getenv("MCP_SANDBOX_URL"))
	if mcpSandboxURL == "" {
		mcpSandboxURL = deriveSandboxMCPURL(mcpPublicURL)
	}

	appEnv := getEnv("APP_ENV", "development")
	allowedRoots := splitAndTrim(os.Getenv("LOCAL_REPO_ALLOWED_ROOTS"))
	if len(allowedRoots) == 0 && appEnv != "production" {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			allowedRoots = append(allowedRoots, home)
		}
		if tmp := os.TempDir(); tmp != "" {
			allowedRoots = append(allowedRoots, tmp)
		}
	}

	worktreeBaseDir := strings.TrimSpace(os.Getenv("WORKTREE_BASE_DIR"))
	if worktreeBaseDir == "" {
		worktreeBaseDir = filepath.Join(os.TempDir(), "todoflow-worktrees")
	}

	var ghAppID int64
	if rawID := strings.TrimSpace(os.Getenv("GITHUB_APP_ID")); rawID != "" {
		parsedID, err := strconv.ParseInt(rawID, 10, 64)
		if err != nil {
			return Config{}, fmt.Errorf("invalid GITHUB_APP_ID: %w", err)
		}
		ghAppID = parsedID
	}

	var ghAppPEM string
	if rawKey := strings.TrimSpace(os.Getenv("GITHUB_APP_PRIVATE_KEY_BASE64")); rawKey != "" {
		decodedPEM, err := base64.StdEncoding.DecodeString(rawKey)
		if err != nil {
			return Config{}, fmt.Errorf("invalid GITHUB_APP_PRIVATE_KEY_BASE64: %w", err)
		}
		ghAppPEM = string(decodedPEM)
	}

	cpuCores := getEnvInt("SANDBOX_CPU_CORES", 2)
	memMB := getEnvInt("SANDBOX_MEMORY_MB", 2048)
	timeoutMins := getEnvInt("SANDBOX_TIMEOUT_MINUTES", 20)

	cfg := Config{
		AppEnv:      appEnv,
		APIPort:     getEnv("API_PORT", "8080"),
		DatabaseURL: os.Getenv("DATABASE_URL"),
		RedisURL:    getEnv("REDIS_URL", "redis://localhost:6379/0"),
		CORSAllowedOrigins: splitAndTrim(
			getEnv("CORS_ALLOWED_ORIGINS", "http://localhost:5173,http://localhost:3000"),
		),
		JWTSecret:             os.Getenv("JWT_SECRET"),
		JWTAccessTTL:          time.Duration(accessMins) * time.Minute,
		JWTRefreshTTL:         time.Duration(refreshHours) * time.Hour,
		EncryptionKey:         encKey,
		MCPPublicURL:          mcpPublicURL,
		MCPSandboxURL:         mcpSandboxURL,
		LocalRepoAllowedRoots: allowedRoots,
		WorktreeBaseDir:       worktreeBaseDir,
		SandboxDockerImage:    getEnv("SANDBOX_DOCKER_IMAGE", "todoflow-sandbox:latest"),
		SandboxTimeout:        time.Duration(timeoutMins) * time.Minute,
		SandboxCPULimitNano:   int64(cpuCores) * 1_000_000_000,
		SandboxMemoryBytes:    int64(memMB) * 1024 * 1024,
		GitHubAppID:           ghAppID,
		GitHubAppPrivateKey:   ghAppPEM,
	}

	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func deriveSandboxMCPURL(publicURL string) string {
	r := strings.NewReplacer(
		"://localhost", "://host.docker.internal",
		"://127.0.0.1", "://host.docker.internal",
	)
	return r.Replace(publicURL)
}

func (c Config) Validate() error {
	if c.DatabaseURL == "" {
		return errors.New("DATABASE_URL is required")
	}
	if len(c.JWTSecret) < 32 {
		return errors.New("JWT_SECRET must be at least 32 bytes long")
	}
	if len(c.EncryptionKey) != 32 {
		return errors.New("ENCRYPTION_KEY_BASE64 must decode to exactly 32 bytes for AES-256-GCM")
	}
	return nil
}

func splitAndTrim(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func getEnv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	val, err := strconv.Atoi(getEnv(key, ""))
	if err != nil || val <= 0 {
		return fallback
	}
	return val
}
