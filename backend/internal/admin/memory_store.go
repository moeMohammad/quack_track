package admin

import (
	"context"
	"sort"
	"strings"
	"sync"
)

type MemoryStore struct {
	mu sync.Mutex

	reportGroups  []ReportGroup
	reportTargets map[string]ReportTarget
	targetOwners  map[string]ActorSummary
	reportEntries map[string][]ReportEntry
	auditLog      []AuditLogEntry

	statsData       map[StatsWindow]StatsData
	lastStatsWindow StatsWindow

	userDetails          map[string]UserDetail
	lastLookupIdentifier string
	targetUsers          map[string]TargetUser
	warnings             []ModerationWarning
	notifications        []adminNotification
	suspensions          []UserRestriction
	bans                 []UserRestriction
	revokedSessions      []string
	clearedRestrictions  []string
	anonymizedUsers      []string
	roleChanges          map[string]string
	reportedUsers        map[string]string
	deletableTargets     map[string]bool
	deletedTargets       []adminDeletedTarget
	reportStatusUpdates  []adminReportStatusUpdate
	auditEvents          []AuditEvent

	neighborRefreshResult int
	neighborRefreshCount  int
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		reportTargets:    map[string]ReportTarget{},
		targetOwners:     map[string]ActorSummary{},
		reportEntries:    map[string][]ReportEntry{},
		statsData:        map[StatsWindow]StatsData{},
		userDetails:      map[string]UserDetail{},
		targetUsers:      map[string]TargetUser{},
		roleChanges:      map[string]string{},
		reportedUsers:    map[string]string{},
		deletableTargets: map[string]bool{},
	}
}

func (s *MemoryStore) SaveStatsData(window StatsWindow, data StatsData) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.statsData[window] = data
}

func (s *MemoryStore) SaveUserDetail(identifier string, detail UserDetail) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.userDetails[strings.ToLower(strings.TrimSpace(identifier))] = detail
}

func (s *MemoryStore) SaveTargetUser(user TargetUser) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.targetUsers[user.ID] = user
}

func (s *MemoryStore) SaveReportedUser(targetType string, targetID string, userID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reportedUsers[reportKey(targetType, targetID)] = userID
}

func (s *MemoryStore) SaveDeletableTarget(targetType string, targetID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.deletableTargets[reportKey(targetType, targetID)] = true
}

func (s *MemoryStore) SaveReportGroup(group ReportGroup) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reportGroups = append(s.reportGroups, group)
}

func (s *MemoryStore) SaveReportTarget(target ReportTarget) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reportTargets[targetKey(target.TargetType, target.TargetID)] = target
}

func (s *MemoryStore) SaveTargetOwner(targetType string, targetID string, owner ActorSummary) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.targetOwners[reportKey(targetType, targetID)] = owner
}

func (s *MemoryStore) SaveReportEntry(entry ReportEntry) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reportEntries[reportKey(entry.TargetType, entry.TargetID)] = append(s.reportEntries[reportKey(entry.TargetType, entry.TargetID)], entry)
}

func (s *MemoryStore) SaveAuditLog(entry AuditLogEntry) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.auditLog = append(s.auditLog, entry)
}

func (s *MemoryStore) AdminStats(_ context.Context, window StatsWindow) (StatsData, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lastStatsWindow = window
	return copyStatsData(s.statsData[window]), nil
}

func (s *MemoryStore) LookupAdminUser(_ context.Context, identifier string) (*UserDetail, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lastLookupIdentifier = identifier
	user, ok := s.userDetails[strings.ToLower(strings.TrimSpace(identifier))]
	if !ok {
		return nil, nil
	}
	return &user, nil
}

func (s *MemoryStore) FindAdminTargetUser(_ context.Context, userID string) (TargetUser, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	user, ok := s.targetUsers[userID]
	return user, ok, nil
}

func (s *MemoryStore) CreateAdminModerationWarning(_ context.Context, warning ModerationWarning) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.warnings = append(s.warnings, warning)
	return nil
}

func (s *MemoryStore) CreateAdminAccountNotification(_ context.Context, recipientID string, notificationType string, preview string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.notifications = append(s.notifications, adminNotification{recipientID: recipientID, notificationType: notificationType, preview: preview})
	return nil
}

func (s *MemoryStore) SuspendAdminUser(_ context.Context, restriction UserRestriction) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.targetUsers[restriction.UserID]; !ok {
		return false, nil
	}
	s.suspensions = append(s.suspensions, restriction)
	return true, nil
}

func (s *MemoryStore) BanAdminUser(_ context.Context, restriction UserRestriction) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.targetUsers[restriction.UserID]; !ok {
		return false, nil
	}
	s.bans = append(s.bans, restriction)
	return true, nil
}

func (s *MemoryStore) ClearAdminUserRestriction(_ context.Context, userID string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.targetUsers[userID]; !ok {
		return false, nil
	}
	s.clearedRestrictions = append(s.clearedRestrictions, userID)
	return true, nil
}

func (s *MemoryStore) AnonymizeAdminUser(_ context.Context, userID string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.targetUsers[userID]; !ok {
		return false, nil
	}
	s.anonymizedUsers = append(s.anonymizedUsers, userID)
	return true, nil
}

func (s *MemoryStore) ChangeAdminUserRole(_ context.Context, userID string, role string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.targetUsers[userID]; !ok {
		return false, nil
	}
	s.roleChanges[userID] = role
	return true, nil
}

func (s *MemoryStore) RevokeAdminUserSessions(_ context.Context, userID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.revokedSessions = append(s.revokedSessions, userID)
	return nil
}

func (s *MemoryStore) ResolveReportedUser(_ context.Context, targetType string, targetID string) (string, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	userID, ok := s.reportedUsers[reportKey(targetType, targetID)]
	if ok {
		return userID, true, nil
	}
	if targetType == "user" {
		if _, ok := s.targetUsers[targetID]; ok {
			return targetID, true, nil
		}
	}
	return "", false, nil
}

func (s *MemoryStore) DeleteAdminTargetContent(_ context.Context, actorID string, targetType string, targetID string, reason string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if targetType != "post" && targetType != "review" && targetType != "comment" {
		return false, NewHTTPError(400, "Target is not content")
	}
	if !s.deletableTargets[reportKey(targetType, targetID)] {
		return false, nil
	}
	s.deletedTargets = append(s.deletedTargets, adminDeletedTarget{actorID: actorID, targetType: targetType, targetID: targetID, reason: reason})
	return true, nil
}

func (s *MemoryStore) UpdateReportGroupStatus(_ context.Context, targetType string, targetID string, status string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reportStatusUpdates = append(s.reportStatusUpdates, adminReportStatusUpdate{targetType: targetType, targetID: targetID, status: status})
	return nil
}

func (s *MemoryStore) RefreshRecommendationItemNeighbors(_ context.Context) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.neighborRefreshCount++
	return s.neighborRefreshResult, nil
}

func (s *MemoryStore) SaveNeighborRefreshResult(count int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.neighborRefreshResult = count
}

func (s *MemoryStore) NeighborRefreshCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.neighborRefreshCount
}

func (s *MemoryStore) RecordAdminAudit(_ context.Context, event AuditEvent) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.auditEvents = append(s.auditEvents, event)
	return nil
}

func (s *MemoryStore) CountReportGroups(_ context.Context, status *string, targetType *string) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return int64(len(s.filteredReportGroups(status, targetType))), nil
}

func (s *MemoryStore) ListReportGroups(_ context.Context, status *string, targetType *string, limit int, offset int) ([]ReportGroup, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	groups := s.filteredReportGroups(status, targetType)
	sort.SliceStable(groups, func(i, j int) bool {
		return groups[i].LatestReportedAt.After(groups[j].LatestReportedAt)
	})
	return slicePage(groups, limit, offset), nil
}

func (s *MemoryStore) ResolveReportTarget(_ context.Context, targetType string, targetID string) (*ReportTarget, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	target, ok := s.reportTargets[targetKey(targetType, targetID)]
	if !ok {
		return nil, nil
	}
	return &target, nil
}

func (s *MemoryStore) ResolveTargetOwner(_ context.Context, targetType string, targetID string) (*ActorSummary, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	owner, ok := s.targetOwners[reportKey(targetType, targetID)]
	if !ok {
		return nil, nil
	}
	return &owner, nil
}

func (s *MemoryStore) ListReportEntries(_ context.Context, targetType string, targetID string) ([]ReportEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entries := append([]ReportEntry{}, s.reportEntries[reportKey(targetType, targetID)]...)
	sort.SliceStable(entries, func(i, j int) bool {
		return entries[i].CreatedAt.After(entries[j].CreatedAt)
	})
	return entries, nil
}

func (s *MemoryStore) CountAuditLog(_ context.Context, actionType *string, targetType *string) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return int64(len(s.filteredAuditLog(actionType, targetType))), nil
}

func (s *MemoryStore) ListAuditLog(_ context.Context, actionType *string, targetType *string, limit int, offset int) ([]AuditLogEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entries := s.filteredAuditLog(actionType, targetType)
	sort.SliceStable(entries, func(i, j int) bool {
		return entries[i].CreatedAt.After(entries[j].CreatedAt)
	})
	return slicePage(entries, limit, offset), nil
}

func (s *MemoryStore) filteredReportGroups(status *string, targetType *string) []ReportGroup {
	groups := []ReportGroup{}
	for _, group := range s.reportGroups {
		if status != nil && group.Status != *status {
			continue
		}
		if targetType != nil && group.TargetType != *targetType {
			continue
		}
		groups = append(groups, group)
	}
	return groups
}

func (s *MemoryStore) filteredAuditLog(actionType *string, targetType *string) []AuditLogEntry {
	entries := []AuditLogEntry{}
	for _, entry := range s.auditLog {
		if actionType != nil && entry.ActionType != *actionType {
			continue
		}
		if targetType != nil && entry.TargetType != *targetType {
			continue
		}
		entries = append(entries, entry)
	}
	return entries
}

func targetKey(targetType string, targetID string) string {
	return reportKey(targetType, targetID)
}

func reportKey(targetType string, targetID string) string {
	return targetType + ":" + targetID
}

func slicePage[T any](items []T, limit int, offset int) []T {
	if offset >= len(items) {
		return []T{}
	}
	end := offset + limit
	if end > len(items) {
		end = len(items)
	}
	return append([]T{}, items[offset:end]...)
}

func copyStatsData(data StatsData) StatsData {
	data.MostReviewedShows = append([]TopMedia{}, data.MostReviewedShows...)
	data.MostReviewedMovies = append([]TopMedia{}, data.MostReviewedMovies...)
	data.MostFavoritedShows = append([]TopMedia{}, data.MostFavoritedShows...)
	data.MostFavoritedMovies = append([]TopMedia{}, data.MostFavoritedMovies...)
	data.MostPostedMedia = append([]TopMedia{}, data.MostPostedMedia...)
	data.MostActiveUsers = append([]TopUser{}, data.MostActiveUsers...)
	data.HighestReportTargets = append([]TopReportTarget{}, data.HighestReportTargets...)
	return data
}

type adminNotification struct {
	recipientID      string
	notificationType string
	preview          string
}

type adminDeletedTarget struct {
	actorID    string
	targetType string
	targetID   string
	reason     string
}

type adminReportStatusUpdate struct {
	targetType string
	targetID   string
	status     string
}
