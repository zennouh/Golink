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

func (u *URL) IsExpired(now time.Time) bool {
	return u.ExpiresAt != nil && !u.ExpiresAt.After(now)
}
