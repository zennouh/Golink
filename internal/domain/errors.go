package domain

import "errors"

var (
	ErrURLNotFound          = errors.New("url not found")
	ErrInvalidURL           = errors.New("invalid url")
	ErrInvalidURLID         = errors.New("invalid url id")
	ErrShortCodeConflict    = errors.New("short code already exists")
	ErrCodeGenerationFailed = errors.New("failed to generate unique short code")
)
