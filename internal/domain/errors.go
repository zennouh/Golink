package domain

import "errors"

var (
	ErrURLNotFound          = errors.New("url not found")
	ErrInvalidURL           = errors.New("invalid url")
	ErrInvalidURLID         = errors.New("invalid url id")
	ErrShortCodeConflict    = errors.New("short code already exists")
	ErrCodeGenerationFailed = errors.New("failed to generate unique short code")

	ErrUserNotFound       = errors.New("user not found")
	ErrEmailAlreadyExists = errors.New("email already registered")
	ErrInvalidCredentials = errors.New("invalid email or password")
	ErrInvalidEmail       = errors.New("invalid email address")
	ErrWeakPassword       = errors.New("invalid password")
	ErrUnauthorized       = errors.New("unauthorized")
	ErrForbidden          = errors.New("forbidden")
)
