package main

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"strings"
	"time"
)

// envOr returns the environment variable value or a fallback.
func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// newProxy creates a reverse proxy that streams immediately (required for SSE).
func newProxy(rawURL string) *httputil.ReverseProxy {
	target, err := url.Parse(rawURL)
	if err != nil {
		slog.Error("invalid upstream URL", "url", rawURL, "err", err)
		os.Exit(1)
	}
	p := httputil.NewSingleHostReverseProxy(target)
	p.FlushInterval = -1 // flush each chunk immediately — required for LLM SSE streaming
	p.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		slog.Error("upstream error", "url", rawURL, "path", r.URL.Path, "err", err)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadGateway)
		fmt.Fprintf(w, `{"error":{"message":"upstream unavailable","type":"gateway_error"}}`)
	}
	return p
}

// --- middleware ---

type ctxKey struct{ name string }

var reqIDKey = ctxKey{"req_id"}

func withRequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-Request-Id")
		if id == "" {
			id = fmt.Sprintf("%016x", rand.Uint64())
		}
		w.Header().Set("X-Request-Id", id)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), reqIDKey, id)))
	})
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (sw *statusWriter) WriteHeader(code int) {
	sw.status = code
	sw.ResponseWriter.WriteHeader(code)
}

func (sw *statusWriter) Unwrap() http.ResponseWriter { return sw.ResponseWriter }

func withLogging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r)
		slog.Info("request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", sw.status,
			"ms", time.Since(start).Milliseconds(),
			"req_id", r.Context().Value(reqIDKey),
		)
	})
}

// withCtrlAuth guards the control plane (/ctrl/*), which can start and stop
// container stacks via the controller manager. It fails closed: if the token is
// empty the control plane is disabled entirely (503); otherwise a matching
// Bearer token is required (401). This does not touch the model proxies, so
// LLM/OCR/audio clients are unaffected.
func withCtrlAuth(token string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if token == "" {
				writeGatewayError(w, http.StatusServiceUnavailable,
					"control plane disabled: set GATEWAY_CTRL_TOKEN")
				return
			}
			if !validBearer(r.Header.Get("Authorization"), token) {
				writeGatewayError(w, http.StatusUnauthorized,
					"control plane requires a valid bearer token")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// validBearer reports whether the Authorization header carries the expected
// token, compared in constant time.
func validBearer(header, token string) bool {
	const prefix = "Bearer "
	if len(header) <= len(prefix) || !strings.EqualFold(header[:len(prefix)], prefix) {
		return false
	}
	got := header[len(prefix):]
	return subtle.ConstantTimeCompare([]byte(got), []byte(token)) == 1
}

func writeGatewayError(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	fmt.Fprintf(w, `{"error":{"message":%q,"type":"gateway_auth"}}`, msg) //nolint:errcheck
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Request-Id")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// chain wraps h with middlewares applied outermost-first.
func chain(h http.Handler, mw ...func(http.Handler) http.Handler) http.Handler {
	for i := len(mw) - 1; i >= 0; i-- {
		h = mw[i](h)
	}
	return h
}

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))

	litellmURL := envOr("LITELLM_URL", "http://litellm:4000")
	ocrAPIURL := envOr("OCR_API_URL", "http://ocr-api:8003")
	audioAPIURL := envOr("AUDIO_API_URL", "http://audio:8093")
	controllerURL := envOr("CONTROLLER_URL", "http://controller:8090")
	addr := envOr("LISTEN_ADDR", ":8080")
	ctrlToken := os.Getenv("GATEWAY_CTRL_TOKEN")

	llmProxy := newProxy(litellmURL)
	ocrProxy := newProxy(ocrAPIURL)
	audioProxy := newProxy(audioAPIURL)
	controllerProxy := newProxy(controllerURL)

	mux := http.NewServeMux()

	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{ //nolint:errcheck
			"status":  "ok",
			"service": "aistack-gateway",
		})
	})

	// Image generation/editing is handled out-of-band by ComfyUI
	// (comfyui.ol1n.com), not through this gateway.

	// Stack controller — POST /ctrl/activate?model=lab|ocr|swarm|tune, GET /ctrl/status, …
	// Guarded: this can start/stop container stacks, so it requires GATEWAY_CTRL_TOKEN.
	mux.Handle("/ctrl/", withCtrlAuth(ctrlToken)(http.StripPrefix("/ctrl", controllerProxy)))

	// OCR
	mux.Handle("/v1/ocr", ocrProxy)
	mux.Handle("/v1/ocr/", ocrProxy)

	// Audio — hudba a SFX generované lokálně (ACE-Step / MOSS-SoundEffect).
	mux.Handle("/v1/audio", audioProxy)
	mux.Handle("/v1/audio/", audioProxy)

	// ElevenLabs-kompatibilní shim. Klient přepne base URL a jinak nemění nic;
	// existuje jen pro přechodové období, nový kód má mířit na /v1/audio/*.
	mux.Handle("/v1/sound-generation", audioProxy)
	mux.Handle("/v1/music/", audioProxy)

	// LLM — OpenAI-compatible: /v1/chat/completions, /v1/completions, /v1/models, …
	mux.Handle("/v1/", llmProxy)
	mux.Handle("/", llmProxy)

	srv := &http.Server{
		Addr:         addr,
		Handler:      chain(mux, withRequestID, withLogging, withCORS),
		ReadTimeout:  0, // disabled — LLM streaming and image generation can take minutes
		WriteTimeout: 0,
		IdleTimeout:  120 * time.Second,
	}

	slog.Info("aistack gateway ready",
		"addr", addr,
		"llm", litellmURL,
		"ocr", ocrAPIURL,
		"audio", audioAPIURL,
		"controller", controllerURL,
		"ctrl_auth", ctrlToken != "",
	)
	if ctrlToken == "" {
		slog.Warn("GATEWAY_CTRL_TOKEN is not set — the control plane (/ctrl/*) is disabled")
	}

	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		slog.Error("server error", "err", err)
		os.Exit(1)
	}
}
