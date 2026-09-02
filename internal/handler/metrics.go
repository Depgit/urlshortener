package handler

import (
	"fmt"
	"net/http"
)

// Metrics exposes live cache hit/miss stats.
// GET /api/metrics
func (h *Handler) Metrics(w http.ResponseWriter, r *http.Request) {
	hits := h.cacheHits.Load()
	misses := h.cacheMisses.Load()
	total := hits + misses

	var hitRate float64
	if total > 0 {
		hitRate = float64(hits) / float64(total) * 100
	}

	jsonOK(w, http.StatusOK, map[string]any{
		"cache_hits":        hits,
		"cache_misses":      misses,
		"total_redirects":   total,
		"cache_hit_rate":    fmt.Sprintf("%.1f%%", hitRate),
		"db_load_reduction": fmt.Sprintf("%.1f%%", hitRate),
	})
}
