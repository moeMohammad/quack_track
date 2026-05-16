package announcements

import "time"

type Announcement struct {
	ID            string
	Title         string
	Body          string
	Placements    []string
	Status        string
	StartsAt      *time.Time
	ExpiresAt     *time.Time
	PublishedAt   *time.Time
	UnpublishedAt *time.Time
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

type Request struct {
	Title      string     `json:"title"`
	Body       string     `json:"body"`
	Placements []string   `json:"placements"`
	Status     string     `json:"status"`
	StartsAt   *time.Time `json:"startsAt"`
	ExpiresAt  *time.Time `json:"expiresAt"`
}

type Input struct {
	Title      *string
	Body       *string
	Placements []string
	Status     *string
	StartsAt   *time.Time
	ExpiresAt  *time.Time
}

type Response struct {
	ID            string   `json:"id"`
	Title         string   `json:"title"`
	Body          string   `json:"body"`
	Placements    []string `json:"placements"`
	Status        string   `json:"status"`
	StartsAt      *string  `json:"startsAt"`
	ExpiresAt     *string  `json:"expiresAt"`
	PublishedAt   *string  `json:"publishedAt"`
	UnpublishedAt *string  `json:"unpublishedAt"`
	CreatedAt     *string  `json:"createdAt"`
	UpdatedAt     *string  `json:"updatedAt"`
}
