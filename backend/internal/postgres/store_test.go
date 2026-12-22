package postgres

import (
	"testing"

	"quacktrack/backend/internal/admin"
	"quacktrack/backend/internal/announcements"
	"quacktrack/backend/internal/catalog"
	"quacktrack/backend/internal/library"
	"quacktrack/backend/internal/moderation"
	"quacktrack/backend/internal/recommendations"
)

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

func TestStoreImplementsAnnouncementStore(t *testing.T) {
	var _ announcements.Store = (*Store)(nil)
}

func TestStoreImplementsModerationStore(t *testing.T) {
	var _ moderation.Store = (*Store)(nil)
}

func TestStoreImplementsAdminStore(t *testing.T) {
	var _ admin.Store = (*Store)(nil)
}

func TestStoreImplementsLibraryStore(t *testing.T) {
	var _ library.Store = (*Store)(nil)
}

func TestStoreImplementsRecommendationStore(t *testing.T) {
	var _ recommendations.Store = (*Store)(nil)
}

func TestStoreImplementsCatalogCommunityStatsProvider(t *testing.T) {
	var _ catalog.CommunityStatsProvider = (*Store)(nil)
	var _ catalog.MediaCacheRefresher = (*Store)(nil)
	var _ catalog.StaleMediaStore = (*Store)(nil)
}

func TestRecommendationSeedValueExpressionCastsTMDBIDToBigint(t *testing.T) {
	got := recommendationSeedValueExpression(0)
	want := "($1::public.media_type, $2::bigint)"
	if got != want {
		t.Fatalf("seed value expression = %q, want %q", got, want)
	}
}
