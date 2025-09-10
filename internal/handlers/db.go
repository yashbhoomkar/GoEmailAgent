package handlers

import (
	"context"
	"net/http"
	"time"

	"github.com/yashbhoomkar/email-agent/internal/logx"
	"go.mongodb.org/mongo-driver/mongo"
)

type Handler struct {
	Mongo *mongo.Client
}

func New(mongoClient *mongo.Client) *Handler {
	return &Handler{Mongo: mongoClient}
}

type dbPingResp struct {
	OK         bool      `json:"ok"`
	ServerTime time.Time `json:"server_time"`
}

func (h *Handler) DBPing(w http.ResponseWriter, r *http.Request) {
	l := logx.From(r.Context())
	l.Debug("dbping_start")

	if h.Mongo == nil {
		l.Warn("dbping_unavailable")
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "mongodb not configured"})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()

	if err := h.Mongo.Ping(ctx, nil); err != nil {
		l.Error("dbping_failed", "err", err)
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "mongodb ping failed: " + err.Error()})
		return
	}

	l.Info("dbping_ok")
	writeJSON(w, http.StatusOK, dbPingResp{OK: true, ServerTime: time.Now()})
}
