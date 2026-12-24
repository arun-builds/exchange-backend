// Package api wires the HTTP layer: routing, middleware, handlers, and server
// lifecycle.
package api

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"exchange/internal/api/handlers"
	"exchange/internal/api/routes"
	"exchange/internal/config"
	"exchange/internal/database"
	"exchange/internal/redis"
)

// Server wires configuration, dependencies, routing, and HTTP lifecycle.
type Server struct {
	cfg    *config.Config
	router *gin.Engine

	httpServer *http.Server
}

// New builds a Server and registers all routes.
func New(cfg *config.Config, db *database.DB, redisClient *redis.RedisClient) *Server {
	if cfg.AppEnv == "production" {
		gin.SetMode(gin.ReleaseMode)
	}

	router := gin.New()
	router.Use(gin.Logger(), recordHTTPMetrics, gin.Recovery(), corsMiddleware())
	router.GET("/metrics", gin.WrapH(promhttp.Handler()))
	routes.Register(router, handlers.New(cfg, db, redisClient))

	return &Server{
		cfg:    cfg,
		router: router,
		httpServer: &http.Server{
			Addr:         ":" + cfg.AppPort,
			Handler:      router,
			ReadTimeout:  10 * time.Second,
			WriteTimeout: 10 * time.Second,
			IdleTimeout:  60 * time.Second,
		},
	}
}

// Router exposes the gin engine (useful for tests and extensions).
func (s *Server) Router() *gin.Engine {
	return s.router
}

// Run starts the HTTP server and blocks until a shutdown signal or server
// error occurs, then shuts down gracefully.
func (s *Server) Run() {
	serverErrors := make(chan error, 1)

	go func() {
		log.Printf("[api] listening on :%s", s.cfg.AppPort)
		serverErrors <- s.httpServer.ListenAndServe()
	}()

	shutdown := make(chan os.Signal, 1)
	signal.Notify(shutdown, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(shutdown)

	select {
	case err := <-serverErrors:
		if !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("[api] server error: %v", err)
		}
	case sig := <-shutdown:
		log.Printf("[api] shutdown signal %v received", sig)

		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		if err := s.httpServer.Shutdown(shutdownCtx); err != nil {
			log.Printf("[api] graceful shutdown failed: %v", err)
			_ = s.httpServer.Close()
		}
	}

	log.Println("[api] stopped")
}
