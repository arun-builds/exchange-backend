// Package handlers implements the HTTP handlers for the exchange API.
package handlers

import (
	"exchange/internal/config"
	"exchange/internal/database"
	"exchange/internal/engineclient"
	"exchange/internal/redis"
)

// Handler holds the dependencies shared by all HTTP handlers.
type Handler struct {
	Cfg    *config.Config
	DB     *database.DB
	Redis  *redis.RedisClient
	Engine *engineclient.Manager
}

// New creates a Handler with the given dependencies.
func New(cfg *config.Config, db *database.DB, redisClient *redis.RedisClient) *Handler {
	handler := &Handler{
		Cfg:   cfg,
		DB:    db,
		Redis: redisClient,
	}
	if redisClient != nil && redisClient.Client != nil {
		handler.Engine = engineclient.New(redisClient.Client)
	}
	return handler
}
