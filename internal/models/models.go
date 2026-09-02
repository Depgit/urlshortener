package models

import "time"

type URL struct {
	ID          int64     `json:"id"`
	Code        string    `json:"code"`
	OriginalURL string    `json:"original_url"`
	Clicks      int64     `json:"clicks"`
	CreatedAt   time.Time `json:"created_at"`
}

// ClickEvent captures metadata for every redirect — geo, device, referrer.
type ClickEvent struct {
	ID        int64     `json:"id"`
	URLID     int64     `json:"url_id"`
	Code      string    `json:"code"`
	IP        string    `json:"ip"`
	Country   string    `json:"country"`
	City      string    `json:"city"`
	Device    string    `json:"device"`
	Browser   string    `json:"browser"`
	OS        string    `json:"os"`
	Referrer  string    `json:"referrer"`
	ClickedAt time.Time `json:"clicked_at"`
}

type ShortenRequest struct {
	URL        string `json:"url"`
	CustomCode string `json:"custom_code,omitempty"`
}

type ShortenResponse struct {
	ShortURL    string `json:"short_url"`
	Code        string `json:"code"`
	OriginalURL string `json:"original_url"`
}

type StatsResponse struct {
	Code        string          `json:"code"`
	OriginalURL string          `json:"original_url"`
	Clicks      int64           `json:"clicks"`
	CreatedAt   time.Time       `json:"created_at"`
	Analytics   *ClickAnalytics `json:"analytics,omitempty"`
}

// ClickAnalytics holds aggregated top-N breakdowns for a given short URL.
type ClickAnalytics struct {
	TopCountries []NameCount `json:"top_countries"`
	TopDevices   []NameCount `json:"top_devices"`
	TopBrowsers  []NameCount `json:"top_browsers"`
	TopOS        []NameCount `json:"top_os"`
	TopReferrers []NameCount `json:"top_referrers"`
}

type NameCount struct {
	Name  string `json:"name"`
	Count int64  `json:"count"`
}
