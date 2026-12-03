package config

import (
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type AIConfig struct {
	Endpoint, Host, Key, Model string
	Timeout                    time.Duration
	MaxInput, DailyLimit       int
}

// ParseAI is shared by server startup and the offline deployment preflight.
func ParseAI(get func(string) string) (*AIConfig, error) {
	switch strings.TrimSpace(get("AI_ENABLED")) {
	case "", "false":
		return nil, nil
	case "true":
	default:
		return nil, errors.New("AI_ENABLED must be true or false")
	}
	if get("AI_PROVIDER") != "openai-compatible" {
		return nil, errors.New("AI_PROVIDER must be openai-compatible when AI is enabled")
	}
	u, err := url.Parse(strings.TrimSpace(get("AI_BASE_URL")))
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery ||
		u.Fragment != "" || (u.Port() != "" && u.Port() != "443") {
		return nil, errors.New("AI_BASE_URL must be a public HTTPS API base")
	}
	key, model := strings.TrimSpace(get("AI_API_KEY")), strings.TrimSpace(get("AI_MODEL"))
	if key == "" || model == "" || len(key) > 512 || len(model) > 160 || strings.ContainsAny(key, "\r\n") {
		return nil, errors.New("AI_API_KEY and AI_MODEL are required")
	}
	host := u.Hostname()
	if ip, err := netip.ParseAddr(host); err == nil && !PublicAIAddress(ip) {
		return nil, errors.New("AI_BASE_URL must resolve to a public host")
	}
	timeout := 25 * time.Second
	if val := get("AI_REQUEST_TIMEOUT"); val != "" {
		timeout, err = time.ParseDuration(val)
		if err != nil || timeout < time.Second || timeout > 60*time.Second {
			return nil, errors.New("AI_REQUEST_TIMEOUT must be between 1s and 60s")
		}
	}
	maxInput, err := boundedNumber(get("AI_MAX_INPUT_BYTES"), 16000, 1024, 32000)
	if err != nil {
		return nil, fmt.Errorf("AI_MAX_INPUT_BYTES: %w", err)
	}
	daily, err := boundedNumber(get("AI_DAILY_REQUEST_LIMIT"), 10, 1, 40)
	if err != nil {
		return nil, fmt.Errorf("AI_DAILY_REQUEST_LIMIT: %w", err)
	}
	u.Path = strings.TrimRight(u.Path, "/") + "/chat/completions"
	u.RawPath = ""
	return &AIConfig{Endpoint: u.String(), Host: host, Key: key, Model: model, Timeout: timeout, MaxInput: maxInput, DailyLimit: daily}, nil
}

func boundedNumber(raw string, fallback, lower, upper int) (int, error) {
	if raw == "" {
		return fallback, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < lower || n > upper {
		return 0, fmt.Errorf("enter an integer between %d and %d", lower, upper)
	}
	return n, nil
}

var localAIRanges = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"), netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"), netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("2001:db8::/32"), netip.MustParsePrefix("64:ff9b::/96"),
}

func PublicAIAddress(addr netip.Addr) bool {
	addr = addr.Unmap()
	if !addr.IsGlobalUnicast() || addr.IsPrivate() {
		return false
	}
	for _, prefix := range localAIRanges {
		if prefix.Contains(addr) {
			return false
		}
	}
	return true
}
