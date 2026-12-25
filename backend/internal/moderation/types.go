package moderation

import "time"

type ActionRequest struct {
	Reason   *string `json:"reason"`
	WarnUser *bool   `json:"warnUser"`
}

type Target struct {
	ID        string
	UserID    string
	Email     string
	Username  string
	Role      string
	Generated bool
}

type Notification struct {
	RecipientID      string
	NotificationType string
	PostID           *string
	ReviewID         *string
	Preview          string
}

type Warning struct {
	UserID         string
	IssuedBy       string
	SourceType     string
	SourcePostID   *string
	SourceReviewID *string
	Reason         string
}

type Restriction struct {
	UserID  string
	ActorID string
	Reason  string
	Until   time.Time
}
