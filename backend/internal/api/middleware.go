package api

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"github.com/oyins/oddsvault/backend/internal/auth"
	"github.com/oyins/oddsvault/backend/internal/store"
)

type ctxKey int

const ctxKeyRequestID ctxKey = iota

// requestIDFrom returns the request id, if the middleware ran.
func requestIDFrom(ctx context.Context) string {
	if v, ok := ctx.Value(ctxKeyRequestID).(string); ok {
		return v
	}
	return ""
}

func (s *Server) requestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-Request-ID")
		if id == "" || len(id) > 128 {
			var b [8]byte
			if _, err := rand.Read(b[:]); err == nil {
				id = hex.EncodeToString(b[:])
			} else {
				id = "unknown"
			}
		}
		w.Header().Set("X-Request-ID", id)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKeyRequestID, id)))
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
	bytes  int
}

func (r *statusRecorder) WriteHeader(code int) {
	if r.status == 0 {
		r.status = code
	}
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Write(b []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	n, err := r.ResponseWriter.Write(b)
	r.bytes += n
	return n, err
}

func (s *Server) accessLog(next http.Handler) http.Handler {
	logger := s.logger()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w}
		next.ServeHTTP(rec, r)
		if rec.status == 0 {
			rec.status = http.StatusOK
		}
		logger.InfoContext(r.Context(), "http request",
			slog.String("method", r.Method),
			slog.String("path", r.URL.Path),
			slog.Int("status", rec.status),
			slog.Int("bytes", rec.bytes),
			slog.Duration("duration", time.Since(start)),
			slog.String("request_id", requestIDFrom(r.Context())),
			slog.String("remote_addr", r.RemoteAddr),
		)
	})
}

// journalAuth guards the personal journal. A signed-in user session is the
// normal way in; the configured journal token stays valid for scripts and
// imports, so a tool that has no user account can still run.
//
// The tunnel URL is public, so the Pages proxy cannot be the only gate: the
// browser sends the user's bearer token, and a direct call without one is
// refused here.
//
// CORS origins only control browser cross-origin reads; they never grant
// journal access. Every request must carry a valid bearer token.
func (s *Server) journalAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		const prefix = "Bearer "
		header := r.Header.Get("Authorization")
		if strings.HasPrefix(header, prefix) {
			token := strings.TrimSpace(strings.TrimPrefix(header, prefix))
			if token != "" {
				if s.journalToken != "" && subtle.ConstantTimeCompare(
					[]byte(token),
					[]byte(s.journalToken),
				) == 1 {
					next(w, r)
					return
				}
				if s.pool != nil {
					if _, err := store.NewImporter(s.pool, s.log).UserBySession(r.Context(), auth.TokenHash(token)); err == nil {
						next(w, r)
						return
					}
				}
			}
		}

		w.Header().Set("WWW-Authenticate", `Bearer realm="journal"`)
		writeError(w, r, http.StatusUnauthorized, "unauthorized",
			"sign in to read the journal")
	}
}

// superadminAuth allows only a signed-in superadmin. Unlike journalAuth it
// never accepts the shared journal token, so the upload surface cannot be
// reached by scripts or other accounts.
func (s *Server) superadminAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// An unauthenticated request is 401 even when the database is not
		// configured; only a presented credential needs the pool to verify.
		if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
			w.Header().Set("WWW-Authenticate", `Bearer realm="journal"`)
			writeError(w, r, http.StatusUnauthorized, "unauthorized",
				"sign in to continue")
			return
		}
		if s.pool == nil {
			writeError(w, r, http.StatusServiceUnavailable, "not_ready", "database is not configured")
			return
		}
		user, _, ok := s.bearerUser(r)
		if !ok {
			w.Header().Set("WWW-Authenticate", `Bearer realm="journal"`)
			writeError(w, r, http.StatusUnauthorized, "unauthorized",
				"sign in to continue")
			return
		}
		if user.Role != "superadmin" {
			writeError(w, r, http.StatusForbidden, "forbidden",
				"superadmin access required")
			return
		}
		next(w, r)
	}
}

// cors grants browser reads only to explicitly configured origins.
//
// It exists for `next dev`, where the browser loads the UI from :3000 and calls
// the API on :8080 directly. The deployed site is served by Cloudflare Pages,
// which proxies `/svc/*` on the same origin, so production normally configures
// no origins at all and this middleware passes requests straight through.
func (s *Server) cors(next http.Handler) http.Handler {
	if len(s.corsOrigins) == 0 {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		_, allowed := s.corsOrigins[origin]

		if origin != "" && allowed {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Add("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Methods", "GET, HEAD, POST, PATCH, DELETE, OPTIONS")
			// Authorization is needed by the user-token API calls, which the
			// browser preflights because the header is not a CORS-safelisted one.
			w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-Request-ID")
			w.Header().Set("Access-Control-Max-Age", "600")
		}

		if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
			if origin == "" || !allowed {
				http.Error(w, "origin not allowed", http.StatusForbidden)
				return
			}
			w.WriteHeader(http.StatusNoContent)
			return
		}

		next.ServeHTTP(w, r)
	})
}

func (s *Server) recoverer(next http.Handler) http.Handler {
	logger := s.logger()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				logger.ErrorContext(r.Context(), "panic recovered",
					slog.Any("panic", rec),
					slog.String("stack", string(debug.Stack())),
					slog.String("request_id", requestIDFrom(r.Context())),
				)
				writeError(w, r, http.StatusInternalServerError, "internal_error", "internal server error")
			}
		}()
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeError(w http.ResponseWriter, r *http.Request, status int, code, message string) {
	writeJSON(w, status, map[string]any{
		"error": map[string]string{
			"code":       code,
			"message":    message,
			"request_id": requestIDFrom(r.Context()),
		},
	})
}

// methodNotAllowed answers a known path called with an unsupported method.
func methodNotAllowed(allowed ...string) http.HandlerFunc {
	allow := ""
	for i, m := range allowed {
		if i > 0 {
			allow += ", "
		}
		allow += m
	}
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Allow", allow)
		writeError(w, r, http.StatusMethodNotAllowed, "method_not_allowed",
			r.Method+" is not supported for "+r.URL.Path)
	}
}
