package postgres

import "testing"

func TestPoolConfigSetsMaxConns(t *testing.T) {
	config, err := poolConfig("postgres://user:pass@localhost:5432/db", 10)
	if err != nil {
		t.Fatalf("poolConfig() error = %v", err)
	}
	if config.MaxConns != 10 {
		t.Fatalf("MaxConns = %d, want 10", config.MaxConns)
	}
}

func TestPoolConfigKeepsMaxConnsFromURL(t *testing.T) {
	config, err := poolConfig("postgres://user:pass@localhost:5432/db?pool_max_conns=7", 10)
	if err != nil {
		t.Fatalf("poolConfig() error = %v", err)
	}
	if config.MaxConns != 7 {
		t.Fatalf("MaxConns = %d, want 7", config.MaxConns)
	}
}
