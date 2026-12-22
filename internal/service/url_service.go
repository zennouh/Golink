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

func (s *URLService) Create(ctx context.Context, originalURL string) (*entity.URL, error) {
	validURL, err := validateOriginalURL(originalURL)
	if err != nil {
		return nil, err
	}

	for attempt := 0; attempt < maxCodeRetries; attempt++ {
		code, err := s.generator.Generate()
		if err != nil {
			return nil, fmt.Errorf("generate short code: %w", err)
		}

		created, err := s.repo.Create(ctx, &entity.URL{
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

func (s *URLService) List(ctx context.Context) ([]entity.URL, error) {
	return s.repo.FindAll(ctx)
}

func (s *URLService) GetByID(ctx context.Context, id string) (*entity.URL, error) {
	if err := validateUUID(id); err != nil {
		return nil, err
	}
	return s.repo.FindByID(ctx, strings.TrimSpace(id))
}

func (s *URLService) ResolveShortCode(ctx context.Context, code string) (*entity.URL, error) {
	trimmed := strings.TrimSpace(code)
	if trimmed == "" {
		return nil, domain.ErrURLNotFound
	}
	return s.repo.FindByShortCode(ctx, trimmed)
}

func (s *URLService) Delete(ctx context.Context, id string) error {
	if err := validateUUID(id); err != nil {
		return err
	}
	return s.repo.Delete(ctx, strings.TrimSpace(id))
}
