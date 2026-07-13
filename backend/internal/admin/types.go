package admin

import "time"

type PagedResponse[T any] struct {
	Content       []T   `json:"content"`
	Page          int   `json:"page"`
	Size          int   `json:"size"`
	TotalElements int64 `json:"totalElements"`
	TotalPages    int   `json:"totalPages"`
	Last          bool  `json:"last"`
}

type ActorSummary struct {
	ID        string  `json:"id"`
	Username  string  `json:"username"`
	AvatarURL *string `json:"avatarUrl"`
	Role      string  `json:"role"`
}

type MediaSummary struct {
	MediaType    string  `json:"mediaType"`
	TMDBID       int64   `json:"tmdbId"`
	Title        string  `json:"title"`
	PosterPath   *string `json:"posterPath"`
	MediaVariant string  `json:"mediaVariant"`
	ParentTitle  *string `json:"parentTitle"`
}

type ReportGroup struct {
	TargetType       string
	TargetID         string
	Status           string
	ReportCount      int64
	FirstReportedAt  time.Time
	LatestReportedAt time.Time
	TargetPreview    *string
}

type ReportTarget struct {
	TargetType       string
	TargetID         string
	Title            string
	Body             *string
	Status           string
	URL              *string
	Author           *ActorSummary
	Media            *MediaSummary
	ReviewTargetType *string
	SeasonNumber     *int
	EpisodeNumber    *int
	CreatedAt        time.Time
	DeletedAt        *time.Time
}

type ReportEntry struct {
	TargetType string
	TargetID   string
	ID         string
	Reporter   ActorSummary
	Reason     string
	Status     string
	CreatedAt  time.Time
}

type ReportGroupResponse struct {
	TargetType       string                `json:"targetType"`
	TargetID         string                `json:"targetId"`
	Status           string                `json:"status"`
	ReportCount      int64                 `json:"reportCount"`
	FirstReportedAt  string                `json:"firstReportedAt"`
	LatestReportedAt string                `json:"latestReportedAt"`
	TargetPreview    *string               `json:"targetPreview"`
	Target           *ReportTargetResponse `json:"target"`
	TargetOwner      *ActorSummary         `json:"targetOwner"`
	Reports          []ReportEntryResponse `json:"reports"`
}

type ReportTargetResponse struct {
	TargetType       string        `json:"targetType"`
	TargetID         string        `json:"targetId"`
	Title            string        `json:"title"`
	Body             *string       `json:"body"`
	Status           string        `json:"status"`
	URL              *string       `json:"url"`
	Author           *ActorSummary `json:"author"`
	Media            *MediaSummary `json:"media"`
	ReviewTargetType *string       `json:"reviewTargetType"`
	SeasonNumber     *int          `json:"seasonNumber"`
	EpisodeNumber    *int          `json:"episodeNumber"`
	CreatedAt        string        `json:"createdAt"`
	DeletedAt        *string       `json:"deletedAt"`
}

type ReportEntryResponse struct {
	ID        string       `json:"id"`
	Reporter  ActorSummary `json:"reporter"`
	Reason    string       `json:"reason"`
	Status    string       `json:"status"`
	CreatedAt string       `json:"createdAt"`
}

type AuditLogEntry struct {
	ID            string
	ActorID       *string
	ActorUsername *string
	ActorRole     string
	ActionType    string
	TargetType    string
	TargetID      *string
	Reason        *string
	Metadata      map[string]any
	IPAddress     *string
	UserAgent     *string
	CreatedAt     time.Time
}

type AuditLogResponse struct {
	ID            string         `json:"id"`
	ActorID       *string        `json:"actorId"`
	ActorUsername *string        `json:"actorUsername"`
	ActorRole     string         `json:"actorRole"`
	ActionType    string         `json:"actionType"`
	TargetType    string         `json:"targetType"`
	TargetID      *string        `json:"targetId"`
	Reason        *string        `json:"reason"`
	Metadata      map[string]any `json:"metadata"`
	IPAddress     *string        `json:"ipAddress"`
	UserAgent     *string        `json:"userAgent"`
	CreatedAt     string         `json:"createdAt"`
}

type StatsWindow struct {
	Period   string
	Interval string
}

type StatsData struct {
	Counts               MetricCounts
	MostReviewedShows    []TopMedia
	MostReviewedMovies   []TopMedia
	MostFavoritedShows   []TopMedia
	MostFavoritedMovies  []TopMedia
	MostPostedMedia      []TopMedia
	MostActiveUsers      []TopUser
	HighestReportTargets []TopReportTarget
	Moderation           ModerationSummary
}

type StatsResponse struct {
	Period               string            `json:"period"`
	Counts               MetricCounts      `json:"counts"`
	MostReviewedShows    []TopMedia        `json:"mostReviewedShows"`
	MostReviewedMovies   []TopMedia        `json:"mostReviewedMovies"`
	MostFavoritedShows   []TopMedia        `json:"mostFavoritedShows"`
	MostFavoritedMovies  []TopMedia        `json:"mostFavoritedMovies"`
	MostPostedMedia      []TopMedia        `json:"mostPostedMedia"`
	MostActiveUsers      []TopUser         `json:"mostActiveUsers"`
	HighestReportTargets []TopReportTarget `json:"highestReportTargets"`
	Moderation           ModerationSummary `json:"moderation"`
}

type MetricCounts struct {
	Users          int64 `json:"users"`
	ActiveUsers    int64 `json:"activeUsers"`
	SuspendedUsers int64 `json:"suspendedUsers"`
	BannedUsers    int64 `json:"bannedUsers"`
	VerifiedUsers  int64 `json:"verifiedUsers"`
	Posts          int64 `json:"posts"`
	Reviews        int64 `json:"reviews"`
	Comments       int64 `json:"comments"`
	Reports        int64 `json:"reports"`
	LibraryEntries int64 `json:"libraryEntries"`
	Favorites      int64 `json:"favorites"`
	Collections    int64 `json:"collections"`
	ActiveSessions int64 `json:"activeSessions"`
	Announcements  int64 `json:"announcements"`
}

type ModerationSummary struct {
	OpenReports              int64 `json:"openReports"`
	ActionedReports          int64 `json:"actionedReports"`
	DismissedReports         int64 `json:"dismissedReports"`
	Warnings                 int64 `json:"warnings"`
	Suspensions              int64 `json:"suspensions"`
	Bans                     int64 `json:"bans"`
	Unbans                   int64 `json:"unbans"`
	BannedAccountsPastAppeal int64 `json:"bannedAccountsPastAppeal"`
}

type TopMedia struct {
	MediaType  string  `json:"mediaType"`
	TMDBID     int64   `json:"tmdbId"`
	Title      string  `json:"title"`
	PosterPath *string `json:"posterPath"`
	Count      int64   `json:"count"`
}

type TopUser struct {
	ID        string  `json:"id"`
	Username  string  `json:"username"`
	Role      string  `json:"role"`
	AvatarURL *string `json:"avatarUrl"`
	Count     int64   `json:"count"`
}

type TopReportTarget struct {
	TargetType  string  `json:"targetType"`
	TargetID    string  `json:"targetId"`
	ReportCount int64   `json:"reportCount"`
	Preview     *string `json:"preview"`
}

type UserDetail struct {
	ID                 string
	Username           string
	Email              string
	Role               string
	AccountStatus      string
	EmailVerified      bool
	CreatedAt          time.Time
	SuspendedUntil     *time.Time
	BanDeleteAfter     *time.Time
	ModerationReason   *string
	WarningCount       int64
	ActiveSessionCount int64
}

type UserDetailResponse struct {
	ID                 string  `json:"id"`
	Username           string  `json:"username"`
	Email              string  `json:"email"`
	Role               string  `json:"role"`
	AccountStatus      string  `json:"accountStatus"`
	EmailVerified      bool    `json:"emailVerified"`
	CreatedAt          string  `json:"createdAt"`
	SuspendedUntil     *string `json:"suspendedUntil"`
	BanDeleteAfter     *string `json:"banDeleteAfter"`
	ModerationReason   *string `json:"moderationReason"`
	WarningCount       int64   `json:"warningCount"`
	ActiveSessionCount int64   `json:"activeSessionCount"`
}

type RecommendationNeighborsRefreshResponse struct {
	NeighborCount int    `json:"neighborCount"`
	RefreshedAt   string `json:"refreshedAt"`
}

type TargetUser struct {
	ID            string
	Email         string
	Username      string
	Role          string
	AccountStatus string
}

type UserActionRequest struct {
	Reason         string     `json:"reason"`
	SuspendedUntil *time.Time `json:"suspendedUntil"`
}

type RoleChangeRequest struct {
	Role   string `json:"role"`
	Reason string `json:"reason"`
}

type ReportGroupActionRequest struct {
	TargetType     string     `json:"targetType"`
	TargetID       string     `json:"targetId"`
	Action         string     `json:"action"`
	Reason         string     `json:"reason"`
	SuspendedUntil *time.Time `json:"suspendedUntil"`
}

type ModerationWarning struct {
	UserID     string
	ActorID    string
	SourceType string
	Reason     string
}

type UserRestriction struct {
	UserID  string
	ActorID string
	Reason  string
	Until   time.Time
}

type AuditEvent struct {
	ActorID    string
	ActorRole  string
	ActionType string
	TargetType string
	TargetID   string
	Reason     string
	Metadata   map[string]string
}
