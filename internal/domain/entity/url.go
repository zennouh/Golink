package entity

import "time"

type URL struct {
	ID          string
	UserID      *string
	OriginalURL string
	ShortCode   string
	ClickCount  int64
	CreatedAt   time.Time
	UpdatedAt   time.Time
	ExpiresAt   *time.Time
}
