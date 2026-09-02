package handler

import "strings"

// UAInfo holds parsed User-Agent metadata.
type UAInfo struct {
	Device  string // "desktop", "mobile", "tablet", "bot"
	Browser string // "Chrome", "Firefox", "Safari", etc.
	OS      string // "Windows", "macOS", "Linux", "Android", "iOS"
}

// parseUserAgent extracts device type, browser, and OS from a raw
// User-Agent header string. No external dependencies — pattern matching
// against well-known UA tokens.
func parseUserAgent(ua string) UAInfo {
	info := UAInfo{
		Device:  "desktop",
		Browser: "unknown",
		OS:      "unknown",
	}

	if ua == "" {
		return info
	}

	lower := strings.ToLower(ua)

	// --- Detect OS ---
	switch {
	case strings.Contains(lower, "windows"):
		info.OS = "Windows"
	case strings.Contains(lower, "macintosh") || strings.Contains(lower, "mac os"):
		info.OS = "macOS"
	case strings.Contains(lower, "iphone") || strings.Contains(lower, "ipad"):
		info.OS = "iOS"
	case strings.Contains(lower, "android"):
		info.OS = "Android"
	case strings.Contains(lower, "linux"):
		info.OS = "Linux"
	case strings.Contains(lower, "cros"):
		info.OS = "ChromeOS"
	}

	// --- Detect device type ---
	switch {
	case strings.Contains(lower, "bot") || strings.Contains(lower, "crawler") ||
		strings.Contains(lower, "spider") || strings.Contains(lower, "slurp"):
		info.Device = "bot"
	case strings.Contains(lower, "ipad") || strings.Contains(lower, "tablet"):
		info.Device = "tablet"
	case strings.Contains(lower, "mobile") || strings.Contains(lower, "iphone") ||
		(strings.Contains(lower, "android") && !strings.Contains(lower, "tablet")):
		info.Device = "mobile"
	}

	// --- Detect browser (order matters: check specific before generic) ---
	switch {
	case strings.Contains(lower, "edg/") || strings.Contains(lower, "edge/"):
		info.Browser = "Edge"
	case strings.Contains(lower, "opr/") || strings.Contains(lower, "opera"):
		info.Browser = "Opera"
	case strings.Contains(lower, "firefox"):
		info.Browser = "Firefox"
	case strings.Contains(lower, "chrome") && !strings.Contains(lower, "chromium"):
		info.Browser = "Chrome"
	case strings.Contains(lower, "safari") && !strings.Contains(lower, "chrome"):
		info.Browser = "Safari"
	case strings.Contains(lower, "curl"):
		info.Browser = "curl"
	case strings.Contains(lower, "wget"):
		info.Browser = "wget"
	case strings.Contains(lower, "hey") || strings.Contains(lower, "go-http-client"):
		info.Browser = "Go-HTTP"
	}

	return info
}
