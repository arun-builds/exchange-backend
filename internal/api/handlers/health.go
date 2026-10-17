package handlers

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

// HandleHealth reports service health including DB and Redis connectivity.
func (h *Handler) HandleHealth(c *gin.Context) {
	status := "ok"
	dbStatus := "disconnected"
	redisStatus := "disconnected"

	if h.DB != nil && h.DB.Pool != nil {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()
		if err := h.DB.Pool.Ping(ctx); err == nil {
			dbStatus = "connected"
		} else {
			dbStatus = fmt.Sprintf("error: %v", err)
			status = "degraded"
		}
	}

	if h.Redis != nil {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()
		if err := h.Redis.Ping(ctx); err == nil {
			redisStatus = "connected"
		} else {
			redisStatus = fmt.Sprintf("error: %v", err)
			status = "degraded"
		}
	}

	WriteJSON(c, http.StatusOK, gin.H{
		"status":      status,
		"database":    dbStatus,
		"redis":       redisStatus,
		"environment": h.Cfg.AppEnv,
		"timestamp":   time.Now().UTC(),
	})
}
