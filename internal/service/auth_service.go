package service

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"

	"golink/internal/domain"
	"golink/internal/domain/entity"
	"golink/internal/domain/repository"
)

const (
	minPasswordLength = 8
	maxPasswordBytes  = 72
)

type PasswordHasher interface {
	Hash(password string) (string, error)
	Compare(hash, password string) error
}

type TokenManager interface {
	Generate(userID, email string) (string, error)
}

type AuthService struct {
	users  repository.UserRepository
	hasher PasswordHasher
	tokens TokenManager
}

func NewAuthService(users repository.UserRepository, hasher PasswordHasher, tokens TokenManager) *AuthService {
	return &AuthService{
		users:  users,
		hasher: hasher,
		tokens: tokens,
	}
}

func (s *AuthService) Register(ctx context.Context, email, password string) (*entity.User, string, error) {
	normalizedEmail, err := validateEmail(email)
	if err != nil {
		return nil, "", err
	}
	if err := validatePassword(password); err != nil {
		return nil, "", err
	}

	hash, err := s.hasher.Hash(password)
	if err != nil {
		return nil, "", err
	}

	created, err := s.users.Create(ctx, &entity.User{
		Email:        normalizedEmail,
		PasswordHash: hash,
	})
	if err != nil {
		return nil, "", err
	}

	token, err := s.tokens.Generate(created.ID, created.Email)
	if err != nil {
		return nil, "", err
	}

	return created, token, nil
}

func (s *AuthService) Login(ctx context.Context, email, password string) (*entity.User, string, error) {
	normalizedEmail, err := validateEmail(email)
	if err != nil {
		return nil, "", domain.ErrInvalidCredentials
	}

	user, err := s.users.FindByEmail(ctx, normalizedEmail)
	if err != nil {
		if errors.Is(err, domain.ErrUserNotFound) {
			return nil, "", domain.ErrInvalidCredentials
		}
		return nil, "", err
	}

	if err := s.hasher.Compare(user.PasswordHash, password); err != nil {
		return nil, "", domain.ErrInvalidCredentials
	}

	token, err := s.tokens.Generate(user.ID, user.Email)
	if err != nil {
		return nil, "", err
	}

	return user, token, nil
}

func validateEmail(raw string) (string, error) {
	normalized := strings.ToLower(strings.TrimSpace(raw))
	if normalized == "" {
		return "", fmt.Errorf("%w: email cannot be empty", domain.ErrInvalidEmail)
	}

	addr, err := mail.ParseAddress(normalized)
	if err != nil || addr.Address != normalized {
		return "", domain.ErrInvalidEmail
	}

	return normalized, nil
}

func validatePassword(password string) error {
	if len(password) < minPasswordLength {
		return fmt.Errorf("%w: password must be at least %d characters", domain.ErrWeakPassword, minPasswordLength)
	}
	if len(password) > maxPasswordBytes {
		return fmt.Errorf("%w: password must not exceed %d bytes", domain.ErrWeakPassword, maxPasswordBytes)
	}
	return nil
}
