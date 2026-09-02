package main

import (
	"log"
	"net/http"
	"os"
	"time"

	"github.com/yourusername/urlshortener/internal/handler"
	"github.com/yourusername/urlshortener/internal/store"
)

func main() {
	redisAddr := getEnv("REDIS_ADDR", "localhost:6379")
	postgresURL := getEnv("DATABASE_URL", "postgres://postgres:password@localhost:5432/urlshortener?sslmode=disable")
	port := getEnv("PORT", "8080")

	// Init stores
	pg, err := store.NewPostgresStore(postgresURL)
	if err != nil {
		log.Fatalf("failed to connect to postgres: %v", err)
	}
	defer pg.Close()

	if err := pg.Migrate(); err != nil {
		log.Fatalf("migration failed: %v", err)
	}

	rdb := store.NewRedisStore(redisAddr)

	h := handler.New(pg, rdb)

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/shorten", h.Shorten)
	mux.HandleFunc("GET /api/stats/{code}", h.Stats)
	mux.HandleFunc("GET /{code}", h.Redirect)
	mux.HandleFunc("GET /health", h.Health)
	mux.HandleFunc("GET /api/metrics", h.Metrics)

	srv := &http.Server{
		Addr:         ":" + port,
		Handler:      mux,
		ReadTimeout:  5 * time.Second,
		WriteTimeout: 10 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	log.Printf("server listening on :%s", port)
	if err := srv.ListenAndServe(); err != nil {
		log.Fatal(err)
	}
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
