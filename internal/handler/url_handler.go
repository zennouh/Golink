package handler

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"golink/internal/domain"
	"golink/internal/domain/entity"
	"golink/internal/dto"
	"golink/internal/middleware"

	"github.com/gin-gonic/gin"
)

type URLService interface {
	Create(ctx context.Context, userID, originalURL string) (*entity.URL, error)
	List(ctx context.Context, userID string) ([]entity.URL, error)
	GetByID(ctx context.Context, userID, id string) (*entity.URL, error)
	ResolveShortCode(ctx context.Context, code string) (*entity.URL, error)
	Delete(ctx context.Context, userID, id string) error
}

type URLHandler struct {
	service URLService
	baseURL string
	logger  *slog.Logger
}

func NewURLHandler(service URLService, baseURL string, logger *slog.Logger) *URLHandler {
	return &URLHandler{
		service: service,
		baseURL: baseURL,
		logger:  logger,
	}
}

func (h *URLHandler) Create(c *gin.Context) {
	userID, ok := requireUserID(c)
	if !ok {
		return
	}

	var req dto.CreateURLRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, dto.ErrorResponse("original_url is required"))
		return
	}

	created, err := h.service.Create(c.Request.Context(), userID, req.OriginalURL)
	if err != nil {
		h.handleError(c, err)
		return
	}

	c.JSON(http.StatusCreated, dto.SuccessResponse("url created", dto.NewURLResponse(created, h.baseURL)))
}

func (h *URLHandler) List(c *gin.Context) {
	userID, ok := requireUserID(c)
	if !ok {
		return
	}

	urls, err := h.service.List(c.Request.Context(), userID)
	if err != nil {
		h.handleError(c, err)
		return
	}

	c.JSON(http.StatusOK, dto.SuccessResponse("urls retrieved", dto.NewURLListResponse(urls, h.baseURL)))
}

func (h *URLHandler) GetByID(c *gin.Context) {
	userID, ok := requireUserID(c)
	if !ok {
		return
	}

	u, err := h.service.GetByID(c.Request.Context(), userID, c.Param("id"))
	if err != nil {
		h.handleError(c, err)
		return
	}

	c.JSON(http.StatusOK, dto.SuccessResponse("url retrieved", dto.NewURLResponse(u, h.baseURL)))
}

func (h *URLHandler) Delete(c *gin.Context) {
	userID, ok := requireUserID(c)
	if !ok {
		return
	}

	if err := h.service.Delete(c.Request.Context(), userID, c.Param("id")); err != nil {
		h.handleError(c, err)
		return
	}

	c.JSON(http.StatusOK, dto.SuccessResponse("url deleted", nil))
}

func (h *URLHandler) Redirect(c *gin.Context) {
	u, err := h.service.ResolveShortCode(c.Request.Context(), c.Param("code"))
	if err != nil {
		h.handleError(c, err)
		return
	}

	c.Redirect(http.StatusFound, u.OriginalURL)
}

func requireUserID(c *gin.Context) (string, bool) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, dto.ErrorResponse("unauthorized"))
		return "", false
	}
	return userID, true
}

func (h *URLHandler) handleError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, domain.ErrInvalidURL), errors.Is(err, domain.ErrInvalidURLID):
		c.JSON(http.StatusBadRequest, dto.ErrorResponse(err.Error()))
	case errors.Is(err, domain.ErrUnauthorized):
		c.JSON(http.StatusUnauthorized, dto.ErrorResponse(err.Error()))
	case errors.Is(err, domain.ErrForbidden):
		c.JSON(http.StatusForbidden, dto.ErrorResponse(err.Error()))
	case errors.Is(err, domain.ErrURLNotFound):
		c.JSON(http.StatusNotFound, dto.ErrorResponse(err.Error()))
	case errors.Is(err, domain.ErrShortCodeConflict):
		c.JSON(http.StatusConflict, dto.ErrorResponse(err.Error()))
	default:
		h.logger.Error("unexpected error in url handler", "error", err, "path", c.Request.URL.Path)
		c.JSON(http.StatusInternalServerError, dto.ErrorResponse("internal server error"))
	}
}
