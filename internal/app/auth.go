package app

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type session struct {
	UserID  int64
	Expires time.Time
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
	http.SetCookie(w, &http.Cookie{Name: "iss_session", Value: value, Path: "/", Expires: expires, HttpOnly: true, Secure: a.secureCookies, SameSite: http.SameSiteStrictMode})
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
