package handlers

import (
	"net/http"

	"github.com/yashbhoomkar/email-agent/internal/logx"
)

type helloResp struct {
	Message string `json:"message"`
}

func Hello(w http.ResponseWriter, r *http.Request) {
	logx.From(r.Context()).Debug("hello_handler")
	writeJSON(w, http.StatusOK, helloResp{Message: "hello world"})
}

func Health(w http.ResponseWriter, r *http.Request) {
	logx.From(r.Context()).Debug("health_handler")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ok"))
}
