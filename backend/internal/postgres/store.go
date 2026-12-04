package postgres

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct {
	pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

func Connect(ctx context.Context, databaseURL string, maxConns int) (*pgxpool.Pool, error) {
	config, err := poolConfig(databaseURL, maxConns)
	if err != nil {
		return nil, err
	}
	return pgxpool.NewWithConfig(ctx, config)
}

// poolConfig applies maxConns and Cloud Run-safe idle/timeout defaults unless
// the URL already specifies explicit overrides.
func poolConfig(databaseURL string, maxConns int) (*pgxpool.Config, error) {
	config, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, err
	}
	if maxConns > 0 && !strings.Contains(databaseURL, "pool_max_conns") {
		config.MaxConns = int32(maxConns)
	}
	if !strings.Contains(databaseURL, "pool_max_conn_idle_time") {
		config.MaxConnIdleTime = 5 * time.Minute
	}
	if !strings.Contains(databaseURL, "pool_max_conn_lifetime") {
		config.MaxConnLifetime = 30 * time.Minute
	}
	if !strings.Contains(databaseURL, "pool_max_conn_lifetime_jitter") {
		config.MaxConnLifetimeJitter = 2 * time.Minute
	}
	if !strings.Contains(databaseURL, "pool_health_check_period") {
		config.HealthCheckPeriod = 30 * time.Second
	}
	if !strings.Contains(databaseURL, "connect_timeout") {
		config.ConnConfig.ConnectTimeout = 5 * time.Second
	}
	if config.ConnConfig.RuntimeParams == nil {
		config.ConnConfig.RuntimeParams = map[string]string{}
	}
	if _, ok := config.ConnConfig.RuntimeParams["statement_timeout"]; !ok && !strings.Contains(databaseURL, "statement_timeout") {
		config.ConnConfig.RuntimeParams["statement_timeout"] = "15000"
	}
	if _, ok := config.ConnConfig.RuntimeParams["idle_in_transaction_session_timeout"]; !ok && !strings.Contains(databaseURL, "idle_in_transaction_session_timeout") {
		config.ConnConfig.RuntimeParams["idle_in_transaction_session_timeout"] = "30000"
	}
	return config, nil
}
