package config

import (
	"encoding/base64"
	"fmt"
	"log"
	"os"

	"github.com/joho/godotenv"
)

type Config struct {
	DatabaseURL          string
	Addr                 string
	BaseURL              string
	SessionSecret        string
	EncryptionKey        []byte
	DefaultClaudeModel   string
	DefaultOpenAIModel   string
	CallbackSharedSecret string // if set, the upstream messaging service must send X-Callback-Secret with this value
}

func Load() (*Config, error) {
	_ = godotenv.Load()

	cfg := &Config{
		DatabaseURL:          os.Getenv("DATABASE_URL"),
		Addr:                 getOr("APP_ADDR", ":8080"),
		BaseURL:              getOr("APP_BASE_URL", "http://localhost:8080"),
		SessionSecret:        os.Getenv("SESSION_SECRET"),
		DefaultClaudeModel:   getOr("DEFAULT_CLAUDE_MODEL", "claude-sonnet-4-6"),
		DefaultOpenAIModel:   getOr("DEFAULT_OPENAI_MODEL", "gpt-4o-mini"),
		CallbackSharedSecret: os.Getenv("CALLBACK_SHARED_SECRET"),
	}

	if cfg.DatabaseURL == "" {
		return nil, fmt.Errorf("DATABASE_URL is required")
	}
	if len(cfg.SessionSecret) < 32 {
		return nil, fmt.Errorf("SESSION_SECRET must be at least 32 chars")
	}

	rawKey := os.Getenv("APP_ENCRYPTION_KEY")
	if rawKey == "" {
		return nil, fmt.Errorf("APP_ENCRYPTION_KEY is required (base64-encoded 32 bytes)")
	}
	keyBytes, err := base64.StdEncoding.DecodeString(rawKey)
	if err != nil {
		return nil, fmt.Errorf("APP_ENCRYPTION_KEY is not valid base64: %w", err)
	}
	if len(keyBytes) != 32 {
		return nil, fmt.Errorf("APP_ENCRYPTION_KEY must decode to exactly 32 bytes, got %d", len(keyBytes))
	}
	cfg.EncryptionKey = keyBytes

	log.Printf("config loaded: addr=%s baseURL=%s", cfg.Addr, cfg.BaseURL)
	return cfg, nil
}

func getOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
