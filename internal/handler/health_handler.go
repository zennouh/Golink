package handler

import (
	"net/http"
	"time"

	"golink/internal/dto"

	"github.com/gin-gonic/gin"
)

type HealthHandler struct {
	env       string
	startedAt time.Time
}

type HealthResponse struct {
	Status      string `json:"status"`
	Environment string `json:"environment"`
	Uptime      string `json:"uptime"`
}

func NewHealthHandler(env string) *HealthHandler {
	return &HealthHandler{
		env:       env,
		startedAt: time.Now(),
	}
}

func (h *HealthHandler) Check(c *gin.Context) {
	data := HealthResponse{
		Status:      "ok",
		Environment: h.env,
		Uptime:      time.Since(h.startedAt).Round(time.Second).String(),
	}

	c.JSON(http.StatusOK, dto.SuccessResponse("service is healthy", data))
}
