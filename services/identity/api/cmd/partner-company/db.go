package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"
	platformconfig "github.com/transcandence/campusplusplus/platform/go/config"
)

func openDatabase(ctx context.Context) (*pgxpool.Pool, error) {
	if err := platformconfig.LoadDotenv(); err != nil {
		return nil, fmt.Errorf("loading .env: %w", err)
	}
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		return nil, errors.New("DATABASE_URL is required (set it in the environment or identity API .env)")
	}
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, fmt.Errorf("connecting to database: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("pinging database: %w", err)
	}
	return pool, nil
}
