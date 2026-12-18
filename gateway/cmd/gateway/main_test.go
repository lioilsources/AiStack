package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestValidBearer(t *testing.T) {
	const tok = "s3cr3t-token"
	cases := []struct {
		header string
		want   bool
	}{
		{"Bearer " + tok, true},
		{"bearer " + tok, true}, // scheme is case-insensitive
		{"Bearer wrong", false},
		{"Bearer ", false},
		{tok, false}, // missing scheme
		{"", false},
		{"Basic " + tok, false},
	}
	for _, c := range cases {
		if got := validBearer(c.header, tok); got != c.want {
			t.Errorf("validBearer(%q) = %v, want %v", c.header, got, c.want)
		}
	}
}

func TestWithCtrlAuth(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	t.Run("no token configured fails closed", func(t *testing.T) {
		called := false
		h := withCtrlAuth("")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			called = true
		}))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("POST", "/activate", nil))
		if rec.Code != http.StatusServiceUnavailable {
			t.Errorf("status = %d, want 503", rec.Code)
		}
		if called {
			t.Error("next handler was called despite disabled control plane")
		}
	})

	t.Run("token set, missing or wrong header is rejected", func(t *testing.T) {
		h := withCtrlAuth("good")(ok)
		for _, hdr := range []string{"", "Bearer bad", "good"} {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest("POST", "/activate", nil)
			if hdr != "" {
				req.Header.Set("Authorization", hdr)
			}
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusUnauthorized {
				t.Errorf("header %q: status = %d, want 401", hdr, rec.Code)
			}
		}
	})

	t.Run("correct token passes through", func(t *testing.T) {
		h := withCtrlAuth("good")(ok)
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("POST", "/activate", nil)
		req.Header.Set("Authorization", "Bearer good")
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Errorf("status = %d, want 200", rec.Code)
		}
	})
}
