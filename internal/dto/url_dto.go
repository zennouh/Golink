package dto

import (
	"math"
	"time"

	"golink/internal/domain/entity"
)

type CreateURLRequest struct {
	OriginalURL string     `json:"original_url" binding:"required"`
	CustomCode  *string    `json:"custom_code"`
	ExpiresAt   *time.Time `json:"expires_at"`
}

type UpdateURLRequest struct {
	OriginalURL     *string    `json:"original_url"`
	CustomCode      *string    `json:"custom_code"`
	ExpiresAt       *time.Time `json:"expires_at"`
	ClearExpiration bool       `json:"clear_expiration"`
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

type PaginationMeta struct {
	Page       int   `json:"page"`
	Limit      int   `json:"limit"`
	Total      int64 `json:"total"`
	TotalPages int   `json:"total_pages"`
}

type PaginatedURLsResponse struct {
	Items      []URLResponse  `json:"items"`
	Pagination PaginationMeta `json:"pagination"`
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

func NewPaginatedURLsResponse(urls []entity.URL, baseURL string, page, limit int, total int64) PaginatedURLsResponse {
	totalPages := 0
	if limit > 0 && total > 0 {
		totalPages = int(math.Ceil(float64(total) / float64(limit)))
	}

	return PaginatedURLsResponse{
		Items: NewURLListResponse(urls, baseURL),
		Pagination: PaginationMeta{
			Page:       page,
			Limit:      limit,
			Total:      total,
			TotalPages: totalPages,
		},
	}
}
