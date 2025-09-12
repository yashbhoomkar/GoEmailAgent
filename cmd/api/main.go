package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/joho/godotenv"
	"github.com/redis/go-redis/v9"
	"github.com/yashbhoomkar/email-agent/internal/logx"
	"github.com/yashbhoomkar/email-agent/internal/middleware"
	"github.com/yashbhoomkar/email-agent/internal/mongox"
	"github.com/yashbhoomkar/email-agent/internal/redisx"
	"github.com/yashbhoomkar/email-agent/internal/router"
	"go.mongodb.org/mongo-driver/mongo"
)

func main() {
	_ = godotenv.Load() // optional .env

	// Configure logger from env
	logger := logx.New(logx.Config{
		Level:  getenv("LOG_LEVEL", "info"),
		Format: getenv("LOG_FORMAT", "text"), // use "json" in prod
	})
	slog.SetDefault(logger)

	port := getenv("PORT", "8080")
	addr := ":" + port

	// Mongo
	var mongoClient *mongo.Client
	if uri := os.Getenv("MONGODB_URI"); uri != "" {
		logger.Info("mongodb_connect_start")
		client, err := mongox.NewClient(context.Background(), uri)
		if err != nil {
			logger.Error("mongodb_connect_error", "err", err)
		} else {
			mongoClient = client
			logger.Info("mongodb_connect_ok")
		}
	} else {
		logger.Warn("env_missing", "name", "MONGODB_URI")
	}

	var redisClient *redis.Client
	if addr := getenv("REDIS_ADDR", ""); addr != "" {
		dbNum, _ := strconv.Atoi(getenv("REDIS_DB", "0"))
		user := getenv("REDIS_USERNAME", getenv("REDIS_USER", "")) // Redis Cloud: "default"
		pass := os.Getenv("REDIS_PASSWORD")
		useTLS := getenv("REDIS_TLS", "false") == "true"

		logger.Info("redis_connect_start", "addr", addr, "db", dbNum, "tls", useTLS)
		client, err := redisx.New(context.Background(), addr, user, pass, dbNum, useTLS)
		if err != nil {
			logger.Error("redis_connect_error", "err", err)
		} else {
			redisClient = client
			logger.Info("redis_connect_ok")
		}
	} else {
		logger.Info("REDIS_ADDR not set; /redis/* endpoints disabled")
	}

	// Router + middlewares (order: recover -> reqID -> accesslog -> mux)
	mux := router.New(mongoClient , redisClient)
	var h http.Handler = mux
	h = middleware.Recover(h)
	h = middleware.RequestID(h)
	h = middleware.AccessLog(h)

	srv := &http.Server{
		Addr:         addr,
		Handler:      h,
		ReadTimeout:  5 * time.Second,
		WriteTimeout: 10 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	go func() {
		logger.Info("http_listen_start", "addr", addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("http_listen_error", "err", err)
			os.Exit(1)
		}
	}()

	// Graceful shutdown
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)
	<-quit

	logger.Info("shutdown_start")

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		logger.Error("http_shutdown_error", "err", err)
		_ = srv.Close()
	}

	if redisClient != nil {
	_ = redisClient.Close()
	logger.Info("redis_disconnect_ok")
}

	if mongoClient != nil {
		cctx, ccancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer ccancel()
		_ = mongoClient.Disconnect(cctx)
		logger.Info("mongodb_disconnect_ok")
	}

		logger.Info("shutdown_ok")
	}

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
