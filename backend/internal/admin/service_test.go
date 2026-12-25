package admin

import (
	"context"
	"errors"
	"net/http"
	"quacktrack/backend/internal/moderation"
	"quacktrack/backend/internal/testutil"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestReportGroupsComposeTargetAndEntries(t *testing.T) {
	store := NewMemoryStore()
	firstReported := time.Date(2026, 5, 1, 10, 0, 0, 0, time.UTC)
	latestReported := time.Date(2026, 5, 2, 10, 0, 0, 0, time.UTC)
	store.SaveReportGroup(ReportGroup{
		TargetType:       "post",
		TargetID:         "post-id",
		Status:           "open",
		ReportCount:      2,
		FirstReportedAt:  firstReported,
		LatestReportedAt: latestReported,
		TargetPreview:    new("Reported post body"),
	})
	store.SaveReportTarget(ReportTarget{
		TargetType: "post",
		TargetID:   "post-id",
		Title:      "Post about Northwind",
		Body:       new("Reported post body"),
		Status:     "active",
		URL:        new("/posts/post-id"),
		Author:     &ActorSummary{ID: "author-id", Username: "Duck Fan", Role: "user"},
		Media:      &MediaSummary{MediaType: "tv", TMDBID: 202, Title: "Northwind", PosterPath: new("/northwind.jpg"), MediaVariant: "main"},
		CreatedAt:  firstReported.Add(-time.Hour),
	})
	store.SaveReportEntry(ReportEntry{
		TargetType: "post",
		TargetID:   "post-id",
		ID:         "report-id",
		Reporter:   ActorSummary{ID: "reporter-id", Username: "Reporter", Role: "user"},
		Reason:     "Harassment",
		Status:     "open",
		CreatedAt:  latestReported,
	})
	service := NewService(store)

	page, err := service.ReportGroups(context.Background(), " OPEN ", " POST ", 0, 20)
	if err != nil {
		t.Fatalf("ReportGroups returned error: %v", err)
	}

	if page.TotalElements != 1 || len(page.Content) != 1 {
		t.Fatalf("page = %#v, want one group", page)
	}
	group := page.Content[0]
	if group.Target == nil || group.Target.Title != "Post about Northwind" || group.Target.Media == nil || group.Target.Media.Title != "Northwind" {
		t.Fatalf("target = %#v, want resolved media target", group.Target)
	}
	if group.Target.Author == nil || group.Target.Author.Username != "Duck Fan" {
		t.Fatalf("author = %#v, want the target's author", group.Target.Author)
	}
	if len(group.Reports) != 1 || group.Reports[0].Reporter.Username != "Reporter" || group.Reports[0].CreatedAt != "2026-05-02T10:00:00Z" {
		t.Fatalf("reports = %#v, want mapped report entry", group.Reports)
	}
}

func TestReportGroupsRejectUnsupportedFilters(t *testing.T) {
	service := NewService(NewMemoryStore())

	_, err := service.ReportGroups(context.Background(), "archived", "", 0, 20)
	testutil.AssertHTTPError(t, err, http.StatusBadRequest, "Unsupported report status")

	_, err = service.ReportGroups(context.Background(), "", "profile", 0, 20)
	testutil.AssertHTTPError(t, err, http.StatusBadRequest, "Unsupported report target")
}

func TestAuditLogMapsActorUsername(t *testing.T) {
	store := NewMemoryStore()
	store.SaveAuditLog(AuditLogEntry{
		ID:            "audit-id",
		ActorID:       new("admin-id"),
		ActorUsername: new("mohammad"),
		ActorRole:     "admin",
		ActionType:    "suspend_user",
		TargetType:    "user",
		TargetID:      new("target-id"),
		Reason:        new("spam"),
		CreatedAt:     time.Date(2026, 5, 7, 0, 29, 32, 0, time.UTC),
	})
	service := NewService(store)

	page, err := service.AuditLog(context.Background(), "", "", 0, 25)
	if err != nil {
		t.Fatalf("AuditLog returned error: %v", err)
	}
	if page.Content[0].ActorUsername == nil || *page.Content[0].ActorUsername != "mohammad" {
		t.Fatalf("actorUsername = %#v, want mohammad", page.Content[0].ActorUsername)
	}
}

func TestStatsNormalizesPeriodAndMapsDashboardData(t *testing.T) {
	store := NewMemoryStore()
	store.SaveStatsData(StatsWindow{Period: "30d", Interval: "30 days"}, StatsData{
		Counts: MetricCounts{
			Users:          11,
			ActiveUsers:    9,
			SuspendedUsers: 1,
			BannedUsers:    1,
			VerifiedUsers:  7,
			Posts:          22,
			Reviews:        13,
			Comments:       31,
			Reports:        3,
			LibraryEntries: 44,
			Favorites:      12,
			Collections:    5,
			ActiveSessions: 6,
			Announcements:  2,
		},
		MostReviewedShows: []TopMedia{{
			MediaType:  "tv",
			TMDBID:     202,
			Title:      "Northwind",
			PosterPath: new("/northwind.jpg"),
			Count:      8,
		}},
		MostActiveUsers: []TopUser{{
			ID:        "user-id",
			Username:  "mohammad",
			Role:      "admin",
			AvatarURL: new("/avatar.png"),
			Count:     17,
		}},
		HighestReportTargets: []TopReportTarget{{
			TargetType:  "post",
			TargetID:    "post-id",
			ReportCount: 3,
			Preview:     new("Reported post"),
		}},
		Moderation: ModerationSummary{
			OpenReports:              2,
			ActionedReports:          1,
			DismissedReports:         4,
			Warnings:                 5,
			Suspensions:              6,
			Bans:                     7,
			Unbans:                   8,
			BannedAccountsPastAppeal: 9,
		},
	})
	service := NewService(store)

	stats, err := service.Stats(context.Background(), " 30D ")
	if err != nil {
		t.Fatalf("Stats returned error: %v", err)
	}

	if stats.Period != "30d" || store.lastStatsWindow.Period != "30d" || store.lastStatsWindow.Interval != "30 days" {
		t.Fatalf("period=%q window=%#v, want normalized 30d window", stats.Period, store.lastStatsWindow)
	}
	if stats.Counts.Users != 11 || stats.Counts.ActiveSessions != 6 || stats.Counts.Announcements != 2 {
		t.Fatalf("counts = %#v, want mapped counts", stats.Counts)
	}
	if len(stats.MostReviewedShows) != 1 || stats.MostReviewedShows[0].Title != "Northwind" || stats.MostReviewedShows[0].Count != 8 {
		t.Fatalf("mostReviewedShows = %#v, want top show", stats.MostReviewedShows)
	}
	if len(stats.MostActiveUsers) != 1 || stats.MostActiveUsers[0].Username != "mohammad" || stats.MostActiveUsers[0].Role != "admin" {
		t.Fatalf("mostActiveUsers = %#v, want top user", stats.MostActiveUsers)
	}
	if len(stats.HighestReportTargets) != 1 || stats.HighestReportTargets[0].TargetType != "post" || stats.HighestReportTargets[0].ReportCount != 3 {
		t.Fatalf("highestReportTargets = %#v, want report target", stats.HighestReportTargets)
	}
	if stats.Moderation.BannedAccountsPastAppeal != 9 {
		t.Fatalf("moderation = %#v, want moderation summary", stats.Moderation)
	}
}

func TestStatsDefaultsToLifetimeAndRejectsUnsupportedPeriod(t *testing.T) {
	store := NewMemoryStore()
	store.SaveStatsData(StatsWindow{Period: "lifetime"}, StatsData{})
	service := NewService(store)

	stats, err := service.Stats(context.Background(), "")
	if err != nil {
		t.Fatalf("Stats lifetime returned error: %v", err)
	}
	if stats.Period != "lifetime" || store.lastStatsWindow.Period != "lifetime" || store.lastStatsWindow.Interval != "" {
		t.Fatalf("period=%q window=%#v, want lifetime", stats.Period, store.lastStatsWindow)
	}

	_, err = service.Stats(context.Background(), "90d")
	testutil.AssertHTTPError(t, err, http.StatusBadRequest, "Unsupported stats period")
}

func TestLookupUserNormalizesIdentifierAndMapsDetail(t *testing.T) {
	store := NewMemoryStore()
	createdAt := time.Date(2026, 5, 10, 8, 0, 0, 0, time.UTC)
	store.SaveUserDetail("mohammad@example.com", UserDetail{
		ID:                 "user-id",
		Username:           "mohammad",
		Email:              "mohammad@example.com",
		Role:               "admin",
		AccountStatus:      "active",
		EmailVerified:      true,
		CreatedAt:          createdAt,
		WarningCount:       2,
		ActiveSessionCount: 3,
	})
	service := NewService(store)

	user, err := service.LookupUser(context.Background(), "  MOHAMMAD@example.com ", "admin")
	if err != nil {
		t.Fatalf("LookupUser returned error: %v", err)
	}

	if store.lastLookupIdentifier != "MOHAMMAD@example.com" {
		t.Fatalf("identifier = %q, want trimmed identifier", store.lastLookupIdentifier)
	}
	if user.Username != "mohammad" || user.Email != "mohammad@example.com" || user.CreatedAt != "2026-05-10T08:00:00Z" || user.WarningCount != 2 || user.ActiveSessionCount != 3 {
		t.Fatalf("user = %#v, want mapped detail", user)
	}

	_, err = service.LookupUser(context.Background(), "", "admin")
	testutil.AssertHTTPError(t, err, http.StatusBadRequest, "identifier is required")
}

func TestRefreshRecommendationNeighborsRefreshesAndAudits(t *testing.T) {
	store := NewMemoryStore()
	store.SaveNeighborRefreshResult(37)
	service := NewService(store)

	response, err := service.RefreshRecommendationNeighbors(context.Background(), "admin-id", "admin")
	if err != nil {
		t.Fatalf("RefreshRecommendationNeighbors returned error: %v", err)
	}

	if store.NeighborRefreshCount() != 1 {
		t.Fatalf("refresh count = %d, want 1", store.NeighborRefreshCount())
	}
	if response.NeighborCount != 37 || response.RefreshedAt == "" {
		t.Fatalf("response = %#v, want 37 neighbors with timestamp", response)
	}
	if len(store.auditEvents) != 1 || store.auditEvents[0].ActionType != "refresh_recommendation_neighbors" || store.auditEvents[0].Metadata["neighborCount"] != "37" || store.auditEvents[0].TargetID != "" {
		t.Fatalf("auditEvents = %#v, want refresh audit with count", store.auditEvents)
	}
}

func TestRefreshRecommendationNeighborsRequiresAdminRole(t *testing.T) {
	store := NewMemoryStore()
	service := NewService(store)

	_, err := service.RefreshRecommendationNeighbors(context.Background(), "mod-id", "moderator")
	testutil.AssertHTTPError(t, err, http.StatusForbidden, "Admin role is required")
	if store.NeighborRefreshCount() != 0 {
		t.Fatalf("refresh count = %d, want 0", store.NeighborRefreshCount())
	}
}

func TestWarnUserCreatesWarningNotificationAndAudit(t *testing.T) {
	store := NewMemoryStore()
	store.SaveTargetUser(TargetUser{ID: "target-id", Email: "user@example.com", Username: "target", Role: "user", AccountStatus: "active"})
	service := NewService(store)

	testutil.AssertHTTPError(t, service.WarnUser(context.Background(), "admin-id", "admin", "target-id", strings.Repeat("ب", 1001)), http.StatusBadRequest, "Reason must be 1000 characters or fewer")
	if err := service.WarnUser(context.Background(), "admin-id", "admin", "target-id", strings.Repeat("ب", 1000)); err != nil {
		t.Fatalf("WarnUser() with 1000 characters error = %v", err)
	}
	store.warnings, store.notifications, store.auditEvents = nil, nil, nil

	err := service.WarnUser(context.Background(), "admin-id", "admin", "target-id", "  Repeated abuse  ")
	if err != nil {
		t.Fatalf("WarnUser returned error: %v", err)
	}

	if len(store.warnings) != 1 || store.warnings[0].UserID != "target-id" || store.warnings[0].SourceType != "user" || store.warnings[0].Reason != "Repeated abuse" {
		t.Fatalf("warnings = %#v, want warning for target", store.warnings)
	}
	if len(store.notifications) != 1 || store.notifications[0].notificationType != "account_warning" || store.notifications[0].preview != "Repeated abuse" {
		t.Fatalf("notifications = %#v, want account warning", store.notifications)
	}
	if len(store.auditEvents) != 1 || store.auditEvents[0].ActionType != "warn_user" || store.auditEvents[0].TargetType != "user" {
		t.Fatalf("auditEvents = %#v, want warn audit", store.auditEvents)
	}

	store.SaveTargetUser(TargetUser{ID: "admin-target", Email: "admin@example.com", Username: "admin-target", Role: "admin", AccountStatus: "active"})
	err = service.WarnUser(context.Background(), "admin-id", "admin", "admin-target", "Reason")
	testutil.AssertHTTPError(t, err, http.StatusForbidden, "You cannot act on this user")
}

func TestWarnUserSendsWarningEmail(t *testing.T) {
	store := NewMemoryStore()
	store.SaveTargetUser(TargetUser{ID: "target-id", Email: "user@example.com", Username: "target", Role: "user", AccountStatus: "active"})
	emailSender := &fakeAdminEmailSender{}
	service := NewService(store, Config{EmailSender: emailSender})
	store.warnings = []moderation.Warning{{UserID: "target-id"}, {UserID: "someone-else"}, {UserID: "target-id"}}

	err := service.WarnUser(context.Background(), "admin-id", "admin", "target-id", "Repeated abuse")
	if err != nil {
		t.Fatalf("WarnUser returned error: %v", err)
	}

	if len(emailSender.warningEmails) != 1 {
		t.Fatalf("warningEmails = %#v, want one warning email", emailSender.warningEmails)
	}
	email := emailSender.warningEmails[0]
	if email.to != "user@example.com" || email.username != "target" || email.reason != "Repeated abuse" || email.warningCount != 3 {
		t.Fatalf("email = %#v, want target warning email", email)
	}
}

func TestSuspendUserSendsSuspensionEmail(t *testing.T) {
	now := time.Date(2026, 5, 16, 12, 0, 0, 0, time.UTC)
	store := NewMemoryStore()
	store.SaveTargetUser(TargetUser{ID: "target-id", Email: "user@example.com", Username: "target", Role: "user", AccountStatus: "active"})
	emailSender := &fakeAdminEmailSender{}
	service := NewService(store, Config{EmailSender: emailSender, SupportEmail: "appeals@example.com"})
	service.now = func() time.Time { return now }

	err := service.SuspendUser(context.Background(), "admin-id", "admin", "target-id", "spam", nil)
	if err != nil {
		t.Fatalf("SuspendUser returned error: %v", err)
	}

	if len(emailSender.suspensionEmails) != 1 {
		t.Fatalf("suspensionEmails = %#v, want one suspension email", emailSender.suspensionEmails)
	}
	email := emailSender.suspensionEmails[0]
	if email.to != "user@example.com" || email.username != "target" || email.reason != "spam" || !email.until.Equal(now.Add(7*24*time.Hour)) || email.supportEmail != "appeals@example.com" {
		t.Fatalf("email = %#v, want target suspension email", email)
	}
}

func TestBanUserSendsBanEmail(t *testing.T) {
	now := time.Date(2026, 5, 16, 12, 0, 0, 0, time.UTC)
	store := NewMemoryStore()
	store.SaveTargetUser(TargetUser{ID: "target-id", Email: "user@example.com", Username: "target", Role: "user", AccountStatus: "active"})
	emailSender := &fakeAdminEmailSender{}
	service := NewService(store, Config{EmailSender: emailSender, SupportEmail: "appeals@example.com"})
	service.now = func() time.Time { return now }

	err := service.BanUser(context.Background(), "admin-id", "admin", "target-id", "severe abuse")
	if err != nil {
		t.Fatalf("BanUser returned error: %v", err)
	}

	if len(emailSender.banEmails) != 1 {
		t.Fatalf("banEmails = %#v, want one ban email", emailSender.banEmails)
	}
	email := emailSender.banEmails[0]
	if email.to != "user@example.com" || email.username != "target" || email.reason != "severe abuse" || !email.deleteAfter.Equal(now.Add(30*24*time.Hour)) || email.supportEmail != "appeals@example.com" {
		t.Fatalf("email = %#v, want target ban email", email)
	}
}

func TestSuspendBanClearAnonymizeAndRoleActions(t *testing.T) {
	now := time.Date(2026, 5, 16, 12, 0, 0, 0, time.UTC)
	store := NewMemoryStore()
	store.SaveTargetUser(TargetUser{ID: "target-id", Email: "user@example.com", Username: "target", Role: "user", AccountStatus: "active"})
	service := NewService(store)
	service.now = func() time.Time { return now }

	if err := service.SuspendUser(context.Background(), "admin-id", "admin", "target-id", "spam", nil); err != nil {
		t.Fatalf("SuspendUser returned error: %v", err)
	}
	if len(store.suspensions) != 1 || !store.suspensions[0].Until.Equal(now.Add(7*24*time.Hour)) || store.revokedSessions[0] != "target-id" {
		t.Fatalf("suspensions=%#v revoked=%#v, want default suspension and session revoke", store.suspensions, store.revokedSessions)
	}

	if err := service.BanUser(context.Background(), "admin-id", "admin", "target-id", "severe abuse"); err != nil {
		t.Fatalf("BanUser returned error: %v", err)
	}
	if len(store.bans) != 1 || !store.bans[0].Until.Equal(now.Add(30*24*time.Hour)) {
		t.Fatalf("bans=%#v, want 30 day delete window", store.bans)
	}

	if err := service.ClearRestriction(context.Background(), "admin-id", "admin", "target-id", "appeal accepted"); err != nil {
		t.Fatalf("ClearRestriction returned error: %v", err)
	}
	if len(store.clearedRestrictions) != 1 || store.clearedRestrictions[0] != "target-id" {
		t.Fatalf("clearedRestrictions=%#v, want target cleared", store.clearedRestrictions)
	}

	store.SaveTargetUser(TargetUser{ID: "banned-id", Email: "ban@example.com", Username: "banned", Role: "user", AccountStatus: "banned"})
	if err := service.AnonymizeAfterBan(context.Background(), "admin-id", "admin", "banned-id", "expired appeal"); err != nil {
		t.Fatalf("AnonymizeAfterBan returned error: %v", err)
	}
	if len(store.anonymizedUsers) != 1 || store.anonymizedUsers[0] != "banned-id" {
		t.Fatalf("anonymizedUsers=%#v, want banned user anonymized", store.anonymizedUsers)
	}

	if err := service.ChangeRole(context.Background(), "owner-id", "owner", "target-id", "moderator", "promotion"); err != nil {
		t.Fatalf("ChangeRole returned error: %v", err)
	}
	testutil.AssertHTTPError(t, service.ChangeRole(context.Background(), "owner-id", "owner", "target-id", " ", "promotion"), http.StatusBadRequest, "Role is required")
	if store.roleChanges["target-id"] != "moderator" {
		t.Fatalf("roleChanges=%#v, want target moderator", store.roleChanges)
	}
}

type fakeProfileMedia struct {
	deleted []*string
	err     error
}

func (f *fakeProfileMedia) DeleteUserMedia(_ context.Context, avatarURL *string, bannerURL *string) error {
	f.deleted = append(f.deleted, avatarURL, bannerURL)
	return f.err
}

func TestAnonymizeAfterBanDeletesProfileMediaFirst(t *testing.T) {
	avatar, banner := new("https://cdn.example.com/avatar.png"), new("https://cdn.example.com/banner.png")
	store := NewMemoryStore()
	store.SaveTargetUser(TargetUser{ID: "banned-id", Role: "user", AccountStatus: "banned", AvatarURL: avatar, BannerURL: banner})
	media := &fakeProfileMedia{err: errors.New("r2 unavailable")}
	service := NewService(store, Config{ProfileMedia: media})

	if err := service.AnonymizeAfterBan(context.Background(), "admin-id", "admin", "banned-id", "cleanup"); !errors.Is(err, media.err) {
		t.Fatalf("AnonymizeAfterBan() error = %v, want the media failure", err)
	}
	if len(store.anonymizedUsers) != 0 || !slices.Equal(media.deleted, []*string{avatar, banner}) {
		t.Fatalf("anonymized=%v deleted=%v, want the account kept until its media is gone", store.anonymizedUsers, media.deleted)
	}
}

func TestActionReportGroupDeletesContentAndUpdatesReports(t *testing.T) {
	store := NewMemoryStore()
	store.SaveDeletableTarget("post", "post-id")
	service := NewService(store)

	err := service.ActionReportGroup(context.Background(), "admin-id", "admin", ReportGroupActionRequest{
		TargetType: " POST ",
		TargetID:   "post-id",
		Action:     " delete_content ",
		Reason:     "Policy violation",
	})
	if err != nil {
		t.Fatalf("ActionReportGroup returned error: %v", err)
	}

	if len(store.deletedTargets) != 1 || store.deletedTargets[0].targetType != "post" || store.deletedTargets[0].reason != "Policy violation" {
		t.Fatalf("deletedTargets=%#v, want deleted post", store.deletedTargets)
	}
	if len(store.reportStatusUpdates) != 1 || store.reportStatusUpdates[0].status != "actioned" {
		t.Fatalf("reportStatusUpdates=%#v, want actioned status", store.reportStatusUpdates)
	}
	if len(store.auditEvents) != 1 || store.auditEvents[0].ActionType != "report_group_delete_content" {
		t.Fatalf("auditEvents=%#v, want report group audit", store.auditEvents)
	}
}

type fakeAdminEmailSender struct {
	warningEmails    []adminWarningEmail
	suspensionEmails []adminSuspensionEmail
	banEmails        []adminBanEmail
}

type adminWarningEmail struct {
	to           string
	username     string
	reason       string
	warningCount int
}

type adminSuspensionEmail struct {
	to           string
	username     string
	reason       string
	until        time.Time
	supportEmail string
}

type adminBanEmail struct {
	to           string
	username     string
	reason       string
	deleteAfter  time.Time
	supportEmail string
}

func (f *fakeAdminEmailSender) SendWarningEmail(_ context.Context, to string, username string, reason string, warningCount int) error {
	f.warningEmails = append(f.warningEmails, adminWarningEmail{to: to, username: username, reason: reason, warningCount: warningCount})
	return nil
}

func (f *fakeAdminEmailSender) SendSuspensionEmail(_ context.Context, to string, username string, reason string, until time.Time, supportEmail string) error {
	f.suspensionEmails = append(f.suspensionEmails, adminSuspensionEmail{to: to, username: username, reason: reason, until: until, supportEmail: supportEmail})
	return nil
}

func (f *fakeAdminEmailSender) SendBanEmail(_ context.Context, to string, username string, reason string, deleteAfter time.Time, supportEmail string) error {
	f.banEmails = append(f.banEmails, adminBanEmail{to: to, username: username, reason: reason, deleteAfter: deleteAfter, supportEmail: supportEmail})
	return nil
}
