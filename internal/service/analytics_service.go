package service

import (
	"context"
	"fmt"
	"strings"

	"golink/internal/domain"
	"golink/internal/domain/entity"
	"golink/internal/domain/repository"
)

const (
	defaultTopLimit = 10
	maxTopLimit     = 50
)

type AnalyticsService struct {
	urls   repository.URLRepository
	clicks repository.ClickRepository
}

func NewAnalyticsService(urls repository.URLRepository, clicks repository.ClickRepository) *AnalyticsService {
	return &AnalyticsService{
		urls:   urls,
		clicks: clicks,
	}
}

func (s *AnalyticsService) GetURLStats(ctx context.Context, userID, urlID string) (*entity.URLStats, error) {
	if err := validateUUID(urlID); err != nil {
		return nil, err
	}

	trimmedID := strings.TrimSpace(urlID)
	u, err := s.urls.FindByID(ctx, trimmedID)
	if err != nil {
		return nil, err
	}
	if err := ensureOwner(u, userID); err != nil {
		return nil, err
	}

	return s.clicks.GetStatsByURLID(ctx, trimmedID)
}

func (s *AnalyticsService) GetURLClicks(ctx context.Context, userID, urlID string, page, limit int) ([]entity.Click, int64, int, int, error) {
	if err := validateUUID(urlID); err != nil {
		return nil, 0, page, limit, err
	}

	if page == 0 {
		page = defaultPage
	}
	if page < 1 {
		return nil, 0, page, limit, fmt.Errorf("%w: page must be >= 1", domain.ErrInvalidQueryParams)
	}
	if limit == 0 {
		limit = defaultLimit
	}
	if limit < 1 || limit > maxLimit {
		return nil, 0, page, limit, fmt.Errorf("%w: limit must be between 1 and %d", domain.ErrInvalidQueryParams, maxLimit)
	}

	trimmedID := strings.TrimSpace(urlID)
	u, err := s.urls.FindByID(ctx, trimmedID)
	if err != nil {
		return nil, 0, page, limit, err
	}
	if err := ensureOwner(u, userID); err != nil {
		return nil, 0, page, limit, err
	}

	clicks, total, err := s.clicks.FindByURLID(ctx, trimmedID, page, limit)
	if err != nil {
		return nil, 0, page, limit, err
	}

	return clicks, total, page, limit, nil
}

func (s *AnalyticsService) GetTopURLs(ctx context.Context, userID string, limit int) ([]entity.URL, error) {
	if err := validateUUID(userID); err != nil {
		return nil, domain.ErrUnauthorized
	}

	if limit == 0 {
		limit = defaultTopLimit
	}
	if limit < 1 || limit > maxTopLimit {
		return nil, fmt.Errorf("%w: limit must be between 1 and %d", domain.ErrInvalidQueryParams, maxTopLimit)
	}

	return s.urls.FindTopByUserID(ctx, strings.TrimSpace(userID), limit)
}
