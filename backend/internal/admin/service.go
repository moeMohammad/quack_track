package admin

import (
	"context"
	"math"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Store interface {
	AdminStats(context.Context, StatsWindow) (StatsData, error)
	LookupAdminUser(context.Context, string) (*UserDetail, error)
	FindAdminTargetUser(context.Context, string) (TargetUser, bool, error)
	CreateAdminModerationWarning(context.Context, ModerationWarning) error
	CreateAdminAccountNotification(context.Context, string, string, string) error
	SuspendAdminUser(context.Context, UserRestriction) (bool, error)
	BanAdminUser(context.Context, UserRestriction) (bool, error)
	ClearAdminUserRestriction(context.Context, string) (bool, error)
	AnonymizeAdminUser(context.Context, string) (bool, error)
	ChangeAdminUserRole(context.Context, string, string) (bool, error)
	RevokeAdminUserSessions(context.Context, string) error
	ResolveReportedUser(context.Context, string, string) (string, bool, error)
	DeleteAdminTargetContent(context.Context, string, string, string, string) (bool, error)
	UpdateReportGroupStatus(context.Context, string, string, string) error
	RecordAdminAudit(context.Context, AuditEvent) error
	CountReportGroups(context.Context, *string, *string) (int64, error)
	ListReportGroups(context.Context, *string, *string, int, int) ([]ReportGroup, error)
	ResolveReportTarget(context.Context, string, string) (*ReportTarget, error)
	ResolveTargetOwner(context.Context, string, string) (*ActorSummary, error)
	ListReportEntries(context.Context, string, string) ([]ReportEntry, error)
	CountAuditLog(context.Context, *string, *string) (int64, error)
	ListAuditLog(context.Context, *string, *string, int, int) ([]AuditLogEntry, error)
	RefreshRecommendationItemNeighbors(context.Context) (int, error)
}

type EmailSender interface {
	SendWarningEmail(context.Context, string, string, string, int) error
	SendSuspensionEmail(context.Context, string, string, string, time.Time, string) error
	SendBanEmail(context.Context, string, string, string, time.Time, string) error
}

type NoopEmailSender struct{}

func (NoopEmailSender) SendWarningEmail(context.Context, string, string, string, int) error {
	return nil
}

func (NoopEmailSender) SendSuspensionEmail(context.Context, string, string, string, time.Time, string) error {
	return nil
}

func (NoopEmailSender) SendBanEmail(context.Context, string, string, string, time.Time, string) error {
	return nil
}

type Config struct {
	EmailSender  EmailSender
	SupportEmail string
}

type Service struct {
	store        Store
	now          func() time.Time
	emailSender  EmailSender
	supportEmail string
}

func NewService(store Store, configs ...Config) *Service {
	config := Config{}
	if len(configs) > 0 {
		config = configs[0]
	}
	if config.EmailSender == nil {
		config.EmailSender = NoopEmailSender{}
	}
	if strings.TrimSpace(config.SupportEmail) == "" {
		config.SupportEmail = "support@quacktrack.tv"
	}
	return &Service{
		store:        store,
		now:          time.Now,
		emailSender:  config.EmailSender,
		supportEmail: config.SupportEmail,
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
	return StatsResponse{
		Period:               window.Period,
		Counts:               data.Counts,
		MostReviewedShows:    data.MostReviewedShows,
		MostReviewedMovies:   data.MostReviewedMovies,
		MostFavoritedShows:   data.MostFavoritedShows,
		MostFavoritedMovies:  data.MostFavoritedMovies,
		MostPostedMedia:      data.MostPostedMedia,
		MostActiveUsers:      data.MostActiveUsers,
		HighestReportTargets: data.HighestReportTargets,
		Moderation:           data.Moderation,
	}, nil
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
		userRequest := UserActionRequest{Reason: reason, SuspendedUntil: request.SuspendedUntil}
		if action == "warn_user" {
			if err := s.WarnUser(ctx, actorID, actorRole, userID, userRequest.Reason); err != nil {
				return err
			}
		} else if action == "suspend_user" {
			if err := s.SuspendUser(ctx, actorID, actorRole, userID, userRequest.Reason, userRequest.SuspendedUntil); err != nil {
				return err
			}
		} else if err := s.BanUser(ctx, actorID, actorRole, userID, userRequest.Reason); err != nil {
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
	reason, err := normalizeReason(rawReason)
	if err != nil {
		return err
	}
	target, err := s.requireTargetUser(ctx, targetID)
	if err != nil {
		return err
	}
	if err := ensureCanAct(actorRole, target.Role); err != nil {
		return err
	}
	if err := s.store.CreateAdminModerationWarning(ctx, ModerationWarning{
		UserID:     target.ID,
		ActorID:    actorID,
		SourceType: "user",
		Reason:     reason,
	}); err != nil {
		return err
	}
	if err := s.store.CreateAdminAccountNotification(ctx, target.ID, "account_warning", preview(reason)); err != nil {
		return err
	}
	s.trySendWarningEmail(ctx, target, reason)
	return s.recordAudit(ctx, actorID, actorRole, "warn_user", "user", target.ID, reason, map[string]string{})
}

func (s *Service) SuspendUser(ctx context.Context, actorID string, actorRole string, targetID string, rawReason string, suspendedUntil *time.Time) error {
	reason, err := normalizeReason(rawReason)
	if err != nil {
		return err
	}
	target, err := s.requireTargetUser(ctx, targetID)
	if err != nil {
		return err
	}
	if err := ensureCanAct(actorRole, target.Role); err != nil {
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
	if err := s.store.RevokeAdminUserSessions(ctx, target.ID); err != nil {
		return err
	}
	if err := s.store.CreateAdminAccountNotification(ctx, target.ID, "account_suspended", preview(reason)); err != nil {
		return err
	}
	s.trySendSuspensionEmail(ctx, target, reason, until)
	return s.recordAudit(ctx, actorID, actorRole, "suspend_user", "user", target.ID, reason, map[string]string{"suspendedUntil": until.Format(time.RFC3339)})
}

func (s *Service) BanUser(ctx context.Context, actorID string, actorRole string, targetID string, rawReason string) error {
	reason, err := normalizeReason(rawReason)
	if err != nil {
		return err
	}
	target, err := s.requireTargetUser(ctx, targetID)
	if err != nil {
		return err
	}
	if err := ensureCanAct(actorRole, target.Role); err != nil {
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
	if err := s.store.RevokeAdminUserSessions(ctx, target.ID); err != nil {
		return err
	}
	if err := s.store.CreateAdminAccountNotification(ctx, target.ID, "account_banned", preview(reason)); err != nil {
		return err
	}
	s.trySendBanEmail(ctx, target, reason, deleteAfter)
	return s.recordAudit(ctx, actorID, actorRole, "ban_user", "user", target.ID, reason, map[string]string{"banDeleteAfter": deleteAfter.Format(time.RFC3339)})
}

func (s *Service) ClearRestriction(ctx context.Context, actorID string, actorRole string, targetID string, rawReason string) error {
	reason, err := normalizeReason(rawReason)
	if err != nil {
		return err
	}
	target, err := s.requireTargetUser(ctx, targetID)
	if err != nil {
		return err
	}
	if err := ensureCanAct(actorRole, target.Role); err != nil {
		return err
	}
	updated, err := s.store.ClearAdminUserRestriction(ctx, target.ID)
	if err != nil {
		return err
	}
	if !updated {
		return NewHTTPError(http.StatusNotFound, "User not found")
	}
	if err := s.store.CreateAdminAccountNotification(ctx, target.ID, "account_reinstated", preview(reason)); err != nil {
		return err
	}
	return s.recordAudit(ctx, actorID, actorRole, "clear_restriction", "user", target.ID, reason, map[string]string{})
}

func (s *Service) AnonymizeAfterBan(ctx context.Context, actorID string, actorRole string, targetID string, rawReason string) error {
	reason, err := normalizeReason(rawReason)
	if err != nil {
		return err
	}
	target, err := s.requireTargetUser(ctx, targetID)
	if err != nil {
		return err
	}
	if err := ensureCanAct(actorRole, target.Role); err != nil {
		return err
	}
	if target.AccountStatus != "banned" {
		return NewHTTPError(http.StatusBadRequest, "Only banned users can be anonymized")
	}
	updated, err := s.store.AnonymizeAdminUser(ctx, target.ID)
	if err != nil {
		return err
	}
	if !updated {
		return NewHTTPError(http.StatusNotFound, "User not found")
	}
	if err := s.store.RevokeAdminUserSessions(ctx, target.ID); err != nil {
		return err
	}
	return s.recordAudit(ctx, actorID, actorRole, "anonymize_after_ban", "user", target.ID, reason, map[string]string{})
}

func (s *Service) ChangeRole(ctx context.Context, actorID string, actorRole string, targetID string, rawRole string, rawReason string) error {
	if normalizeRole(actorRole) != "owner" {
		return NewHTTPError(http.StatusForbidden, "Owner role is required")
	}
	newRole := normalizeRole(rawRole)
	if newRole != "user" && newRole != "moderator" && newRole != "admin" {
		return NewHTTPError(http.StatusBadRequest, "Unsupported role")
	}
	reason, err := normalizeReason(rawReason)
	if err != nil {
		return err
	}
	target, err := s.requireTargetUser(ctx, targetID)
	if err != nil {
		return err
	}
	if err := ensureCanAct(actorRole, target.Role); err != nil {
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

type batchAdminReportStore interface {
	ListReportGroupsWithCount(context.Context, *string, *string, int, int) ([]ReportGroup, int64, error)
	BatchListReportEntries(context.Context, []ReportGroup) ([][]ReportEntry, error)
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
	safePage, safeSize, offset := pageParams(page, size, 20)
	var (
		total  int64
		groups []ReportGroup
	)
	batchStore, hasBatch := s.store.(batchAdminReportStore)
	if hasBatch {
		groups, total, err = batchStore.ListReportGroupsWithCount(ctx, status, targetType, safeSize, offset)
		if err != nil {
			return PagedResponse[ReportGroupResponse]{}, err
		}
	} else {
		total, err = s.store.CountReportGroups(ctx, status, targetType)
		if err != nil {
			return PagedResponse[ReportGroupResponse]{}, err
		}
		groups, err = s.store.ListReportGroups(ctx, status, targetType, safeSize, offset)
		if err != nil {
			return PagedResponse[ReportGroupResponse]{}, err
		}
	}
	if len(groups) == 0 {
		return pageResponse([]ReportGroupResponse{}, safePage, safeSize, total), nil
	}
	if hasBatch {
		entriesByGroup, err := batchStore.BatchListReportEntries(ctx, groups)
		if err != nil {
			return PagedResponse[ReportGroupResponse]{}, err
		}
		responses := make([]ReportGroupResponse, len(groups))
		errs := make([]error, len(groups))
		sem := make(chan struct{}, 6)
		var wg sync.WaitGroup
		for i, group := range groups {
			wg.Add(1)
			go func(idx int, g ReportGroup) {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				target, err := s.store.ResolveReportTarget(ctx, g.TargetType, g.TargetID)
				if err != nil {
					errs[idx] = err
					return
				}
				var owner *ActorSummary
				if target != nil && target.Author != nil {
					owner = target.Author
				} else {
					owner, err = s.store.ResolveTargetOwner(ctx, g.TargetType, g.TargetID)
					if err != nil {
						errs[idx] = err
						return
					}
				}
				responses[idx] = mapReportGroup(g, target, owner, entriesByGroup[idx])
			}(i, group)
		}
		wg.Wait()
		for _, err := range errs {
			if err != nil {
				return PagedResponse[ReportGroupResponse]{}, err
			}
		}
		return pageResponse(responses, safePage, safeSize, total), nil
	}
	responses := make([]ReportGroupResponse, 0, len(groups))
	for _, group := range groups {
		target, err := s.store.ResolveReportTarget(ctx, group.TargetType, group.TargetID)
		if err != nil {
			return PagedResponse[ReportGroupResponse]{}, err
		}
		owner := (*ActorSummary)(nil)
		if target != nil && target.Author != nil {
			owner = target.Author
		} else {
			owner, err = s.store.ResolveTargetOwner(ctx, group.TargetType, group.TargetID)
			if err != nil {
				return PagedResponse[ReportGroupResponse]{}, err
			}
		}
		entries, err := s.store.ListReportEntries(ctx, group.TargetType, group.TargetID)
		if err != nil {
			return PagedResponse[ReportGroupResponse]{}, err
		}
		responses = append(responses, mapReportGroup(group, target, owner, entries))
	}
	return pageResponse(responses, safePage, safeSize, total), nil
}

func (s *Service) RefreshRecommendationNeighbors(ctx context.Context, actorID string, actorRole string) (RecommendationNeighborsRefreshResponse, error) {
	if err := requireAdminRole(actorRole); err != nil {
		return RecommendationNeighborsRefreshResponse{}, err
	}
	count, err := s.store.RefreshRecommendationItemNeighbors(ctx)
	if err != nil {
		return RecommendationNeighborsRefreshResponse{}, err
	}
	if err := s.recordAudit(ctx, actorID, actorRole, "refresh_recommendation_neighbors", "system", "recommendation_item_neighbors", "Manual recommendation neighbors refresh", map[string]string{
		"neighborCount": strconv.Itoa(count),
	}); err != nil {
		return RecommendationNeighborsRefreshResponse{}, err
	}
	return RecommendationNeighborsRefreshResponse{
		NeighborCount: count,
		RefreshedAt:   formatTime(s.now()),
	}, nil
}

func (s *Service) AuditLog(ctx context.Context, actorRole string, rawActionType string, rawTargetType string, page int, size int) (PagedResponse[AuditLogResponse], error) {
	actionType := cleanFilter(rawActionType)
	targetType := cleanFilter(rawTargetType)
	safePage, safeSize, offset := pageParams(page, size, 25)
	total, err := s.store.CountAuditLog(ctx, actionType, targetType)
	if err != nil {
		return PagedResponse[AuditLogResponse]{}, err
	}
	rows, err := s.store.ListAuditLog(ctx, actionType, targetType, safeSize, offset)
	if err != nil {
		return PagedResponse[AuditLogResponse]{}, err
	}
	owner := strings.EqualFold(strings.TrimSpace(actorRole), "owner")
	responses := make([]AuditLogResponse, 0, len(rows))
	for _, row := range rows {
		responses = append(responses, mapAuditLog(row, owner))
	}
	return pageResponse(responses, safePage, safeSize, total), nil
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
	if len(reason) > 1000 {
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
	if roleRank(role) < 2 {
		return NewHTTPError(http.StatusForbidden, "Admin role is required")
	}
	return nil
}

func ensureCanAct(actorRole string, targetRole string) error {
	if roleRank(actorRole) <= roleRank(targetRole) {
		return NewHTTPError(http.StatusForbidden, "You cannot act on this user")
	}
	return nil
}

func roleRank(role string) int {
	switch normalizeRole(role) {
	case "owner":
		return 3
	case "admin":
		return 2
	case "moderator":
		return 1
	default:
		return 0
	}
}

func normalizeRole(role string) string {
	value := strings.ToLower(strings.TrimSpace(role))
	if value == "" {
		return "user"
	}
	return value
}

func pageParams(page int, size int, defaultSize int) (int, int, int) {
	safePage := page
	if safePage < 0 {
		safePage = 0
	}
	safeSize := size
	if safeSize <= 0 {
		safeSize = defaultSize
	}
	if safeSize > 100 {
		safeSize = 100
	}
	return safePage, safeSize, safePage * safeSize
}

func pageResponse[T any](content []T, page int, size int, total int64) PagedResponse[T] {
	totalPages := 0
	if size > 0 {
		totalPages = int(math.Ceil(float64(total) / float64(size)))
	}
	return PagedResponse[T]{
		Content:       content,
		Page:          page,
		Size:          size,
		TotalElements: total,
		TotalPages:    totalPages,
		Last:          page+1 >= totalPages,
	}
}

func (s *Service) trySendWarningEmail(ctx context.Context, target TargetUser, reason string) {
	_ = s.emailSender.SendWarningEmail(ctx, target.Email, target.Username, reason, 1)
}

func (s *Service) trySendSuspensionEmail(ctx context.Context, target TargetUser, reason string, suspendedUntil time.Time) {
	_ = s.emailSender.SendSuspensionEmail(ctx, target.Email, target.Username, reason, suspendedUntil, s.supportEmail)
}

func (s *Service) trySendBanEmail(ctx context.Context, target TargetUser, reason string, deleteAfter time.Time) {
	_ = s.emailSender.SendBanEmail(ctx, target.Email, target.Username, reason, deleteAfter, s.supportEmail)
}

func mapUserDetail(user UserDetail) UserDetailResponse {
	return UserDetailResponse{
		ID:                 user.ID,
		Username:           user.Username,
		Email:              user.Email,
		Role:               defaultString(user.Role, "user"),
		AccountStatus:      defaultString(user.AccountStatus, "active"),
		EmailVerified:      user.EmailVerified,
		CreatedAt:          formatTime(user.CreatedAt),
		SuspendedUntil:     formatTimePointer(user.SuspendedUntil),
		BanDeleteAfter:     formatTimePointer(user.BanDeleteAfter),
		ModerationReason:   user.ModerationReason,
		WarningCount:       user.WarningCount,
		ActiveSessionCount: user.ActiveSessionCount,
	}
}

func mapReportGroup(group ReportGroup, target *ReportTarget, owner *ActorSummary, entries []ReportEntry) ReportGroupResponse {
	reportResponses := make([]ReportEntryResponse, 0, len(entries))
	for _, entry := range entries {
		reportResponses = append(reportResponses, ReportEntryResponse{
			ID:        entry.ID,
			Reporter:  withDefaultRole(entry.Reporter),
			Reason:    entry.Reason,
			Status:    entry.Status,
			CreatedAt: formatTime(entry.CreatedAt),
		})
	}
	return ReportGroupResponse{
		TargetType:       group.TargetType,
		TargetID:         group.TargetID,
		Status:           group.Status,
		ReportCount:      group.ReportCount,
		FirstReportedAt:  formatTime(group.FirstReportedAt),
		LatestReportedAt: formatTime(group.LatestReportedAt),
		TargetPreview:    group.TargetPreview,
		Target:           mapReportTarget(target),
		TargetOwner:      mapActorPointer(owner),
		Reports:          reportResponses,
	}
}

func (s *Service) recordAudit(ctx context.Context, actorID string, actorRole string, actionType string, targetType string, targetID string, reason string, metadata map[string]string) error {
	if metadata == nil {
		metadata = map[string]string{}
	}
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

func preview(value string) string {
	compact := strings.Join(strings.Fields(value), " ")
	if len(compact) <= 160 {
		return compact
	}
	return strings.TrimSpace(compact[:159]) + "..."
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
		Author:           mapActorPointer(target.Author),
		Media:            mapMediaPointer(target.Media),
		ReviewTargetType: target.ReviewTargetType,
		SeasonNumber:     target.SeasonNumber,
		EpisodeNumber:    target.EpisodeNumber,
		CreatedAt:        formatTime(target.CreatedAt),
		DeletedAt:        formatTimePointer(target.DeletedAt),
	}
}

func mapAuditLog(entry AuditLogEntry, owner bool) AuditLogResponse {
	metadata := entry.Metadata
	if metadata == nil {
		metadata = map[string]any{}
	}
	response := AuditLogResponse{
		ID:            entry.ID,
		ActorID:       entry.ActorID,
		ActorUsername: entry.ActorUsername,
		ActorRole:     defaultString(entry.ActorRole, "user"),
		ActionType:    entry.ActionType,
		TargetType:    entry.TargetType,
		TargetID:      entry.TargetID,
		Reason:        entry.Reason,
		Metadata:      metadata,
		CreatedAt:     formatTime(entry.CreatedAt),
	}
	if owner {
		response.IPAddress = entry.IPAddress
		response.UserAgent = entry.UserAgent
	}
	return response
}

func mapActorPointer(actor *ActorSummary) *ActorSummary {
	if actor == nil {
		return nil
	}
	mapped := withDefaultRole(*actor)
	return &mapped
}

func mapMediaPointer(media *MediaSummary) *MediaSummary {
	if media == nil {
		return nil
	}
	mapped := *media
	if strings.TrimSpace(mapped.MediaVariant) == "" {
		mapped.MediaVariant = "main"
	}
	return &mapped
}

func withDefaultRole(actor ActorSummary) ActorSummary {
	actor.Role = defaultString(actor.Role, "user")
	return actor
}

func defaultString(value string, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

func formatTime(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.UTC().Format(time.RFC3339)
}

func formatTimePointer(value *time.Time) *string {
	if value == nil {
		return nil
	}
	formatted := formatTime(*value)
	return &formatted
}
