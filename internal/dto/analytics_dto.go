package dto

import (
	"math"
	"time"

	"golink/internal/domain/entity"
)

type ClickResponse struct {
	ID        string    `json:"id"`
	URLID     string    `json:"url_id"`
	ClickedAt time.Time `json:"clicked_at"`
}

type PaginatedClicksResponse struct {
	Items      []ClickResponse `json:"items"`
	Pagination PaginationMeta  `json:"pagination"`
}

type StatPointResponse struct {
	Period string `json:"period"`
	Count  int64  `json:"count"`
}

type URLStatsResponse struct {
	URLID       string              `json:"url_id"`
	TotalClicks int64               `json:"total_clicks"`
	Daily       []StatPointResponse `json:"daily"`
	Weekly      []StatPointResponse `json:"weekly"`
	Monthly     []StatPointResponse `json:"monthly"`
}

func NewPaginatedClicksResponse(clicks []entity.Click, page, limit int, total int64) PaginatedClicksResponse {
	items := make([]ClickResponse, len(clicks))
	for i := range clicks {
		items[i] = ClickResponse{
			ID:        clicks[i].ID,
			URLID:     clicks[i].URLID,
			ClickedAt: clicks[i].ClickedAt,
		}
	}

	totalPages := 0
	if limit > 0 && total > 0 {
		totalPages = int(math.Ceil(float64(total) / float64(limit)))
	}

	return PaginatedClicksResponse{
		Items: items,
		Pagination: PaginationMeta{
			Page:       page,
			Limit:      limit,
			Total:      total,
			TotalPages: totalPages,
		},
	}
}

func NewURLStatsResponse(stats *entity.URLStats) URLStatsResponse {
	return URLStatsResponse{
		URLID:       stats.URLID,
		TotalClicks: stats.TotalClicks,
		Daily:       mapStatPoints(stats.Daily),
		Weekly:      mapStatPoints(stats.Weekly),
		Monthly:     mapStatPoints(stats.Monthly),
	}
}

func mapStatPoints(points []entity.TimeBucketStat) []StatPointResponse {
	res := make([]StatPointResponse, len(points))
	for i := range points {
		res[i] = StatPointResponse{
			Period: points[i].Period.UTC().Format("2006-01-02"),
			Count:  points[i].Count,
		}
	}
	return res
}
