// Package config provides functionality for config.
package config

import (
	"fmt"
	"os"
	"strings"

	"github.com/joho/godotenv"
)

type Config struct {
	Port             string
	JWTPublicKeyPath string
	Routes           []RouteConfig
}

func Load() (*Config, error) {
	_ = godotenv.Load("../../.env")
	return LoadFromEnv()
}

func LoadFromEnv() (*Config, error) {
	cfg := &Config{
		Port:             getEnv("PORT", ":8080"),
		JWTPublicKeyPath: os.Getenv("JWT_PUBLIC_KEY_PATH"),
	}

	if !strings.HasPrefix(cfg.Port, ":") {
		cfg.Port = ":" + cfg.Port
	}
	if cfg.JWTPublicKeyPath == "" {
		return nil, fmt.Errorf("JWT_PUBLIC_KEY_PATH is required")
	}
	routesFile := getEnv("ROUTES_CONFIG_PATH", "config/routes.yaml")
	routesConfig, err := LoadRoutes(routesFile)
	if err != nil {
		return nil, fmt.Errorf("loading routes config: %w", err)
	}
	cfg.Routes = routesConfig.Routes
	return cfg, nil
}

func getEnv(key, fallback string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return fallback
}
