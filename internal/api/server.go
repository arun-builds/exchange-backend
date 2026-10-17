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

	"exchange/internal/api/handlers"
	"exchange/internal/api/routes"
	"exchange/internal/config"
	"exchange/internal/database"
	"exchange/internal/redis"
)

// Server wires config, dependencies, routing, and HTTP lifecycle together.
type Server struct {
	cfg   *config.Config
	db    *database.DB
	redis *redis.RedisClient

	handler    *handlers.Handler
	router     *gin.Engine
	httpServer *http.Server
}

// New builds a Server and registers all routes on a gin engine.
func New(cfg *config.Config, db *database.DB, redisClient *redis.RedisClient) *Server {
	if cfg.AppEnv == "production" {
		gin.SetMode(gin.ReleaseMode)
	}

	router := gin.New()
	router.Use(gin.Logger(), gin.Recovery(), corsMiddleware())

	h := handlers.New(cfg, db, redisClient)
	routes.Register(router, h)

	return &Server{
		cfg:     cfg,
		db:      db,
		redis:   redisClient,
		handler: h,
		router:  router,
		httpServer: &http.Server{
			Addr:         ":" + cfg.AppPort,
			Handler:      router,
			ReadTimeout:  10 * time.Second,
			WriteTimeout: 10 * time.Second,
			IdleTimeout:  60 * time.Second,
		},
	}
}

// corsMiddleware is permissive CORS (all origins).
func corsMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Writer.Header().Set("Access-Control-Allow-Origin", "*")
		c.Writer.Header().Set("Access-Control-Allow-Methods", "GET, POST, DELETE, OPTIONS")
		c.Writer.Header().Set("Access-Control-Allow-Headers", "Origin, Content-Type, Authorization")
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

// Handler exposes the underlying http.Handler (useful for tests).
func (s *Server) Handler() http.Handler {
	return s.router
}

// Router exposes the gin engine (useful for tests and extensions).
func (s *Server) Router() *gin.Engine {
	return s.router
}

// Run starts the HTTP server and blocks until a shutdown signal
// or server error occurs, then shuts down gracefully.
func (s *Server) Run() {
	serverErrors := make(chan error, 1)

	go func() {
		log.Printf("Exchange API server listening on :%s", s.cfg.AppPort)
		serverErrors <- s.httpServer.ListenAndServe()
	}()

	shutdown := make(chan os.Signal, 1)
	signal.Notify(shutdown, os.Interrupt, syscall.SIGTERM)

	select {
	case err := <-serverErrors:
		if !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("Server error: %v", err)
		}
	case sig := <-shutdown:
		log.Printf("Shutdown signal %v received, shutting down gracefully...", sig)

		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer shutdownCancel()

		if err := s.httpServer.Shutdown(shutdownCtx); err != nil {
			log.Printf("Graceful shutdown failed: %v, forcing close", err)
			_ = s.httpServer.Close()
		}
	}

	log.Println("Server stopped")
}
