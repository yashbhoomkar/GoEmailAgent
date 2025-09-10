package handlers

import (
	"net/http"

	"github.com/yashbhoomkar/email-agent/internal/logx"
)

type notFoundResp struct {
	Error  string `json:"error"`
	Method string `json:"method"`
	Path   string `json:"path"`
}

func NotFound(w http.ResponseWriter, r *http.Request) {
	l := logx.From(r.Context())
	l.Warn("route_not_found", "method", r.Method, "path", r.URL.Path)

	writeJSON(w, http.StatusNotFound, notFoundResp{
		Error:  "route_not_found",
		Method: r.Method,
		Path:   r.URL.Path,
	})
}
