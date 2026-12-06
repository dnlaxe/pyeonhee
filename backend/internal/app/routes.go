package app

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/cors"
)

// NewRouter builds the HTTP API handler with method-aware routes, optional CORS
// middleware, panic recovery, and debug-level request logging.
func (a *App) NewRouter() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/listings", a.listListings)

	mux.HandleFunc("GET /api/jobs/{id}", a.getJob)
	mux.HandleFunc("GET /api/services/{id}", a.getService)
	mux.HandleFunc("GET /api/market/{id}", a.getMarket)

	mux.HandleFunc("POST /api/jobs", a.createJob)
	mux.HandleFunc("POST /api/market", a.createMarket)
	mux.HandleFunc("POST /api/services", a.createService)
	mux.HandleFunc("POST /api/listings/publish", a.publishListing)
	mux.HandleFunc("POST /api/listings/manage", a.manageListing)
	mux.HandleFunc("POST /api/listings/takedown", a.takedownListing)

	mux.HandleFunc("POST /api/payments/checkout", a.checkout)
	mux.HandleFunc("POST /api/payments/confirm", a.confirmPayment)

	mux.HandleFunc("POST /api/contact", a.contact)
	mux.HandleFunc("POST /api/report", a.report)

	var h http.Handler = mux
	if len(a.corsOrigins) > 0 {
		h = cors.Handler(cors.Options{
			AllowedOrigins: a.corsOrigins,
			AllowedMethods: []string{"GET", "POST", "OPTIONS"},
			AllowedHeaders: []string{"Accept", "Content-Type"},
			MaxAge:         300,
		})(h)
	}
	h = a.recoverMiddleware(h)
	h = a.requestLogMiddleware(h)
	return h
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func (a *App) requestLogMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !a.log.Enabled(r.Context(), slog.LevelDebug) {
			next.ServeHTTP(w, r)
			return
		}
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r)
		a.log.DebugContext(r.Context(), "http request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", sw.status,
			"duration_ms", time.Since(start).Milliseconds(),
		)
	})
}

func (a *App) recoverMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				a.log.ErrorContext(r.Context(), "panic recovered",
					"method", r.Method,
					"path", r.URL.Path,
					"panic", rec,
				)
				http.Error(w, "internal error", http.StatusInternalServerError)
			}
		}()
		next.ServeHTTP(w, r)
	})
}
