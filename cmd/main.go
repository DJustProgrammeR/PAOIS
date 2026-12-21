package main

import (
	"PAOIS/internal/app"
	"log"
	"os"
	"strings"
	"time"
)

func main() {
	cfg := app.Config{
		SecureCookies:  strings.EqualFold(os.Getenv("COOKIE_SECURE"), "true") || strings.EqualFold(os.Getenv("APP_ENV"), "production"),
		Addr:           env("APP_ADDR", ":8080"),
		DatabaseDSN:    env("DATABASE_DSN", "iss:iss-change-me@tcp(mysql:3306)/iss?parseTime=true&charset=utf8mb4&collation=utf8mb4_unicode_ci"),
		EncryptionKey:  os.Getenv("DATA_ENCRYPTION_KEY"),
		SessionKey:     os.Getenv("SESSION_KEY"),
		APIURL:         env("ISS_API_URL", "https://api.wheretheiss.at/v1/satellites/25544"),
		CollectEvery:   durationEnv("COLLECT_INTERVAL", 2*time.Second),
		RequestTimeout: durationEnv("REQUEST_TIMEOUT", 8*time.Second),
	}
	if len(cfg.EncryptionKey) < 32 || len(cfg.SessionKey) < 32 {
		log.Fatal("DATA_ENCRYPTION_KEY and SESSION_KEY must each contain at least 32 characters")
	}

	if err := app.Run(cfg); err != nil {
		log.Fatal(err)
	}
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}

	return fallback
}

func durationEnv(key string, fallback time.Duration) time.Duration {
	v, err := time.ParseDuration(os.Getenv(key))
	if err != nil || v < time.Second {
		return fallback
	}

	return v
}
