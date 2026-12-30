package api_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/guhansattanathan/LifelineLB/internal/control/api"
)

func checkError(t *testing.T, w *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	var body struct {
		Error struct{ Code, Message string }
	}
	if w.Code != status || w.Header().Get("Content-Type") != "application/json" || json.Unmarshal(w.Body.Bytes(), &body) != nil || body.Error.Code != code || body.Error.Message == "" {
		t.Fatalf("unexpected response %d %s", w.Code, w.Body)
	}
}

func TestRoutes(t *testing.T) {
	srv := api.NewServer()
	if srv.Addr != "127.0.0.1:9090" {
		t.Fatal(srv.Addr)
	}
	for _, tc := range []struct {
		method, path string
		status       int
		code         string
	}{
		{"GET", "/api/v1/health", 200, ""},
		{"POST", "/api/v1/health", 405, "method_not_allowed"},
		{"GET", "/api/v1/settings", 404, "not_found"},
		{"GET", "/api/v2/health", 404, "not_found"},
	} {
		w := httptest.NewRecorder()
		srv.Handler.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
		if w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Fatal(w.Header())
		}
		if tc.status == 405 && w.Header().Get("Allow") != "GET, HEAD" {
			t.Fatal(w.Header())
		}
		if tc.code != "" {
			checkError(t, w, tc.status, tc.code)
		} else if w.Code != 200 || w.Body.String() != `{"status":"ok"}` || w.Header().Get("Content-Type") != "application/json" {
			t.Fatal(w)
		}
	}
}

func TestReadJSON(t *testing.T) {
	for _, tc := range []struct {
		body, media string
		status      int
		code        string
	}{
		{`{"name":"test"}`, "application/json; charset=utf-8", 200, ""},
		{"{}", "text/plain", 415, "unsupported_media_type"},
		{"", "application/json", 400, "invalid_json"},
		{"null", "application/json", 400, "invalid_json"},
		{"{", "application/json", 400, "invalid_json"},
		{"{} {}", "application/json", 400, "invalid_json"},
		{`{"unknown":true}`, "application/json", 400, "invalid_json"},
		{strings.Repeat(" ", 1<<20) + "{}", "application/json", 413, "body_too_large"},
	} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tc.body))
		r.Header.Set("Content-Type", tc.media)
		var dst struct{ Name string }
		ok := api.ReadJSON(w, r, &dst)
		if tc.status == 200 {
			if !ok || dst.Name != "test" {
				t.Fatal(dst)
			}
		} else {
			if ok {
				t.Fatal("accepted invalid request")
			}
			checkError(t, w, tc.status, tc.code)
		}
	}
}

func TestResponseEncodingFailure(t *testing.T) {
	w := httptest.NewRecorder()
	api.WriteJSON(w, 200, make(chan int))
	checkError(t, w, 500, "internal_error")
}
