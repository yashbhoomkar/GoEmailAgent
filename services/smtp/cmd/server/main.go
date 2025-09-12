package main

import (
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/joho/godotenv"
	"github.com/yashbhoomkar/email-agent/services/smtp/internal/handlers"
	"github.com/yashbhoomkar/email-agent/services/smtp/internal/http/middleware"
)

func main() {
	_ = godotenv.Load()

	// slog config (env: LOG_FORMAT=[json|text], LOG_LEVEL=[debug|info|warn|error])
	var slogHandler slog.Handler
	if os.Getenv("LOG_FORMAT") == "json" {
		slogHandler = slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: levelFromEnv("LOG_LEVEL", slog.LevelInfo)})
	} else {
		slogHandler = slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: levelFromEnv("LOG_LEVEL", slog.LevelInfo)})
	}
	logger := slog.New(slogHandler)
	slog.SetDefault(logger)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", handlers.Health)
	mux.HandleFunc("GET /smtp/ping", handlers.SMTPPing)
	mux.HandleFunc("POST /smtp/send", handlers.SMTPSend)
	mux.HandleFunc("/", handlers.NotFound)

	wrapped := middleware.Recover(middleware.RequestID(middleware.AccessLog(mux)))

	addr := ":" + getenv("PORT", "8082")
	srv := &http.Server{
		Addr:         addr,
		Handler:      wrapped,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 120 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	logger.Info("smtp_service_listen_start", "addr", addr)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		logger.Error("smtp_service_error", "err", err)
		os.Exit(1)
	}
}

func getenv(k, d string) string { if v := os.Getenv(k); v != "" { return v }; return d }

func levelFromEnv(k string, def slog.Level) slog.Level {
	switch getenv(k, "") {
	case "all", "debug":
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
