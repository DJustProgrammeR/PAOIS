package main

import (
	"PAOIS/integrations"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed web/*
var webFiles embed.FS

type App struct {
	repo       *integrations.Repository
	sessionKey []byte
	sessions   map[string]session
	sessionMu  sync.RWMutex
}

type session struct {
	UserID  int64
	Expires time.Time
}

func (app *App) routes() http.Handler {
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

	return securityHeaders(mux)
}

func (a *App) collectLoop(client *integrations.ISSClient, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		raw, err := client.Fetch()
		if err == nil {
			err = a.repo.SaveMeasurement(raw)
		}
		if err != nil {
			log.Printf("ISS collection failed: %v", err)
		}
		<-ticker.C
	}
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
	res, err := a.repo.CreateUser(in.Name, hash)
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
	id, encoded, err := a.repo.Credentials(strings.TrimSpace(in.Name))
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
	name, err := a.repo.Username(id)
	if err != nil {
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
	items, err := a.repo.Measurements(from, now)
	if errors.Is(err, integrations.ErrDecrypt) {
		http.Error(w, "Не удалось расшифровать сохранённые данные.", 500)
		return
	}
	if err != nil {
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
