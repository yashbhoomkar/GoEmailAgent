package router

import (
	"net/http"

	"github.com/yashbhoomkar/email-agent/internal/handlers"
	"go.mongodb.org/mongo-driver/mongo"
)

func New(mongoClient *mongo.Client) *http.ServeMux {
	mux := http.NewServeMux()

	h := handlers.New(mongoClient)

	// Routes
	mux.HandleFunc("GET /hello", handlers.Hello)
	mux.HandleFunc("GET /health", handlers.Health)
	mux.HandleFunc("GET /db/ping", h.DBPing)
	mux.HandleFunc("/", handlers.NotFound)
	// Middlewares are applied in main.go.
	return mux
}
