package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/yashbhoomkar/email-agent/internal/logx"
	"github.com/yashbhoomkar/email-agent/internal/store"
)

type OffsetHandler struct {
	Repo *store.OffsetRepo
}

func (h *OffsetHandler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /offset", h.get)
	mux.HandleFunc("PUT /offset", h.put)
	mux.HandleFunc("DELETE /offset", h.del)
}

type offsetResp struct {
	Value     int64     `json:"value"`
	UpdatedAt time.Time `json:"updated_at"`
}

type offsetReq struct {
	Value *int64 `json:"value"`
}

func (h *OffsetHandler) get(w http.ResponseWriter, r *http.Request) {
	l := logx.From(r.Context())
	if h.Repo == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "repo not ready"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()

	doc, err := h.Repo.Get(ctx)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "offset not set"})
			return
		}
		l.Error("offset_get_failed", "err", err)
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "db error"})
		return
	}
	writeJSON(w, http.StatusOK, offsetResp{Value: doc.Value, UpdatedAt: doc.UpdatedAt})
}

func (h *OffsetHandler) put(w http.ResponseWriter, r *http.Request) {
	l := logx.From(r.Context())
	if h.Repo == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "repo not ready"})
		return
	}
	var req offsetReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Value == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "body must be {\"value\": <int64>}"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()

	if err := h.Repo.Upsert(ctx, *req.Value); err != nil {
		l.Error("offset_upsert_failed", "err", err)
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "db error"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *OffsetHandler) del(w http.ResponseWriter, r *http.Request) {
	l := logx.From(r.Context())
	if h.Repo == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "repo not ready"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	if err := h.Repo.Delete(ctx); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "offset not set"})
			return
		}
		l.Error("offset_delete_failed", "err", err)
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "db error"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}
