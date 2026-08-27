package main

import (
	"context"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/lianxi/logic/internal/config"
	"github.com/lianxi/logic/internal/handler"
	"github.com/lianxi/logic/internal/middleware"
	"github.com/lianxi/logic/internal/pkg/logger"
	"github.com/lianxi/logic/internal/service"
	"github.com/lianxi/logic/internal/store"
	"go.uber.org/zap"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		panic(err)
	}

	log, err := logger.Init(cfg.LogLevel, cfg.LogDevelopment)
	if err != nil {
		panic(err)
	}
	defer logger.Sync(log)

	log.Info("config loaded",
		zap.String("addr", cfg.HTTPAddr),
		zap.String("redis", cfg.RedisAddr),
		zap.String("log_level", cfg.LogLevel),
		zap.Duration("access_ttl", cfg.AccessTokenTTL),
		zap.Duration("refresh_ttl", cfg.RefreshTokenTTL),
	)

	st, err := store.Open(cfg.DSN)
	if err != nil {
		log.Fatal("open mysql store failed", zap.Error(err))
	}
	defer func() { _ = st.Close() }()

	sessions, err := store.OpenRedis(cfg.RedisAddr, cfg.RedisPassword, cfg.RedisDB)
	if err != nil {
		log.Fatal("open redis store failed", zap.Error(err))
	}
	defer func() { _ = sessions.Close() }()

	authSvc := service.NewAuthService(st, sessions, cfg, log)
	authHandler := handler.NewAuthHandler(authSvc, log)

	if !cfg.LogDevelopment {
		gin.SetMode(gin.ReleaseMode)
	}

	r := gin.New()
	r.Use(middleware.Recovery(log), middleware.ZapLogger(log))

	r.GET("/healthz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	// Static demo UI. Avoid registering /demo/ alongside Static("/demo") — Gin conflicts.
	r.Static("/demo", "./web")
	r.GET("/", func(c *gin.Context) {
		c.Redirect(http.StatusFound, "/demo/index.html")
	})
	r.GET("/demo", func(c *gin.Context) {
		c.Redirect(http.StatusFound, "/demo/index.html")
	})

	v1 := r.Group("/api/v1")
	{
		auth := v1.Group("/auth")
		{
			auth.POST("/register", authHandler.Register)
			auth.POST("/login", authHandler.Login)
			auth.POST("/refresh", authHandler.Refresh)

			secured := auth.Group("")
			secured.Use(middleware.AuthRequired(authSvc))
			{
				secured.GET("/me", authHandler.Me)
				secured.POST("/logout", authHandler.Logout)
				secured.POST("/logout-all", authHandler.LogoutAll)
				secured.GET("/sessions", authHandler.ListSessions)
				secured.DELETE("/sessions/:id", authHandler.RevokeSession)
				secured.POST("/change-password", authHandler.ChangePassword)
			}
		}
	}

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           r,
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		log.Info("server starting", zap.String("addr", cfg.HTTPAddr))
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatal("server failed", zap.Error(err))
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	log.Info("server shutting down")
	if err := srv.Shutdown(ctx); err != nil {
		log.Error("shutdown error", zap.Error(err))
	}
}
