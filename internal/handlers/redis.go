package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/yashbhoomkar/email-agent/internal/logx"
)

type RedisHandler struct {
	R *redis.Client
}

func (h *RedisHandler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /redis/ping", h.Ping)
	mux.HandleFunc("GET /redis/get", h.Get)       // /redis/get?key=foo
	mux.HandleFunc("PUT /redis/set", h.Set)       // body: {"key":"foo","value":"bar","ttl_ms":5000}
	mux.HandleFunc("DELETE /redis/del", h.Del)    // /redis/del?key=foo
	mux.HandleFunc("POST /redis/incr", h.IncrBy)  // body: {"key":"counter","delta":2}
}

func (h *RedisHandler) Ping(w http.ResponseWriter, r *http.Request) {
	if h.R == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "redis not configured"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := h.R.Ping(ctx).Err(); err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "redis ping failed: " + err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "redis_ok"})
}

func (h *RedisHandler) Get(w http.ResponseWriter, r *http.Request) {
	key := r.URL.Query().Get("key")
	if key == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing key"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	val, err := h.R.Get(ctx, key).Result()
	if err == redis.Nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "redis error: " + err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"key": key, "value": val})
}

type setReq struct {
	Key   string `json:"key"`
	Value string `json:"value"`
	TTLms *int64 `json:"ttl_ms,omitempty"` // optional TTL in ms
}

func (h *RedisHandler) Set(w http.ResponseWriter, r *http.Request) {
	var req setReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Key == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "body must be {\"key\":\"...\",\"value\":\"...\",\"ttl_ms\":optional}"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	ttl := time.Duration(0)
	if req.TTLms != nil && *req.TTLms > 0 {
		ttl = time.Duration(*req.TTLms) * time.Millisecond
	}
	if err := h.R.Set(ctx, req.Key, req.Value, ttl).Err(); err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "redis set failed: " + err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *RedisHandler) Del(w http.ResponseWriter, r *http.Request) {
	key := r.URL.Query().Get("key")
	if key == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing key"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	n, err := h.R.Del(ctx, key).Result()
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "redis del failed: " + err.Error()})
		return
	}
	if n == 0 {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

type incrReq struct {
	Key   string `json:"key"`
	Delta int64  `json:"delta"` // can be negative
}

func (h *RedisHandler) IncrBy(w http.ResponseWriter, r *http.Request) {
	l := logx.From(r.Context())
	var req incrReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Key == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "body must be {\"key\":\"...\",\"delta\":<int>}"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	val, err := h.R.IncrBy(ctx, req.Key, req.Delta).Result()
	if err != nil {
		l.Error("redis_incr_failed", "err", err)
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "redis incr failed: " + err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"key": req.Key, "value": val})
}
