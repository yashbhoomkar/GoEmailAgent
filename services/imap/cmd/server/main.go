package main

import (
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/joho/godotenv"
	"github.com/yashbhoomkar/email-agent/services/imap/internal/handlers"
	"github.com/yashbhoomkar/email-agent/services/imap/internal/http/middleware"
)

func main() {
	_ = godotenv.Load()

	// configure slog
	var slogHandler slog.Handler
	switch os.Getenv("LOG_FORMAT") {
	case "json":
		slogHandler = slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
			Level: levelFromEnv("LOG_LEVEL", slog.LevelInfo),
		})
	default:
		slogHandler = slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
			Level: levelFromEnv("LOG_LEVEL", slog.LevelInfo),
		})
	}
	logger := slog.New(slogHandler)
	slog.SetDefault(logger)

	// routes
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", handlers.Health)
	mux.HandleFunc("GET /imap/ping", handlers.ImapPing)
	mux.HandleFunc("GET /imap/messages", handlers.ImapMessages)
	mux.HandleFunc("GET /imap/messages/full", handlers.ImapMessagesFull)
	mux.HandleFunc("/", handlers.NotFound)

	// middleware chain
	wrapped := middleware.Recover(middleware.RequestID(middleware.AccessLog(mux)))

	addr := ":" + getenv("PORT", "8081")
	srv := &http.Server{
		Addr:         addr,
		Handler:      wrapped,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 60 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	logger.Info("imap_service_listen_start", "addr", addr)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		logger.Error("imap_service_error", "err", err)
		os.Exit(1)
	}
}

func getenv(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

func levelFromEnv(k string, def slog.Level) slog.Level {
	switch getenv(k, "") {
	case "all","debug":
		return slog.LevelDebug
	case "info", "":
		return slog.LevelInfo
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return def
	}
}
