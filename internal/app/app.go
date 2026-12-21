package app

import (
	"PAOIS/integrations"
	"PAOIS/internal/domain/models"
	"PAOIS/internal/domain/services"
	"PAOIS/web"
	"io/fs"
	"log"
	"net/http"
	"sync"
	"time"
)

type Config struct {
	SecureCookies                                        bool
	Addr, DatabaseDSN, EncryptionKey, SessionKey, APIURL string
	CollectEvery, RequestTimeout                         time.Duration
}

func Run(cfg Config) error {
	repo, err := integrations.OpenRepository(cfg.DatabaseDSN)
	if err != nil {
		return err
	}
	defer repo.Close()

	cipher, err := services.NewCipher(cfg.EncryptionKey)
	if err != nil {
		return err
	}

	history := services.HistoricalAverage{Source: repo, Cipher: cipher}
	app := &App{
		secureCookies: cfg.SecureCookies,
		cipher:        cipher,
		validator:     services.Validator{History: history},
		repo:          repo,
		sessionKey:    []byte(cfg.SessionKey),
		sessions:      make(map[string]session),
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

	return server.ListenAndServe()
}

type App struct {
	secureCookies bool
	cipher        *services.Cipher
	validator     services.Validator
	repo          *integrations.Repository
	sessionKey    []byte
	sessions      map[string]session
	sessionMu     sync.RWMutex
}

func (app *App) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", app.handleIndex)

	staticFiles, err := fs.Sub(web.Files, "static")
	if err != nil {
		log.Fatal(err)
	}

	mux.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.FS(staticFiles))))
	mux.HandleFunc("/api/register", app.handleRegister)
	mux.HandleFunc("/api/login", app.handleLogin)
	mux.HandleFunc("/api/logout", app.handleLogout)
	mux.Handle("/api/measurements", app.requireAuth(http.HandlerFunc(app.handleMeasurements)))
	mux.Handle("/api/me", app.requireAuth(http.HandlerFunc(app.handleMe)))

	return securityHeaders(mux)
}

func (a *App) collectLoop(client *integrations.ISSClient, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		raw, err := client.Fetch()
		if err == nil {
			err = a.store(raw)
		}

		if err != nil {
			log.Printf("ISS collection failed: %v", err)
		}

		<-ticker.C
	}
}

func (a *App) store(raw models.RawMeasurement) error {
	data, err := a.validator.Validate(raw)
	if err != nil {
		return err
	}

	encrypted, err := a.cipher.Encrypt(data)
	if err != nil {
		return err
	}

	return a.repo.SaveMeasurement(encrypted)
}
