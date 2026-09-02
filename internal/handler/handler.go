package handler

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"log"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"time"

	"github.com/yourusername/urlshortener/internal/models"
	"github.com/yourusername/urlshortener/internal/store"
)

const (
	charset   = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	codeLen   = 7
	maxCustom = 20
)

type Handler struct {
	pg          *store.PostgresStore
	rdb         *store.RedisStore
	cacheHits   atomic.Int64
	cacheMisses atomic.Int64
}

func New(pg *store.PostgresStore, rdb *store.RedisStore) *Handler {
	return &Handler{pg: pg, rdb: rdb}
}

// POST /api/shorten
func (h *Handler) Shorten(w http.ResponseWriter, r *http.Request) {
	var req models.ShortenRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, "invalid request body", http.StatusBadRequest)
		return
	}

	req.URL = strings.TrimSpace(req.URL)
	if !isValidURL(req.URL) {
		jsonError(w, "invalid or missing url", http.StatusBadRequest)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	code := strings.TrimSpace(req.CustomCode)
	if code != "" {
		if len(code) > maxCustom {
			jsonError(w, "custom code too long (max 20 chars)", http.StatusBadRequest)
			return
		}
		exists, err := h.pg.CodeExists(ctx, code)
		if err != nil {
			log.Printf("code exists check: %v", err)
			jsonError(w, "internal error", http.StatusInternalServerError)
			return
		}
		if exists {
			jsonError(w, "custom code already taken", http.StatusConflict)
			return
		}
	} else {
		var err error
		code, err = h.generateUniqueCode(ctx)
		if err != nil {
			log.Printf("generate code: %v", err)
			jsonError(w, "internal error", http.StatusInternalServerError)
			return
		}
	}

	u, err := h.pg.Save(ctx, code, req.URL)
	if err != nil {
		log.Printf("save url: %v", err)
		jsonError(w, "internal error", http.StatusInternalServerError)
		return
	}

	// warm the cache
	if err := h.rdb.Set(ctx, u); err != nil {
		log.Printf("cache set: %v", err) // non-fatal
	}

	host := r.Host
	jsonOK(w, http.StatusCreated, models.ShortenResponse{
		ShortURL:    "http://" + host + "/" + code,
		Code:        code,
		OriginalURL: u.OriginalURL,
	})
}

// GET /{code}
func (h *Handler) Redirect(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")
	if code == "" {
		http.NotFound(w, r)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()

	// cache-first lookup
	var cacheHit bool
	u, err := h.rdb.Get(ctx, code)
	if err != nil {
		log.Printf("redis get: %v", err)
	}
	if u != nil {
		cacheHit = true
	}

	if u == nil {
		u, err = h.pg.GetByCode(ctx, code)
		if err != nil {
			log.Printf("pg get: %v", err)
			jsonError(w, "internal error", http.StatusInternalServerError)
			return
		}
		if u == nil {
			http.NotFound(w, r)
			return
		}
		_ = h.rdb.Set(ctx, u) // backfill cache
	}

	// Track cache hit/miss for metrics endpoint
	if cacheHit {
		h.cacheHits.Add(1)
	} else {
		h.cacheMisses.Add(1)
	}

	// Extract analytics data from the HTTP request before redirecting
	ip := extractIP(r)
	referrer := r.Header.Get("Referer")
	ua := parseUserAgent(r.Header.Get("User-Agent"))

	// Record click + analytics async — don't block the redirect
	go func() {
		bgCtx, bgCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer bgCancel()

		// Increment the simple counter
		if err := h.pg.IncrementClicks(bgCtx, code); err != nil {
			log.Printf("increment clicks: %v", err)
		}

		// Geo lookup (has its own internal cache)
		geo := LookupGeo(ip)

		// Record the full click event for analytics pipeline
		event := &models.ClickEvent{
			URLID:    u.ID,
			Code:     code,
			IP:       ip,
			Country:  geo.Country,
			City:     geo.City,
			Device:   ua.Device,
			Browser:  ua.Browser,
			OS:       ua.OS,
			Referrer: referrer,
		}
		if err := h.pg.RecordClick(bgCtx, event); err != nil {
			log.Printf("record click: %v", err)
		}

		_ = h.rdb.Delete(bgCtx, code) // invalidate stale cache
	}()

	http.Redirect(w, r, u.OriginalURL, http.StatusMovedPermanently)
}

// GET /api/stats/{code}
func (h *Handler) Stats(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")

	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()

	u, err := h.pg.GetByCode(ctx, code)
	if err != nil {
		jsonError(w, "internal error", http.StatusInternalServerError)
		return
	}
	if u == nil {
		jsonError(w, "not found", http.StatusNotFound)
		return
	}

	// Fetch aggregated analytics (top countries, devices, browsers, etc.)
	analytics, err := h.pg.GetClickStats(ctx, code)
	if err != nil {
		log.Printf("get click stats: %v", err)
		// non-fatal — return basic stats without analytics breakdown
	}

	jsonOK(w, http.StatusOK, models.StatsResponse{
		Code:        u.Code,
		OriginalURL: u.OriginalURL,
		Clicks:      u.Clicks,
		CreatedAt:   u.CreatedAt,
		Analytics:   analytics,
	})
}

// GET /health
func (h *Handler) Health(w http.ResponseWriter, r *http.Request) {
	jsonOK(w, http.StatusOK, map[string]string{"status": "ok"})
}

// --- helpers ---

func (h *Handler) generateUniqueCode(ctx context.Context) (string, error) {
	for i := 0; i < 5; i++ {
		code, err := randomCode(codeLen)
		if err != nil {
			return "", err
		}
		exists, err := h.pg.CodeExists(ctx, code)
		if err != nil {
			return "", err
		}
		if !exists {
			return code, nil
		}
	}
	return "", http.ErrAbortHandler
}

func randomCode(n int) (string, error) {
	b := make([]byte, n)
	for i := range b {
		idx, err := rand.Int(rand.Reader, big.NewInt(int64(len(charset))))
		if err != nil {
			return "", err
		}
		b[i] = charset[idx.Int64()]
	}
	return string(b), nil
}

func isValidURL(raw string) bool {
	if raw == "" {
		return false
	}
	u, err := url.ParseRequestURI(raw)
	if err != nil {
		return false
	}
	return u.Scheme == "http" || u.Scheme == "https"
}

func jsonOK(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func jsonError(w http.ResponseWriter, msg string, status int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}
