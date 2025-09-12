package router

import (
	"net/http"
	"os"

	"github.com/redis/go-redis/v9"
	"github.com/yashbhoomkar/email-agent/internal/handlers"
	"github.com/yashbhoomkar/email-agent/internal/store"
	"go.mongodb.org/mongo-driver/mongo"
)

func New(mongoClient *mongo.Client, redisClient *redis.Client) *http.ServeMux {
	mux := http.NewServeMux()

	h := handlers.New(mongoClient)

	// Core routes
	mux.HandleFunc("GET /hello", handlers.Hello)
	mux.HandleFunc("GET /health", handlers.Health)
	mux.HandleFunc("GET /db/ping", h.DBPing)

	if mongoClient != nil {
		dbName := getenv("MONGO_DB", "email_agent")
		colName := getenv("MONGO_OFFSET_COLLECTION", "settings")
		offsetRepo := store.NewOffsetRepo(mongoClient, dbName, colName)
		(&handlers.OffsetHandler{Repo: offsetRepo}).Register(mux)
	}

	mux.HandleFunc("GET /imap/messages", handlers.ImapMessages)
	mux.HandleFunc("GET /imap/messages/full", handlers.ImapMessagesFull)
	mux.HandleFunc("POST /smtp/send", handlers.SmtpSend)

	if redisClient != nil {
		(&handlers.RedisHandler{R: redisClient}).Register(mux)
	}

	mux.HandleFunc("/", handlers.NotFound)
	return mux
}

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
