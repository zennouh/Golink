package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"golink/internal/domain"
	"golink/internal/domain/entity"
	"golink/internal/domain/repository"
)

const maxCodeRetries = 5

type CodeGenerator interface {
	Generate() (string, error)
}

type URLService struct {
	repo      repository.URLRepository
	generator CodeGenerator
}

func NewURLService(repo repository.URLRepository, generator CodeGenerator) *URLService {
	return &URLService{
		repo:      repo,
		generator: generator,
	}
}

func (s *URLService) Create(ctx context.Context, userID, originalURL string) (*entity.URL, error) {
	if err := validateUUID(userID); err != nil {
		return nil, domain.ErrUnauthorized
	}

	validURL, err := validateOriginalURL(originalURL)
	if err != nil {
		return nil, err
	}

	ownerID := strings.TrimSpace(userID)
	for attempt := 0; attempt < maxCodeRetries; attempt++ {
		code, err := s.generator.Generate()
		if err != nil {
			return nil, fmt.Errorf("generate short code: %w", err)
		}

		created, err := s.repo.Create(ctx, &entity.URL{
			UserID:      &ownerID,
			OriginalURL: validURL,
			ShortCode:   code,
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

func (s *URLService) List(ctx context.Context, userID string) ([]entity.URL, error) {
	if err := validateUUID(userID); err != nil {
		return nil, domain.ErrUnauthorized
	}
	return s.repo.FindAllByUserID(ctx, strings.TrimSpace(userID))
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

func (s *URLService) ResolveShortCode(ctx context.Context, code string) (*entity.URL, error) {
	trimmed := strings.TrimSpace(code)
	if trimmed == "" {
		return nil, domain.ErrURLNotFound
	}
	return s.repo.FindByShortCode(ctx, trimmed)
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

	return s.repo.Delete(ctx, trimmedID)
}

func ensureOwner(u *entity.URL, userID string) error {
	if u.UserID == nil || *u.UserID != strings.TrimSpace(userID) {
		return domain.ErrForbidden
	}
	return nil
}
