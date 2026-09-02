package handler

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// GeoInfo holds country and city for an IP address.
type GeoInfo struct {
	Country string
	City    string
}

// geoCache is a simple in-memory cache to avoid hitting the external API
// on every request for the same IP.
type geoCache struct {
	mu      sync.RWMutex
	entries map[string]geoCacheEntry
}

type geoCacheEntry struct {
	info      GeoInfo
	expiresAt time.Time
}

var geoLookupCache = &geoCache{
	entries: make(map[string]geoCacheEntry),
}

const geoCacheTTL = 1 * time.Hour

// geoHTTPClient is reused across requests to benefit from connection pooling.
var geoHTTPClient = &http.Client{Timeout: 2 * time.Second}

// LookupGeo returns country and city for a given IP address.
// Uses ip-api.com (free tier, 45 req/min) with an in-memory cache
// so repeated IPs are resolved instantly.
func LookupGeo(ip string) GeoInfo {
	// Localhost / private IPs — skip the API call
	if isPrivateIP(ip) {
		return GeoInfo{Country: "local", City: "local"}
	}

	// Check cache first
	geoLookupCache.mu.RLock()
	if entry, ok := geoLookupCache.entries[ip]; ok && time.Now().Before(entry.expiresAt) {
		geoLookupCache.mu.RUnlock()
		return entry.info
	}
	geoLookupCache.mu.RUnlock()

	// Cache miss — query external API
	info := queryGeoAPI(ip)

	// Store in cache
	geoLookupCache.mu.Lock()
	geoLookupCache.entries[ip] = geoCacheEntry{
		info:      info,
		expiresAt: time.Now().Add(geoCacheTTL),
	}
	geoLookupCache.mu.Unlock()

	return info
}

// queryGeoAPI calls the free ip-api.com service to resolve an IP
// to a country and city.
func queryGeoAPI(ip string) GeoInfo {
	resp, err := geoHTTPClient.Get(
		fmt.Sprintf("http://ip-api.com/json/%s?fields=country,city", ip),
	)
	if err != nil {
		return GeoInfo{Country: "unknown", City: "unknown"}
	}
	defer resp.Body.Close()

	var result struct {
		Country string `json:"country"`
		City    string `json:"city"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return GeoInfo{Country: "unknown", City: "unknown"}
	}
	if result.Country == "" {
		result.Country = "unknown"
	}
	if result.City == "" {
		result.City = "unknown"
	}
	return GeoInfo{Country: result.Country, City: result.City}
}

// extractIP pulls the real client IP from the request, respecting
// proxy headers (X-Forwarded-For, X-Real-IP).
func extractIP(r *http.Request) string {
	// Behind a reverse proxy / load balancer
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.SplitN(xff, ",", 2)
		return strings.TrimSpace(parts[0])
	}
	if xri := r.Header.Get("X-Real-IP"); xri != "" {
		return xri
	}
	// Direct connection
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// isPrivateIP returns true for loopback and RFC-1918 private addresses.
func isPrivateIP(ip string) bool {
	parsed := net.ParseIP(ip)
	if parsed == nil {
		return false
	}
	privateCIDRs := []string{
		"10.0.0.0/8",
		"172.16.0.0/12",
		"192.168.0.0/16",
		"127.0.0.0/8",
		"::1/128",
	}
	for _, cidr := range privateCIDRs {
		_, network, _ := net.ParseCIDR(cidr)
		if network.Contains(parsed) {
			return true
		}
	}
	return false
}
