package dto

import (
	"time"

	"golink/internal/domain/entity"
)

type CreateURLRequest struct {
	OriginalURL string `json:"original_url" binding:"required"`
}

type URLResponse struct {
	ID          string     `json:"id"`
	UserID      *string    `json:"user_id,omitempty"`
	OriginalURL string     `json:"original_url"`
	ShortCode   string     `json:"short_code"`
	ShortURL    string     `json:"short_url"`
	ClickCount  int64      `json:"click_count"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	ExpiresAt   *time.Time `json:"expires_at,omitempty"`
}

func NewURLResponse(u *entity.URL, baseURL string) URLResponse {
	return URLResponse{
		ID:          u.ID,
		UserID:      u.UserID,
		OriginalURL: u.OriginalURL,
		ShortCode:   u.ShortCode,
		ShortURL:    baseURL + "/" + u.ShortCode,
		ClickCount:  u.ClickCount,
		CreatedAt:   u.CreatedAt,
		UpdatedAt:   u.UpdatedAt,
		ExpiresAt:   u.ExpiresAt,
	}
}

func NewURLListResponse(urls []entity.URL, baseURL string) []URLResponse {
	res := make([]URLResponse, len(urls))
	for i := range urls {
		res[i] = NewURLResponse(&urls[i], baseURL)
	}
	return res
}
