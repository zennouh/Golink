package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"golink/internal/domain"
	"golink/internal/domain/entity"
	"golink/internal/domain/repository"
)

const maxCodeRetries = 5

type CodeGenerator interface {
	Generate() (string, error)
}

type URLCache interface {
	Get(ctx context.Context, code string) (*entity.URL, bool)
	Set(ctx context.Context, url *entity.URL)
	Delete(ctx context.Context, codes ...string)
}

type CreateURLInput struct {
	OriginalURL string
	CustomCode  *string
	ExpiresAt   *time.Time
}

type UpdateURLInput struct {
	OriginalURL     *string
	CustomCode      *string
	ExpiresAt       *time.Time
	ClearExpiration bool
}

type URLService struct {
	repo      repository.URLRepository
	generator CodeGenerator
	cache     URLCache
}

func NewURLService(repo repository.URLRepository, generator CodeGenerator, cache URLCache) *URLService {
	return &URLService{
		repo:      repo,
		generator: generator,
		cache:     cache,
	}
}

func (s *URLService) Create(ctx context.Context, userID string, input CreateURLInput) (*entity.URL, error) {
	if err := validateUUID(userID); err != nil {
		return nil, domain.ErrUnauthorized
	}

	validURL, err := validateOriginalURL(input.OriginalURL)
	if err != nil {
		return nil, err
	}

	if err := validateExpiration(input.ExpiresAt, time.Now()); err != nil {
		return nil, err
	}

	ownerID := strings.TrimSpace(userID)
	if input.CustomCode != nil && strings.TrimSpace(*input.CustomCode) != "" {
		customCode, err := validateCustomShortCode(*input.CustomCode)
		if err != nil {
			return nil, err
		}

		return s.repo.Create(ctx, &entity.URL{
			UserID:      &ownerID,
			OriginalURL: validURL,
			ShortCode:   customCode,
			ExpiresAt:   input.ExpiresAt,
		})
	}

	for attempt := 0; attempt < maxCodeRetries; attempt++ {
		code, err := s.generator.Generate()
		if err != nil {
			return nil, fmt.Errorf("generate short code: %w", err)
		}

		created, err := s.repo.Create(ctx, &entity.URL{
			UserID:      &ownerID,
			OriginalURL: validURL,
			ShortCode:   code,
			ExpiresAt:   input.ExpiresAt,
		})
		if err == nil {
			return created, nil
		}
		if !errors.Is(err, domain.ErrShortCodeConflict) {
			return nil, err
		}
	}

	return nil, domain.ErrCodeGenerationFailed
}

func (s *URLService) List(ctx context.Context, userID string, filter repository.URLFilter) ([]entity.URL, int64, repository.URLFilter, error) {
	if err := validateUUID(userID); err != nil {
		return nil, 0, filter, domain.ErrUnauthorized
	}

	normalized, err := normalizeURLFilter(filter)
	if err != nil {
		return nil, 0, filter, err
	}

	urls, total, err := s.repo.FindAllByUserID(ctx, strings.TrimSpace(userID), normalized)
	if err != nil {
		return nil, 0, normalized, err
	}

	return urls, total, normalized, nil
}

func (s *URLService) GetByID(ctx context.Context, userID, id string) (*entity.URL, error) {
	if err := validateUUID(id); err != nil {
		return nil, err
	}

	u, err := s.repo.FindByID(ctx, strings.TrimSpace(id))
	if err != nil {
		return nil, err
	}
	if err := ensureOwner(u, userID); err != nil {
		return nil, err
	}

	return u, nil
}

func (s *URLService) Update(ctx context.Context, userID, id string, input UpdateURLInput) (*entity.URL, error) {
	if err := validateUUID(id); err != nil {
		return nil, err
	}

	if input.OriginalURL == nil && input.CustomCode == nil && input.ExpiresAt == nil && !input.ClearExpiration {
		return nil, domain.ErrEmptyUpdate
	}

	u, err := s.repo.FindByID(ctx, strings.TrimSpace(id))
	if err != nil {
		return nil, err
	}
	if err := ensureOwner(u, userID); err != nil {
		return nil, err
	}

	oldCode := u.ShortCode

	if input.OriginalURL != nil {
		validURL, err := validateOriginalURL(*input.OriginalURL)
		if err != nil {
			return nil, err
		}
		u.OriginalURL = validURL
	}

	if input.CustomCode != nil {
		customCode, err := validateCustomShortCode(*input.CustomCode)
		if err != nil {
			return nil, err
		}
		u.ShortCode = customCode
	}

	if input.ClearExpiration {
		u.ExpiresAt = nil
	} else if input.ExpiresAt != nil {
		if err := validateExpiration(input.ExpiresAt, time.Now()); err != nil {
			return nil, err
		}
		u.ExpiresAt = input.ExpiresAt
	}

	updated, err := s.repo.Update(ctx, u)
	if err != nil {
		return nil, err
	}

	if s.cache != nil {
		if oldCode != updated.ShortCode {
			s.cache.Delete(ctx, oldCode, updated.ShortCode)
		} else {
			s.cache.Delete(ctx, oldCode)
		}
	}

	return updated, nil
}

func (s *URLService) ResolveShortCode(ctx context.Context, code string) (*entity.URL, error) {
	trimmed := strings.TrimSpace(code)
	if trimmed == "" {
		return nil, domain.ErrURLNotFound
	}

	if s.cache != nil {
		if cached, ok := s.cache.Get(ctx, trimmed); ok {
			if cached.IsExpired(time.Now()) {
				s.cache.Delete(ctx, trimmed)
				return nil, domain.ErrURLExpired
			}
			return cached, nil
		}
	}

	u, err := s.repo.FindByShortCode(ctx, trimmed)
	if err != nil {
		return nil, err
	}
	if u.IsExpired(time.Now()) {
		return nil, domain.ErrURLExpired
	}

	if s.cache != nil {
		s.cache.Set(ctx, u)
	}

	return u, nil
}

func (s *URLService) Delete(ctx context.Context, userID, id string) error {
	if err := validateUUID(id); err != nil {
		return err
	}

	trimmedID := strings.TrimSpace(id)
	u, err := s.repo.FindByID(ctx, trimmedID)
	if err != nil {
		return err
	}
	if err := ensureOwner(u, userID); err != nil {
		return err
	}

	if err := s.repo.Delete(ctx, trimmedID); err != nil {
		return err
	}

	if s.cache != nil {
		s.cache.Delete(ctx, u.ShortCode)
	}

	return nil
}

func ensureOwner(u *entity.URL, userID string) error {
	if u.UserID == nil || *u.UserID != strings.TrimSpace(userID) {
		return domain.ErrForbidden
	}
	return nil
}
