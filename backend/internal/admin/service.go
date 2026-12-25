package admin

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"quacktrack/backend/internal/moderation"
	"quacktrack/backend/internal/paging"
	"quacktrack/backend/internal/timefmt"
)

type Store interface {
	AdminStats(context.Context, StatsWindow) (StatsData, error)
	LookupAdminUser(context.Context, string) (*UserDetail, error)
	FindAdminTargetUser(context.Context, string) (TargetUser, bool, error)
	CreateModerationWarning(context.Context, moderation.Warning) (int, error)
	CreateAdminAccountNotification(context.Context, string, string, string) error
	SuspendAdminUser(context.Context, UserRestriction) (bool, error)
	BanAdminUser(context.Context, UserRestriction) (bool, error)
	ClearAdminUserRestriction(context.Context, string) (bool, error)
	AnonymizeAdminUser(context.Context, string) (bool, error)
	ChangeAdminUserRole(context.Context, string, string) (bool, error)
	RevokeUserSessions(context.Context, string) error
	ResolveReportedUser(context.Context, string, string) (string, bool, error)
	DeleteAdminTargetContent(context.Context, string, string, string, string) (bool, error)
	UpdateReportGroupStatus(context.Context, string, string, string) error
	RecordAdminAudit(context.Context, AuditEvent) error
	ListReportGroupsWithCount(context.Context, *string, *string, int, int) ([]ReportGroup, int64, error)
	ResolveReportTarget(context.Context, string, string) (*ReportTarget, error)
	BatchListReportEntries(context.Context, []ReportGroup) ([][]ReportEntry, error)
	CountAuditLog(context.Context, *string, *string) (int64, error)
	ListAuditLog(context.Context, *string, *string, int, int) ([]AuditLogEntry, error)
	RefreshRecommendationItemNeighbors(context.Context) (int, error)
}

// ProfileMediaDeleter removes a user's stored avatar and banner objects.
type ProfileMediaDeleter interface {
	DeleteUserMedia(ctx context.Context, avatarURL *string, bannerURL *string) error
}

type noProfileMedia struct{}

func (noProfileMedia) DeleteUserMedia(context.Context, *string, *string) error {
	return nil
}

type Config struct {
	EmailSender  moderation.EmailSender
	SupportEmail string
	ProfileMedia ProfileMediaDeleter
}

type Service struct {
	store        Store
	now          func() time.Time
	emailSender  moderation.EmailSender
	supportEmail string
	profileMedia ProfileMediaDeleter
}

func NewService(store Store, configs ...Config) *Service {
	config := Config{}
	if len(configs) > 0 {
		config = configs[0]
	}
	if config.EmailSender == nil {
		config.EmailSender = moderation.NoopEmailSender{}
	}
	if strings.TrimSpace(config.SupportEmail) == "" {
		config.SupportEmail = "support@quacktrack.tv"
	}
	if config.ProfileMedia == nil {
		config.ProfileMedia = noProfileMedia{}
	}
	return &Service{
		store:        store,
		now:          time.Now,
		emailSender:  config.EmailSender,
		supportEmail: config.SupportEmail,
		profileMedia: config.ProfileMedia,
	}
}

func (s *Service) Stats(ctx context.Context, rawPeriod string) (StatsResponse, error) {
	window, err := normalizeStatsPeriod(rawPeriod)
	if err != nil {
		return StatsResponse{}, err
	}
	data, err := s.store.AdminStats(ctx, window)
	if err != nil {
		return StatsResponse{}, err
	}
	return StatsResponse{Period: window.Period, StatsData: data}, nil
}

func (s *Service) LookupUser(ctx context.Context, rawIdentifier string, actorRole string) (UserDetailResponse, error) {
	if err := requireAdminRole(actorRole); err != nil {
		return UserDetailResponse{}, err
	}
	identifier, err := normalizeIdentifier(rawIdentifier)
	if err != nil {
		return UserDetailResponse{}, err
	}
	user, err := s.store.LookupAdminUser(ctx, identifier)
	if err != nil {
		return UserDetailResponse{}, err
	}
	if user == nil {
		return UserDetailResponse{}, NewHTTPError(http.StatusNotFound, "User not found")
	}
	return mapUserDetail(*user), nil
}

func (s *Service) ActionReportGroup(ctx context.Context, actorID string, actorRole string, request ReportGroupActionRequest) error {
	targetType, err := normalizeRequiredTargetType(request.TargetType)
	if err != nil {
		return err
	}
	action, err := normalizeReportAction(request.Action)
	if err != nil {
		return err
	}
	reason, err := normalizeReason(request.Reason)
	if err != nil {
		return err
	}
	targetID := strings.TrimSpace(request.TargetID)
	if targetID == "" {
		return NewHTTPError(http.StatusBadRequest, "targetId is required")
	}

	switch action {
	case "delete_content":
		deleted, err := s.store.DeleteAdminTargetContent(ctx, actorID, targetType, targetID, reason)
		if err != nil {
			return err
		}
		if !deleted {
			return NewHTTPError(http.StatusNotFound, "Target not found")
		}
	case "warn_user", "suspend_user", "ban_user":
		userID, found, err := s.store.ResolveReportedUser(ctx, targetType, targetID)
		if err != nil {
			return err
		}
		if !found {
			return NewHTTPError(http.StatusNotFound, "Target not found")
		}
		if action == "warn_user" {
			if err := s.WarnUser(ctx, actorID, actorRole, userID, reason); err != nil {
				return err
			}
		} else if action == "suspend_user" {
			if err := s.SuspendUser(ctx, actorID, actorRole, userID, reason, request.SuspendedUntil); err != nil {
				return err
			}
		} else if err := s.BanUser(ctx, actorID, actorRole, userID, reason); err != nil {
			return err
		}
	}

	status := "actioned"
	if action == "dismiss" {
		status = "dismissed"
	} else if action == "mark_reviewed" {
		status = "reviewed"
	}
	if err := s.store.UpdateReportGroupStatus(ctx, targetType, targetID, status); err != nil {
		return err
	}
	return s.recordAudit(ctx, actorID, actorRole, "report_group_"+action, targetType, targetID, reason, map[string]string{})
}

func (s *Service) WarnUser(ctx context.Context, actorID string, actorRole string, targetID string, rawReason string) error {
	target, reason, err := s.prepareAction(ctx, actorRole, targetID, rawReason)
	if err != nil {
		return err
	}
	warningCount, err := s.store.CreateModerationWarning(ctx, moderation.Warning{
		UserID:     target.ID,
		IssuedBy:   actorID,
		SourceType: "user",
		Reason:     reason,
	})
	if err != nil {
		return err
	}
	if err := s.store.CreateAdminAccountNotification(ctx, target.ID, "account_warning", moderation.Preview(reason)); err != nil {
		return err
	}
	moderation.LogEmailError("warning", target.ID, s.emailSender.SendWarningEmail(ctx, target.Email, target.Username, reason, warningCount))
	return s.recordAudit(ctx, actorID, actorRole, "warn_user", "user", target.ID, reason, map[string]string{})
}

func (s *Service) SuspendUser(ctx context.Context, actorID string, actorRole string, targetID string, rawReason string, suspendedUntil *time.Time) error {
	target, reason, err := s.prepareAction(ctx, actorRole, targetID, rawReason)
	if err != nil {
		return err
	}
	until := s.now().UTC().Add(7 * 24 * time.Hour)
	if suspendedUntil != nil {
		until = suspendedUntil.UTC()
	}
	if !until.After(s.now().UTC()) {
		return NewHTTPError(http.StatusBadRequest, "Suspension must end in the future")
	}
	updated, err := s.store.SuspendAdminUser(ctx, UserRestriction{UserID: target.ID, ActorID: actorID, Reason: reason, Until: until})
	if err != nil {
		return err
	}
	if !updated {
		return NewHTTPError(http.StatusNotFound, "User not found")
	}
	if err := s.store.RevokeUserSessions(ctx, target.ID); err != nil {
		return err
	}
	if err := s.store.CreateAdminAccountNotification(ctx, target.ID, "account_suspended", moderation.Preview(reason)); err != nil {
		return err
	}
	moderation.LogEmailError("suspension", target.ID, s.emailSender.SendSuspensionEmail(ctx, target.Email, target.Username, reason, until, s.supportEmail))
	return s.recordAudit(ctx, actorID, actorRole, "suspend_user", "user", target.ID, reason, map[string]string{"suspendedUntil": until.Format(time.RFC3339)})
}

func (s *Service) BanUser(ctx context.Context, actorID string, actorRole string, targetID string, rawReason string) error {
	target, reason, err := s.prepareAction(ctx, actorRole, targetID, rawReason)
	if err != nil {
		return err
	}
	deleteAfter := s.now().UTC().Add(30 * 24 * time.Hour)
	updated, err := s.store.BanAdminUser(ctx, UserRestriction{UserID: target.ID, ActorID: actorID, Reason: reason, Until: deleteAfter})
	if err != nil {
		return err
	}
	if !updated {
		return NewHTTPError(http.StatusNotFound, "User not found")
	}
	if err := s.store.RevokeUserSessions(ctx, target.ID); err != nil {
		return err
	}
	if err := s.store.CreateAdminAccountNotification(ctx, target.ID, "account_banned", moderation.Preview(reason)); err != nil {
		return err
	}
	moderation.LogEmailError("ban", target.ID, s.emailSender.SendBanEmail(ctx, target.Email, target.Username, reason, deleteAfter, s.supportEmail))
	return s.recordAudit(ctx, actorID, actorRole, "ban_user", "user", target.ID, reason, map[string]string{"banDeleteAfter": deleteAfter.Format(time.RFC3339)})
}

func (s *Service) ClearRestriction(ctx context.Context, actorID string, actorRole string, targetID string, rawReason string) error {
	target, reason, err := s.prepareAction(ctx, actorRole, targetID, rawReason)
	if err != nil {
		return err
	}
	updated, err := s.store.ClearAdminUserRestriction(ctx, target.ID)
	if err != nil {
		return err
	}
	if !updated {
		return NewHTTPError(http.StatusNotFound, "User not found")
	}
	if err := s.store.CreateAdminAccountNotification(ctx, target.ID, "account_reinstated", moderation.Preview(reason)); err != nil {
		return err
	}
	return s.recordAudit(ctx, actorID, actorRole, "clear_restriction", "user", target.ID, reason, map[string]string{})
}

func (s *Service) AnonymizeAfterBan(ctx context.Context, actorID string, actorRole string, targetID string, rawReason string) error {
	target, reason, err := s.prepareAction(ctx, actorRole, targetID, rawReason)
	if err != nil {
		return err
	}
	if target.AccountStatus != "banned" {
		return NewHTTPError(http.StatusBadRequest, "Only banned users can be anonymized")
	}
	// Media goes first: anonymizing clears the only record of the object keys.
	if err := s.profileMedia.DeleteUserMedia(ctx, target.AvatarURL, target.BannerURL); err != nil {
		return fmt.Errorf("delete profile media: %w", err)
	}
	updated, err := s.store.AnonymizeAdminUser(ctx, target.ID)
	if err != nil {
		return err
	}
	if !updated {
		return NewHTTPError(http.StatusNotFound, "User not found")
	}
	if err := s.store.RevokeUserSessions(ctx, target.ID); err != nil {
		return err
	}
	return s.recordAudit(ctx, actorID, actorRole, "anonymize_after_ban", "user", target.ID, reason, map[string]string{})
}

func (s *Service) ChangeRole(ctx context.Context, actorID string, actorRole string, targetID string, rawRole string, rawReason string) error {
	if normalizeRole(actorRole) != "owner" {
		return NewHTTPError(http.StatusForbidden, "Owner role is required")
	}
	newRole := strings.ToLower(strings.TrimSpace(rawRole))
	if newRole == "" {
		return NewHTTPError(http.StatusBadRequest, "Role is required")
	}
	if newRole != "user" && newRole != "moderator" && newRole != "admin" {
		return NewHTTPError(http.StatusBadRequest, "Unsupported role")
	}
	target, reason, err := s.prepareAction(ctx, actorRole, targetID, rawReason)
	if err != nil {
		return err
	}
	updated, err := s.store.ChangeAdminUserRole(ctx, target.ID, newRole)
	if err != nil {
		return err
	}
	if !updated {
		return NewHTTPError(http.StatusNotFound, "User not found")
	}
	return s.recordAudit(ctx, actorID, actorRole, "change_role", "user", target.ID, reason, map[string]string{"role": newRole})
}

func (s *Service) ReportGroups(ctx context.Context, rawStatus string, rawTargetType string, page int, size int) (PagedResponse[ReportGroupResponse], error) {
	status, err := normalizeOptionalStatus(rawStatus)
	if err != nil {
		return PagedResponse[ReportGroupResponse]{}, err
	}
	targetType, err := normalizeOptionalTargetType(rawTargetType)
	if err != nil {
		return PagedResponse[ReportGroupResponse]{}, err
	}
	page, size = paging.Clamp(page, size, 20, 100)
	groups, total, err := s.store.ListReportGroupsWithCount(ctx, status, targetType, size, page*size)
	if err != nil {
		return PagedResponse[ReportGroupResponse]{}, err
	}
	if len(groups) == 0 {
		return paging.New([]ReportGroupResponse{}, page, size, total), nil
	}
	entriesByGroup, err := s.store.BatchListReportEntries(ctx, groups)
	if err != nil {
		return PagedResponse[ReportGroupResponse]{}, err
	}
	responses := make([]ReportGroupResponse, len(groups))
	errs := make([]error, len(groups))
	sem := make(chan struct{}, 6)
	var wg sync.WaitGroup
	for i, group := range groups {
		wg.Go(func() {
			sem <- struct{}{}
			defer func() { <-sem }()
			target, err := s.store.ResolveReportTarget(ctx, group.TargetType, group.TargetID)
			if err != nil {
				errs[i] = err
				return
			}
			responses[i] = mapReportGroup(group, target, entriesByGroup[i])
		})
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return PagedResponse[ReportGroupResponse]{}, err
		}
	}
	return paging.New(responses, page, size, total), nil
}

func (s *Service) RefreshRecommendationNeighbors(ctx context.Context, actorID string, actorRole string) (RecommendationNeighborsRefreshResponse, error) {
	if err := requireAdminRole(actorRole); err != nil {
		return RecommendationNeighborsRefreshResponse{}, err
	}
	count, err := s.store.RefreshRecommendationItemNeighbors(ctx)
	if err != nil {
		return RecommendationNeighborsRefreshResponse{}, err
	}
	if err := s.recordAudit(ctx, actorID, actorRole, "refresh_recommendation_neighbors", "system", "", "Manual recommendation neighbors refresh", map[string]string{
		"neighborCount": strconv.Itoa(count),
	}); err != nil {
		return RecommendationNeighborsRefreshResponse{}, err
	}
	return RecommendationNeighborsRefreshResponse{
		NeighborCount: count,
		RefreshedAt:   timefmt.RFC3339(s.now()),
	}, nil
}

func (s *Service) AuditLog(ctx context.Context, rawActionType string, rawTargetType string, page int, size int) (PagedResponse[AuditLogResponse], error) {
	actionType := cleanFilter(rawActionType)
	targetType := cleanFilter(rawTargetType)
	page, size = paging.Clamp(page, size, 25, 100)
	total, err := s.store.CountAuditLog(ctx, actionType, targetType)
	if err != nil {
		return PagedResponse[AuditLogResponse]{}, err
	}
	rows, err := s.store.ListAuditLog(ctx, actionType, targetType, size, page*size)
	if err != nil {
		return PagedResponse[AuditLogResponse]{}, err
	}
	responses := make([]AuditLogResponse, 0, len(rows))
	for _, row := range rows {
		responses = append(responses, mapAuditLog(row))
	}
	return paging.New(responses, page, size, total), nil
}

func normalizeStatsPeriod(rawPeriod string) (StatsWindow, error) {
	period := strings.ToLower(strings.TrimSpace(rawPeriod))
	if period == "" {
		period = "lifetime"
	}
	switch period {
	case "lifetime":
		return StatsWindow{Period: period}, nil
	case "365d":
		return StatsWindow{Period: period, Interval: "365 days"}, nil
	case "30d":
		return StatsWindow{Period: period, Interval: "30 days"}, nil
	case "7d":
		return StatsWindow{Period: period, Interval: "7 days"}, nil
	default:
		return StatsWindow{}, NewHTTPError(http.StatusBadRequest, "Unsupported stats period")
	}
}

func normalizeIdentifier(rawIdentifier string) (string, error) {
	identifier := strings.TrimSpace(rawIdentifier)
	if identifier == "" {
		return "", NewHTTPError(http.StatusBadRequest, "identifier is required")
	}
	if len(identifier) > 254 {
		return "", NewHTTPError(http.StatusBadRequest, "identifier is too long")
	}
	return identifier, nil
}

func normalizeReason(rawReason string) (string, error) {
	reason := strings.TrimSpace(rawReason)
	if reason == "" {
		return "", NewHTTPError(http.StatusBadRequest, "Reason is required")
	}
	if utf8.RuneCountInString(reason) > 1000 {
		return "", NewHTTPError(http.StatusBadRequest, "Reason must be 1000 characters or fewer")
	}
	return reason, nil
}

func normalizeRequiredTargetType(rawTargetType string) (string, error) {
	value := strings.ToLower(strings.TrimSpace(rawTargetType))
	switch value {
	case "post", "review", "user", "comment":
		return value, nil
	default:
		return "", NewHTTPError(http.StatusBadRequest, "Unsupported report target")
	}
}

func normalizeReportAction(rawAction string) (string, error) {
	value := strings.ToLower(strings.TrimSpace(rawAction))
	switch value {
	case "dismiss", "mark_reviewed", "delete_content", "warn_user", "suspend_user", "ban_user":
		return value, nil
	default:
		return "", NewHTTPError(http.StatusBadRequest, "Unsupported report action")
	}
}

func normalizeOptionalStatus(status string) (*string, error) {
	value := cleanFilter(status)
	if value == nil {
		return nil, nil
	}
	switch *value {
	case "open", "reviewed", "dismissed", "actioned":
		return value, nil
	default:
		return nil, NewHTTPError(http.StatusBadRequest, "Unsupported report status")
	}
}

func normalizeOptionalTargetType(targetType string) (*string, error) {
	value := cleanFilter(targetType)
	if value == nil {
		return nil, nil
	}
	switch *value {
	case "post", "review", "user", "comment":
		return value, nil
	default:
		return nil, NewHTTPError(http.StatusBadRequest, "Unsupported report target")
	}
}

func cleanFilter(value string) *string {
	cleaned := strings.ToLower(strings.TrimSpace(value))
	if cleaned == "" {
		return nil
	}
	return &cleaned
}

func (s *Service) prepareAction(ctx context.Context, actorRole string, targetID string, rawReason string) (TargetUser, string, error) {
	reason, err := normalizeReason(rawReason)
	if err != nil {
		return TargetUser{}, "", err
	}
	target, err := s.requireTargetUser(ctx, targetID)
	if err != nil {
		return TargetUser{}, "", err
	}
	return target, reason, ensureCanAct(actorRole, target.Role)
}

func (s *Service) requireTargetUser(ctx context.Context, targetID string) (TargetUser, error) {
	id := strings.TrimSpace(targetID)
	if id == "" {
		return TargetUser{}, NewHTTPError(http.StatusNotFound, "User not found")
	}
	target, found, err := s.store.FindAdminTargetUser(ctx, id)
	if err != nil {
		return TargetUser{}, err
	}
	if !found {
		return TargetUser{}, NewHTTPError(http.StatusNotFound, "User not found")
	}
	return target, nil
}

func requireAdminRole(role string) error {
	if moderation.RoleRank(role) < 2 {
		return NewHTTPError(http.StatusForbidden, "Admin role is required")
	}
	return nil
}

func ensureCanAct(actorRole string, targetRole string) error {
	if moderation.RoleRank(actorRole) <= moderation.RoleRank(targetRole) {
		return NewHTTPError(http.StatusForbidden, "You cannot act on this user")
	}
	return nil
}

func normalizeRole(role string) string {
	value := strings.ToLower(strings.TrimSpace(role))
	if value == "" {
		return "user"
	}
	return value
}

func mapUserDetail(user UserDetail) UserDetailResponse {
	return UserDetailResponse{
		ID:                 user.ID,
		Username:           user.Username,
		Email:              user.Email,
		Role:               user.Role,
		AccountStatus:      user.AccountStatus,
		EmailVerified:      user.EmailVerified,
		CreatedAt:          timefmt.RFC3339(user.CreatedAt),
		SuspendedUntil:     timefmt.RFC3339Pointer(user.SuspendedUntil),
		BanDeleteAfter:     timefmt.RFC3339Pointer(user.BanDeleteAfter),
		ModerationReason:   user.ModerationReason,
		WarningCount:       user.WarningCount,
		ActiveSessionCount: user.ActiveSessionCount,
	}
}

func mapReportGroup(group ReportGroup, target *ReportTarget, entries []ReportEntry) ReportGroupResponse {
	reportResponses := make([]ReportEntryResponse, 0, len(entries))
	for _, entry := range entries {
		reportResponses = append(reportResponses, ReportEntryResponse{
			ID:        entry.ID,
			Reporter:  entry.Reporter,
			Reason:    entry.Reason,
			Status:    entry.Status,
			CreatedAt: timefmt.RFC3339(entry.CreatedAt),
		})
	}
	return ReportGroupResponse{
		TargetType:       group.TargetType,
		TargetID:         group.TargetID,
		Status:           group.Status,
		ReportCount:      group.ReportCount,
		FirstReportedAt:  timefmt.RFC3339(group.FirstReportedAt),
		LatestReportedAt: timefmt.RFC3339(group.LatestReportedAt),
		TargetPreview:    group.TargetPreview,
		Target:           mapReportTarget(target),
		Reports:          reportResponses,
	}
}

func (s *Service) recordAudit(ctx context.Context, actorID string, actorRole string, actionType string, targetType string, targetID string, reason string, metadata map[string]string) error {
	return s.store.RecordAdminAudit(ctx, AuditEvent{
		ActorID:    actorID,
		ActorRole:  normalizeRole(actorRole),
		ActionType: actionType,
		TargetType: targetType,
		TargetID:   targetID,
		Reason:     reason,
		Metadata:   metadata,
	})
}

func mapReportTarget(target *ReportTarget) *ReportTargetResponse {
	if target == nil {
		return nil
	}
	return &ReportTargetResponse{
		TargetType:       target.TargetType,
		TargetID:         target.TargetID,
		Title:            target.Title,
		Body:             target.Body,
		Status:           target.Status,
		URL:              target.URL,
		Author:           target.Author,
		Media:            target.Media,
		ReviewTargetType: target.ReviewTargetType,
		SeasonNumber:     target.SeasonNumber,
		EpisodeNumber:    target.EpisodeNumber,
		CreatedAt:        timefmt.RFC3339(target.CreatedAt),
		DeletedAt:        timefmt.RFC3339Pointer(target.DeletedAt),
	}
}

func mapAuditLog(entry AuditLogEntry) AuditLogResponse {
	metadata := entry.Metadata
	if metadata == nil {
		metadata = map[string]any{}
	}
	return AuditLogResponse{
		ID:            entry.ID,
		ActorID:       entry.ActorID,
		ActorUsername: entry.ActorUsername,
		ActorRole:     entry.ActorRole,
		ActionType:    entry.ActionType,
		TargetType:    entry.TargetType,
		TargetID:      entry.TargetID,
		Reason:        entry.Reason,
		Metadata:      metadata,
		CreatedAt:     timefmt.RFC3339(entry.CreatedAt),
	}
}
