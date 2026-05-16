package postgres

import (
	"testing"

	"quacktrack/backend-go/internal/admin"
	"quacktrack/backend-go/internal/announcements"
	"quacktrack/backend-go/internal/moderation"
	"quacktrack/backend-go/internal/recommendations"
)

func TestStoreImplementsAnnouncementStore(t *testing.T) {
	var _ announcements.Store = (*Store)(nil)
}

func TestStoreImplementsModerationStore(t *testing.T) {
	var _ moderation.Store = (*Store)(nil)
}

func TestStoreImplementsAdminStore(t *testing.T) {
	var _ admin.Store = (*Store)(nil)
}

func TestStoreImplementsRecommendationStore(t *testing.T) {
	var _ recommendations.Store = (*Store)(nil)
}

func TestRecommendationSeedValueExpressionCastsTMDBIDToBigint(t *testing.T) {
	got := recommendationSeedValueExpression(0)
	want := "($1::public.media_type, $2::bigint)"
	if got != want {
		t.Fatalf("seed value expression = %q, want %q", got, want)
	}
}
