package app

import (
	"PAOIS/integrations"
	"PAOIS/internal/domain/models"
	"PAOIS/web"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
)

func (a *App) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.Error(w, "Страница не найдена.", http.StatusNotFound)

		return
	}

	data, err := web.Files.ReadFile("index.html")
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

	id, err := a.repo.CreateUser(models.User{Name: in.Name, PasswordHash: hash})
	if errors.Is(err, integrations.ErrUserID) {
		http.Error(w, "Аккаунт создан, но начать сеанс не удалось.", 500)

		return
	}

	if err != nil {
		http.Error(w, "Не удалось создать аккаунт. Возможно, это имя пользователя уже занято.", 409)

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

	user, err := a.repo.Credentials(strings.TrimSpace(in.Name))
	if err != nil || !verifyPassword(user.PasswordHash, in.Password) {
		http.Error(w, "Неверное имя пользователя или пароль.", 401)

		return
	}

	a.newSession(w, user.ID)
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

	http.SetCookie(w, &http.Cookie{Name: "iss_session", Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: a.secureCookies, SameSite: http.SameSiteStrictMode})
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

	stored, err := a.repo.Measurements(from, now)
	if err != nil {
		http.Error(w, "Не удалось прочитать измерения.", 500)

		return
	}

	items := make([]models.Measurement, 0, len(stored))
	for _, record := range stored {
		item, err := a.cipher.Decrypt(record)
		if err != nil {
			http.Error(w, "Не удалось расшифровать сохранённые данные.", 500)

			return
		}

		items = append(items, item)
	}

	writeJSON(w, 200, items)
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
