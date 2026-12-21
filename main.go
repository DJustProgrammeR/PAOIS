package main

import (
	"PAOIS/integrations"
	"log"
	"net/http"
	"os"
	"time"
)

type Config struct {
	Addr, DatabaseDSN, EncryptionKey, SessionKey, APIURL string
	CollectEvery, RequestTimeout                         time.Duration
}

func main() {
	cfg := Config{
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

	repo, err := integrations.OpenRepository(cfg.DatabaseDSN, cfg.EncryptionKey)
	if err != nil {
		log.Fatal(err)
	}
	defer repo.Close()

	app := &App{
		repo:       repo,
		sessionKey: []byte(cfg.SessionKey),
		sessions:   make(map[string]session),
	}
	client := &integrations.ISSClient{
		URL:  cfg.APIURL,
		HTTP: &http.Client{Timeout: cfg.RequestTimeout},
	}
	go app.collectLoop(client, cfg.CollectEvery)

	server := &http.Server{
		Addr:              cfg.Addr,
		Handler:           app.routes(),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	log.Printf("ISS dashboard listening on %s", cfg.Addr)
	log.Fatal(server.ListenAndServe())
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
