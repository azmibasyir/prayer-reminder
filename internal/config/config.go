package config

import (
	"os"
	"strconv"
	"strings"
	"time"
)

// Config adalah konfigurasi prayer-reminder dari environment.
type Config struct {
	Addr        string
	DBPath      string
	Timezone    *time.Location
	TimezoneStr string

	DefaultCityID   string
	DefaultCityName string
	DefaultTime     string // HH:MM di timezone
	DefaultEmail    string

	PrayerProvider string // myquran | aladhan

	// AI assistant (opsional)
	AIEnabled  bool
	AIProvider string // openai | anthropic
	AIBaseURL  string
	AIAPIKey   string
	AIModel    string

	// SMTP
	SMTPHost string
	SMTPPort int
	SMTPUser string
	SMTPPass string
	SMTPFrom string

	// API
	APIKey string

	// Scheduler tick interval
	TickInterval time.Duration

	IsProduction bool
}

const (
	// DefaultCityID = KOTA JAKARTA di MyQuran v3.
	DefaultCityID   = "58a2fc6ed39fd083f55d4182bf88826d"
	DefaultCityName = "KOTA JAKARTA"
	DefaultTime     = "03:30"
	DefaultEmail    = "azmibasyir@gmail.com"
)

func Load() Config {
	tzName := getenv("APP_TIMEZONE", "Asia/Jakarta")
	loc, err := time.LoadLocation(tzName)
	if err != nil {
		loc = time.FixedZone("WIB", 7*3600)
		tzName = "Asia/Jakarta"
	}
	cfg := Config{
		Addr:            getenv("APP_ADDR", "127.0.0.1:8095"),
		DBPath:          getenv("APP_DB", "data/prayer.db"),
		Timezone:        loc,
		TimezoneStr:     tzName,
		DefaultCityID:   getenv("DEFAULT_CITY_ID", DefaultCityID),
		DefaultCityName: getenv("DEFAULT_CITY_NAME", DefaultCityName),
		DefaultTime:     getenv("DEFAULT_TIME", DefaultTime),
		DefaultEmail:    getenv("DEFAULT_EMAIL", DefaultEmail),
		PrayerProvider:  strings.ToLower(getenv("PRAYER_PROVIDER", "myquran")),
		AIEnabled:       strings.EqualFold(getenv("AI_ENABLED", "false"), "true"),
		AIProvider:      strings.ToLower(getenv("AI_PROVIDER", "openai")),
		AIBaseURL:       strings.TrimRight(getenv("AI_BASE_URL", "https://api.openai.com/v1"), "/"),
		AIAPIKey:        getenv("AI_API_KEY", ""),
		AIModel:         getenv("AI_MODEL", "gpt-4o-mini"),
		SMTPHost:        getenv("SMTP_HOST", "smtp.gmail.com"),
		SMTPPort:        atoiDefault(getenv("SMTP_PORT", "587"), 587),
		SMTPUser:        getenv("SMTP_USER", ""),
		SMTPPass:        getenv("SMTP_PASS", ""),
		SMTPFrom:        getenv("SMTP_FROM", ""),
		APIKey:          getenv("APP_API_KEY", ""),
		TickInterval:    time.Second * time.Duration(atoiDefault(getenv("TICK_SECONDS", "60"), 60)),
		IsProduction:    strings.EqualFold(getenv("APP_ENV", ""), "production"),
	}
	if cfg.SMTPFrom == "" {
		cfg.SMTPFrom = cfg.SMTPUser
	}
	return cfg
}

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func atoiDefault(s string, def int) int {
	if n, err := strconv.Atoi(s); err == nil {
		return n
	}
	return def
}
