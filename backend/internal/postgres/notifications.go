package postgres

import (
	"context"
	"quacktrack/backend/internal/notifications"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

func (s *Store) NotificationCounts(ctx context.Context, viewerID string) (int64, int64, error) {
	var total int64
	var unread int64
	err := s.pool.QueryRow(ctx, `
		select
			count(*)::bigint,
			count(*) filter (where read_at is null)::bigint
		from public.notifications
		where recipient_id = $1::uuid
	`, viewerID).Scan(&total, &unread)
	return total, unread, err
}

func (s *Store) CountNotifications(ctx context.Context, viewerID string) (int64, error) {
	var count int64
	err := s.pool.QueryRow(ctx, `
		select count(*)
		from public.notifications
		where recipient_id = $1::uuid
	`, viewerID).Scan(&count)
	return count, err
}

func (s *Store) CountUnreadNotifications(ctx context.Context, viewerID string) (int64, error) {
	var count int64
	err := s.pool.QueryRow(ctx, `
		select count(*)
		from public.notifications
		where recipient_id = $1::uuid
			and read_at is null
	`, viewerID).Scan(&count)
	return count, err
}

func (s *Store) ListNotifications(ctx context.Context, viewerID string, limit int, offset int) ([]notifications.Notification, error) {
	rows, err := s.pool.Query(ctx, `
		select
			n.id::text, n.recipient_id::text, n.notification_type::text,
			n.post_id::text, n.review_id::text, n.comment_id::text,
			n.preview, n.read_at, n.created_at,
			u.id::text as actor_id, u.username as actor_username,
			u.avatar_url as actor_avatar_url, u.role::text as actor_role
		from public.notifications n
		left join public.users u on u.id = n.actor_id
		where n.recipient_id = $1::uuid
		order by n.created_at desc, n.id desc
		limit $2 offset $3
	`, viewerID, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []notifications.Notification{}
	for rows.Next() {
		notification, err := scanNotification(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, notification)
	}
	return items, rows.Err()
}

func (s *Store) MarkNotificationRead(ctx context.Context, viewerID string, notificationID string, now time.Time) (bool, error) {
	tag, err := s.pool.Exec(ctx, `
		update public.notifications
		set read_at = coalesce(read_at, $3)
		where id = $1::uuid
			and recipient_id = $2::uuid
	`, notificationID, viewerID, now)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func (s *Store) MarkAllNotificationsRead(ctx context.Context, viewerID string, now time.Time) error {
	_, err := s.pool.Exec(ctx, `
		update public.notifications
		set read_at = coalesce(read_at, $2)
		where recipient_id = $1::uuid
			and read_at is null
	`, viewerID, now)
	return err
}

func scanNotification(row rowScanner) (notifications.Notification, error) {
	var notification notifications.Notification
	var readAt pgtype.Timestamptz
	var createdAt pgtype.Timestamptz
	var actorID *string
	var actorUsername *string
	var actorAvatarURL *string
	var actorRole *string
	if err := row.Scan(
		&notification.ID,
		&notification.RecipientID,
		&notification.NotificationType,
		&notification.PostID,
		&notification.ReviewID,
		&notification.CommentID,
		&notification.Preview,
		&readAt,
		&createdAt,
		&actorID,
		&actorUsername,
		&actorAvatarURL,
		&actorRole,
	); err != nil {
		return notifications.Notification{}, err
	}
	notification.ReadAt = timePointer(readAt)
	if createdAt.Valid {
		notification.CreatedAt = createdAt.Time
	}
	if actorID != nil {
		username := ""
		if actorUsername != nil {
			username = *actorUsername
		}
		role := "user"
		if actorRole != nil && strings.TrimSpace(*actorRole) != "" {
			role = *actorRole
		}
		notification.Actor = &notifications.ActorSummary{
			ID:        *actorID,
			Username:  username,
			AvatarURL: actorAvatarURL,
			Role:      role,
		}
	}
	return notification, nil
}
