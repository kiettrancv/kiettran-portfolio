package config

import (
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Env, Host, Port, BaseURL, DataDir, DBPath, MediaDir, PrivateDir, BackupDir, LogLevel string
	SessionTTL                                                                           time.Duration
	MaxUpload                                                                            int64
	ImportConcurrency                                                                    int
	SourceRetention, HistoryRetention                                                    time.Duration
	Proxies                                                                              []netip.Prefix
	Secure                                                                               bool
}

func Load() (Config, error) {
	return Parse(os.Getenv)
}

func Parse(get func(string) string) (Config, error) {
	value := func(key, fallback string) string {
		if v := strings.TrimSpace(get(key)); v != "" {
			return v
		}
		return fallback
	}
	cfg := Config{
		Env: value("APP_ENV", "development"), Host: value("APP_HOST", "127.0.0.1"),
		Port: value("APP_PORT", "8080"), DataDir: value("DATA_DIR", "data"),
		LogLevel: value("LOG_LEVEL", "info"),
	}
	if cfg.Env != "development" && cfg.Env != "production" {
		return cfg, fmt.Errorf("APP_ENV must be development or production")
	}
	if net.ParseIP(cfg.Host) == nil && cfg.Host != "localhost" {
		return cfg, fmt.Errorf("APP_HOST must be an IP address or localhost")
	}
	port, err := strconv.Atoi(cfg.Port)
	if err != nil || port < 1 || port > 65535 {
		return cfg, fmt.Errorf("invalid APP_PORT")
	}
	cfg.BaseURL = value("APP_BASE_URL", "http://localhost:"+cfg.Port)
	u, err := url.Parse(cfg.BaseURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" ||
		u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return cfg, fmt.Errorf("APP_BASE_URL must be an HTTP(S) origin")
	}
	cfg.Secure = u.Scheme == "https"
	if cfg.Env == "production" && !cfg.Secure {
		return cfg, fmt.Errorf("production APP_BASE_URL requires HTTPS")
	}
	cfg.BaseURL = u.Scheme + "://" + u.Host
	cfg.DBPath = value("DATABASE_PATH", filepath.Join(cfg.DataDir, "portfolio.db"))
	cfg.MediaDir = value("MEDIA_PATH", filepath.Join(cfg.DataDir, "media"))
	cfg.PrivateDir = value("PRIVATE_UPLOAD_PATH", filepath.Join(cfg.DataDir, "private"))
	cfg.BackupDir = value("BACKUP_PATH", filepath.Join(cfg.DataDir, "backups"))
	cfg.SessionTTL, err = time.ParseDuration(value("SESSION_TTL", "24h"))
	if err != nil || cfg.SessionTTL < time.Minute || cfg.SessionTTL > 7*24*time.Hour {
		return cfg, fmt.Errorf("SESSION_TTL must be between 1 minute and 168 hours")
	}
	size, err := strconv.ParseInt(value("MAX_UPLOAD_SIZE_MB", "20"), 10, 64)
	if err != nil || size < 1 || size > 20 {
		return cfg, fmt.Errorf("MAX_UPLOAD_SIZE_MB must be between 1 and 20")
	}
	cfg.MaxUpload = size << 20
	cfg.ImportConcurrency, err = strconv.Atoi(value("MAX_IMPORT_CONCURRENCY", "1"))
	if err != nil || cfg.ImportConcurrency != 1 {
		return cfg, fmt.Errorf("MAX_IMPORT_CONCURRENCY must be 1 for the current resource budget")
	}
	for _, item := range []struct {
		key, fallback string
		dest          *time.Duration
	}{
		{"IMPORT_SOURCE_RETENTION", "720h", &cfg.SourceRetention},
		{"IMPORT_HISTORY_RETENTION", "2160h", &cfg.HistoryRetention},
	} {
		*item.dest, err = time.ParseDuration(value(item.key, item.fallback))
		if err != nil || *item.dest < time.Hour || *item.dest > 365*24*time.Hour {
			return cfg, fmt.Errorf("%s must be between 1 hour and 365 days", item.key)
		}
	}
	if cfg.HistoryRetention < cfg.SourceRetention {
		return cfg, fmt.Errorf("IMPORT_HISTORY_RETENTION must cover the source retention period")
	}
	for _, cidr := range strings.Split(get("TRUSTED_PROXY_CIDRS"), ",") {
		if cidr = strings.TrimSpace(cidr); cidr != "" {
			prefix, err := netip.ParsePrefix(cidr)
			if err != nil || prefix.Bits() == 0 {
				return cfg, fmt.Errorf("invalid or unrestricted trusted proxy CIDR")
			}
			cfg.Proxies = append(cfg.Proxies, prefix.Masked())
		}
	}
	switch cfg.LogLevel {
	case "debug", "info", "warn", "error":
	default:
		return cfg, fmt.Errorf("LOG_LEVEL must be debug, info, warn, or error")
	}
	return cfg, nil
}

func (c Config) Address() string {
	return net.JoinHostPort(c.Host, c.Port)
}
