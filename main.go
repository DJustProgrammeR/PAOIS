package main

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"math"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	_ "github.com/go-sql-driver/mysql"
)

//go:embed web/*
var webFiles embed.FS

type Config struct {
	Addr, DatabaseDSN, EncryptionKey, SessionKey, APIURL string
	CollectEvery, RequestTimeout                         time.Duration
}
type App struct {
	db         *sql.DB
	cfg        Config
	aead       cipher.AEAD
	sessionKey []byte
	sessions   map[string]session
	sessionMu  sync.RWMutex
}
type session struct {
	UserID  int64
	Expires time.Time
}
type measurement struct {
	Timestamp time.Time `json:"timestamp"`
	Altitude  float64   `json:"altitude"`
	Longitude float64   `json:"longitude"`
	Latitude  float64   `json:"latitude"`
	Velocity  float64   `json:"velocity"`
}
type issResponse struct {
	Altitude  *float64 `json:"altitude"`
	Longitude *float64 `json:"longitude"`
	Latitude  *float64 `json:"latitude"`
	Velocity  *float64 `json:"velocity"`
	Timestamp int64    `json:"timestamp"`
}

func main() {
	cfg := Config{
		Addr:          env("APP_ADDR", ":8080"),
		DatabaseDSN:   env("DATABASE_DSN", "iss:iss-change-me@tcp(mysql:3306)/iss?parseTime=true&charset=utf8mb4&collation=utf8mb4_unicode_ci"),
		EncryptionKey: os.Getenv("DATA_ENCRYPTION_KEY"), SessionKey: os.Getenv("SESSION_KEY"),
		APIURL:       env("ISS_API_URL", "https://api.wheretheiss.at/v1/satellites/25544"),
		CollectEvery: durationEnv("COLLECT_INTERVAL", 2*time.Second), RequestTimeout: durationEnv("REQUEST_TIMEOUT", 8*time.Second),
	}
	if len(cfg.EncryptionKey) < 32 || len(cfg.SessionKey) < 32 {
		log.Fatal("DATA_ENCRYPTION_KEY and SESSION_KEY must each contain at least 32 characters")
	}
	block, err := aes.NewCipher(sha256Bytes([]byte(cfg.EncryptionKey)))
	if err != nil {
		log.Fatal(err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		log.Fatal(err)
	}
	db, err := openDatabase(cfg)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	if err := migrate(db); err != nil {
		log.Fatal(err)
	}
	app := &App{db: db, cfg: cfg, aead: aead, sessionKey: []byte(cfg.SessionKey), sessions: make(map[string]session)}
	go app.collectLoop()
	mux := http.NewServeMux()
	mux.HandleFunc("/", app.handleIndex)
	staticFiles, err := fs.Sub(webFiles, "web/static")
	if err != nil {
		log.Fatal(err)
	}
	mux.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.FS(staticFiles))))
	mux.HandleFunc("/api/register", app.handleRegister)
	mux.HandleFunc("/api/login", app.handleLogin)
	mux.HandleFunc("/api/logout", app.handleLogout)
	mux.Handle("/api/measurements", app.requireAuth(http.HandlerFunc(app.handleMeasurements)))
	mux.Handle("/api/me", app.requireAuth(http.HandlerFunc(app.handleMe)))
	server := &http.Server{Addr: cfg.Addr, Handler: securityHeaders(mux), ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 60 * time.Second}
	log.Printf("ISS dashboard listening on %s", cfg.Addr)
	log.Fatal(server.ListenAndServe())
}

func openDatabase(cfg Config) (*sql.DB, error) {
	var db *sql.DB
	var err error
	for i := 0; i < 30; i++ {
		db, err = sql.Open("mysql", cfg.DatabaseDSN)
		if err == nil {
			err = db.Ping()
		}
		if err == nil {
			db.SetMaxOpenConns(12)
			db.SetMaxIdleConns(4)
			db.SetConnMaxLifetime(5 * time.Minute)
			return db, nil
		}
		if db != nil {
			_ = db.Close()
		}
		log.Printf("database not ready (%d/30): %v", i+1, err)
		time.Sleep(time.Second)
	}
	return nil, fmt.Errorf("connect to MySQL: %w", err)
}

func migrate(db *sql.DB) error {
	_, err := db.Exec(`CREATE TABLE IF NOT EXISTS User (
		id BIGINT NOT NULL AUTO_INCREMENT, name VARCHAR(255) NOT NULL UNIQUE,
		password VARCHAR(255) NOT NULL, registration_time TIMESTAMP NULL DEFAULT CURRENT_TIMESTAMP,
		PRIMARY KEY (id)
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`)
	if err != nil {
		return err
	}
	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS Measurment (
		timestamp TIMESTAMP NOT NULL PRIMARY KEY,
		altitude_raw VARBINARY(512), altitude VARBINARY(512),
		longitude_raw VARBINARY(512), longitude VARBINARY(512),
		latitude_raw VARBINARY(512), latitude VARBINARY(512),
		velocity_raw VARBINARY(512), velocity VARBINARY(512)
	) ENGINE=InnoDB`)
	return err
}

func (a *App) collectLoop() {
	client := &http.Client{Timeout: a.cfg.RequestTimeout}
	ticker := time.NewTicker(a.cfg.CollectEvery)
	defer ticker.Stop()
	for {
		if err := a.collectOnce(client); err != nil {
			log.Printf("ISS collection failed: %v", err)
		}
		<-ticker.C
	}
}
func (a *App) collectOnce(client *http.Client) error {
	ctx, cancel := context.WithTimeout(context.Background(), a.cfg.RequestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.cfg.APIURL, nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("ISS API returned %s", resp.Status)
	}
	var raw issResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&raw); err != nil {
		return err
	}
	if raw.Timestamp <= 0 {
		return errors.New("ISS API response contained an invalid timestamp")
	}
	ts := time.Unix(raw.Timestamp, 0).UTC().Truncate(time.Second)
	fields := []struct {
		name string
		raw  *float64
	}{{"altitude", raw.Altitude}, {"longitude", raw.Longitude}, {"latitude", raw.Latitude}, {"velocity", raw.Velocity}}
	values := make([]float64, len(fields))
	rawValues := make([]any, len(fields))
	for i, f := range fields {
		if f.raw != nil && finite(*f.raw) {
			values[i] = *f.raw
			rawCipher, e := a.seal(*f.raw)
			if e != nil {
				return e
			}
			rawValues[i] = rawCipher
		} else {
			values[i], err = a.averageHistorical(f.name)
			if err != nil {
				return fmt.Errorf("missing %s and no history is available: %w", f.name, err)
			}
		}
	}
	if values[0] < 100 || values[0] > 1000 || values[1] < -180 || values[1] > 180 || values[2] < -90 || values[2] > 90 || values[3] < 0 || values[3] > 50000 {
		return errors.New("ISS API response contained out-of-range measurements")
	}
	sealed := make([][]byte, len(values))
	for i, v := range values {
		sealed[i], err = a.seal(v)
		if err != nil {
			return err
		}
	}
	stored := make([]any, 9)
	stored[0] = ts
	for i := range values {
		stored[i*2+1] = rawValues[i]
		stored[(i+1)*2] = sealed[i]
	}
	_, err = a.db.Exec(`INSERT INTO Measurment (timestamp,altitude_raw,altitude,longitude_raw,longitude,latitude_raw,latitude,velocity_raw,velocity) VALUES (?,?,?,?,?,?,?,?,?) ON DUPLICATE KEY UPDATE altitude_raw=VALUES(altitude_raw),altitude=VALUES(altitude),longitude_raw=VALUES(longitude_raw),longitude=VALUES(longitude),latitude_raw=VALUES(latitude_raw),latitude=VALUES(latitude),velocity_raw=VALUES(velocity_raw),velocity=VALUES(velocity)`, stored...)
	return err
}
func (a *App) averageHistorical(field string) (float64, error) {
	column := map[string]string{"altitude": "altitude", "longitude": "longitude", "latitude": "latitude", "velocity": "velocity"}[field]
	if column == "" {
		return 0, errors.New("unknown measurement field")
	}
	rows, err := a.db.Query("SELECT " + column + " FROM Measurment WHERE " + column + " IS NOT NULL ORDER BY timestamp DESC LIMIT 20")
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	var total float64
	var count int
	for rows.Next() {
		var encrypted []byte
		if err := rows.Scan(&encrypted); err != nil {
			return 0, err
		}
		v, err := a.unseal(encrypted)
		if err != nil {
			return 0, err
		}
		total += v
		count++
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	if count == 0 {
		return 0, errors.New("no previous measurements")
	}
	return total / float64(count), nil
}
func (a *App) seal(v float64) ([]byte, error) {
	plain := []byte(strconv.FormatFloat(v, 'f', 6, 64))
	nonce := make([]byte, a.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return a.aead.Seal(nonce, nonce, plain, nil), nil
}
func (a *App) unseal(v []byte) (float64, error) {
	n := a.aead.NonceSize()
	if len(v) < n {
		return 0, errors.New("invalid encrypted measurement")
	}
	b, err := a.aead.Open(nil, v[:n], v[n:], nil)
	if err != nil {
		return 0, err
	}
	return strconv.ParseFloat(string(b), 64)
}

func (a *App) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.Error(w, "Страница не найдена.", http.StatusNotFound)
		return
	}
	data, err := webFiles.ReadFile("web/index.html")
	if err != nil {
		http.Error(w, "Панель телеметрии недоступна.", 500)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(data)
}
func (a *App) handleRegister(w http.ResponseWriter, r *http.Request) {
	if !method(w, r, http.MethodPost) {
		return
	}
	var in struct {
		Name     string `json:"name"`
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if len(in.Name) < 3 || len(in.Name) > 255 || len(in.Password) < 10 || len(in.Password) > 200 {
		http.Error(w, "Имя пользователя должно содержать от 3 до 255 символов, а пароль — от 10 до 200.", 400)
		return
	}
	hash, err := hashPassword(in.Password)
	if err != nil {
		http.Error(w, "Не удалось защитить пароль.", 500)
		return
	}
	res, err := a.db.Exec("INSERT INTO User (name,password,registration_time) VALUES (?,?,UTC_TIMESTAMP())", in.Name, hash)
	if err != nil {
		http.Error(w, "Не удалось создать аккаунт. Возможно, это имя пользователя уже занято.", 409)
		return
	}
	id, err := res.LastInsertId()
	if err != nil {
		http.Error(w, "Аккаунт создан, но начать сеанс не удалось.", 500)
		return
	}
	a.newSession(w, id)
	writeJSON(w, 201, map[string]any{"name": in.Name})
}
func (a *App) handleLogin(w http.ResponseWriter, r *http.Request) {
	if !method(w, r, http.MethodPost) {
		return
	}
	var in struct {
		Name     string `json:"name"`
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	var id int64
	var encoded string
	err := a.db.QueryRow("SELECT id,password FROM User WHERE name=?", strings.TrimSpace(in.Name)).Scan(&id, &encoded)
	if err != nil || !verifyPassword(encoded, in.Password) {
		http.Error(w, "Неверное имя пользователя или пароль.", 401)
		return
	}
	a.newSession(w, id)
	writeJSON(w, 200, map[string]bool{"authenticated": true})
}
func (a *App) handleLogout(w http.ResponseWriter, r *http.Request) {
	if !method(w, r, http.MethodPost) {
		return
	}
	if c, err := r.Cookie("iss_session"); err == nil {
		a.sessionMu.Lock()
		delete(a.sessions, c.Value)
		a.sessionMu.Unlock()
	}
	http.SetCookie(w, &http.Cookie{Name: "iss_session", Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: secureCookies(), SameSite: http.SameSiteStrictMode})
	w.WriteHeader(204)
}
func (a *App) handleMe(w http.ResponseWriter, r *http.Request) {
	id, _ := a.userID(r)
	var name string
	if err := a.db.QueryRow("SELECT name FROM User WHERE id=?", id).Scan(&name); err != nil {
		http.Error(w, "Пользователь не найден.", 404)
		return
	}
	writeJSON(w, 200, map[string]string{"name": name})
}
func (a *App) handleMeasurements(w http.ResponseWriter, r *http.Request) {
	if !method(w, r, http.MethodGet) {
		return
	}
	now := time.Now().UTC()
	from := now.Add(-24 * time.Hour)
	if s := r.URL.Query().Get("from"); s != "" {
		t, err := time.Parse(time.RFC3339, s)
		if err != nil {
			http.Error(w, "Укажите время начала (from) в формате RFC 3339.", 400)
			return
		}
		from = t.UTC()
	}
	if s := r.URL.Query().Get("to"); s != "" {
		t, err := time.Parse(time.RFC3339, s)
		if err != nil {
			http.Error(w, "Укажите время окончания (to) в формате RFC 3339.", 400)
			return
		}
		now = t.UTC()
	}
	if from.After(now) || now.Sub(from) > 366*24*time.Hour {
		http.Error(w, "Выберите период не более 366 дней.", 400)
		return
	}
	rows, err := a.db.Query(`SELECT timestamp,altitude,longitude,latitude,velocity FROM Measurment WHERE timestamp>=? AND timestamp<=? ORDER BY timestamp`, from, now)
	if err != nil {
		http.Error(w, "Не удалось прочитать измерения.", 500)
		return
	}
	defer rows.Close()
	items := make([]measurement, 0)
	for rows.Next() {
		var ts time.Time
		var al, lo, la, ve []byte
		if err := rows.Scan(&ts, &al, &lo, &la, &ve); err != nil {
			http.Error(w, "Не удалось прочитать измерения.", 500)
			return
		}
		values := make([]float64, 4)
		for i, b := range [][]byte{al, lo, la, ve} {
			values[i], err = a.unseal(b)
			if err != nil {
				http.Error(w, "Не удалось расшифровать сохранённые данные.", 500)
				return
			}
		}
		items = append(items, measurement{ts.UTC(), values[0], values[1], values[2], values[3]})
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "Не удалось прочитать измерения.", 500)
		return
	}
	writeJSON(w, 200, items)
}

func (a *App) newSession(w http.ResponseWriter, id int64) {
	token := make([]byte, 32)
	if _, err := rand.Read(token); err != nil {
		http.Error(w, "Не удалось начать сеанс.", 500)
		return
	}
	raw := base64.RawURLEncoding.EncodeToString(token)
	mac := hmac.New(sha256.New, a.sessionKey)
	mac.Write([]byte(raw))
	value := raw + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	expires := time.Now().Add(24 * time.Hour)
	a.sessionMu.Lock()
	for k, s := range a.sessions {
		if time.Now().After(s.Expires) {
			delete(a.sessions, k)
		}
	}
	a.sessions[value] = session{id, expires}
	a.sessionMu.Unlock()
	http.SetCookie(w, &http.Cookie{Name: "iss_session", Value: value, Path: "/", Expires: expires, HttpOnly: true, Secure: secureCookies(), SameSite: http.SameSiteStrictMode})
}
func (a *App) userID(r *http.Request) (int64, bool) {
	c, err := r.Cookie("iss_session")
	if err != nil {
		return 0, false
	}
	parts := strings.Split(c.Value, ".")
	if len(parts) != 2 {
		return 0, false
	}
	provided, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return 0, false
	}
	mac := hmac.New(sha256.New, a.sessionKey)
	mac.Write([]byte(parts[0]))
	if !hmac.Equal(provided, mac.Sum(nil)) {
		return 0, false
	}
	a.sessionMu.RLock()
	s, ok := a.sessions[c.Value]
	a.sessionMu.RUnlock()
	if !ok || time.Now().After(s.Expires) {
		return 0, false
	}
	return s.UserID, true
}
func (a *App) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := a.userID(r); !ok {
			http.Error(w, "Войдите в аккаунт.", 401)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func hashPassword(password string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	sum := pbkdf2([]byte(password), salt, 210000, 32)
	return fmt.Sprintf("pbkdf2-sha256$210000$%s$%s", base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(sum)), nil
}
func verifyPassword(encoded, password string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 4 || parts[0] != "pbkdf2-sha256" {
		return false
	}
	iterations, err := strconv.Atoi(parts[1])
	if err != nil || iterations < 100000 || iterations > 1000000 {
		return false
	}
	salt, e1 := base64.RawStdEncoding.DecodeString(parts[2])
	expected, e2 := base64.RawStdEncoding.DecodeString(parts[3])
	if e1 != nil || e2 != nil || len(salt) != 16 || len(expected) != 32 {
		return false
	}
	actual := pbkdf2([]byte(password), salt, iterations, len(expected))
	return hmac.Equal(actual, expected)
}
func pbkdf2(password, salt []byte, iterations, keyLen int) []byte {
	out := make([]byte, 0, keyLen)
	for block := uint32(1); len(out) < keyLen; block++ {
		mac := hmac.New(sha256.New, password)
		mac.Write(salt)
		mac.Write([]byte{byte(block >> 24), byte(block >> 16), byte(block >> 8), byte(block)})
		u := mac.Sum(nil)
		t := append([]byte(nil), u...)
		for i := 1; i < iterations; i++ {
			mac = hmac.New(sha256.New, password)
			mac.Write(u)
			u = mac.Sum(nil)
			for j := range t {
				t[j] ^= u[j]
			}
		}
		out = append(out, t...)
	}
	return out[:keyLen]
}
func method(w http.ResponseWriter, r *http.Request, want string) bool {
	if r.Method != want {
		w.Header().Set("Allow", want)
		http.Error(w, "Метод запроса не поддерживается.", 405)
		return false
	}
	return true
}
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		http.Error(w, "Некорректный запрос в формате JSON.", 400)
		return false
	}
	return true
}
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self' https://cdn.jsdelivr.net; style-src 'self'; img-src 'self' data:; connect-src 'self'; object-src 'none'; base-uri 'self'; frame-ancestors 'none'")
		next.ServeHTTP(w, r)
	})
}
func secureCookies() bool {
	return strings.EqualFold(os.Getenv("COOKIE_SECURE"), "true") || strings.EqualFold(os.Getenv("APP_ENV"), "production")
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
func finite(v float64) bool       { return !math.IsNaN(v) && !math.IsInf(v, 0) }
func sha256Bytes(v []byte) []byte { x := sha256.Sum256(v); return x[:] }
