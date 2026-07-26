package notifications

import "time"

type ActorSummary struct {
	ID        string  `json:"id"`
	Username  string  `json:"username"`
	AvatarURL *string `json:"avatarUrl"`
	Role      string  `json:"role"`
}

type Notification struct {
	ID               string
	RecipientID      string
	NotificationType string
	Actor            *ActorSummary
	PostID           *string
	ReviewID         *string
	CommentID        *string
	Preview          *string
	ReadAt           *time.Time
	CreatedAt        time.Time
}

type NotificationResponse struct {
	ID               string        `json:"id"`
	NotificationType string        `json:"notificationType"`
	Actor            *ActorSummary `json:"actor"`
	PostID           *string       `json:"postId"`
	ReviewID         *string       `json:"reviewId"`
	CommentID        *string       `json:"commentId"`
	Preview          *string       `json:"preview"`
	ReadAt           *string       `json:"readAt"`
	CreatedAt        string        `json:"createdAt"`
}

type UnreadCountResponse struct {
	UnreadCount int64 `json:"unreadCount"`
}

type PageResponse struct {
	Content       []NotificationResponse `json:"content"`
	Page          int                    `json:"page"`
	Size          int                    `json:"size"`
	TotalElements int64                  `json:"totalElements"`
	TotalPages    int                    `json:"totalPages"`
	Last          bool                   `json:"last"`
	UnreadCount   int64                  `json:"unreadCount"`
}
