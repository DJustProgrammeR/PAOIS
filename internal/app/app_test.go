package app

import (
	"net/http/httptest"
	"testing"
)

func TestRoutes(t *testing.T) {
	handler := (&App{}).routes()

	for path, status := range map[string]int{"/": 200, "/static/app.js": 200, "/static/style.css": 200, "/api/me": 401, "/api/measurements": 401} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest("GET", path, nil))

		if w.Code != status || w.Body.Len() == 0 {
			t.Errorf("%s: status %d, body size %d", path, w.Code, w.Body.Len())
		}
	}
}
