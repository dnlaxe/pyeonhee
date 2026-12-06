package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/dnlaxe/pyeonhee/backend/internal/botcheck"
)

const maxListingBodyBytes = 1 << 16

func (a *App) writeJSON(ctx context.Context, w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		a.log.ErrorContext(ctx, "write response failed", "err", err)
	}
}

func (a *App) writeInternalError(ctx context.Context, w http.ResponseWriter, op string, err error) {
	a.log.ErrorContext(ctx, "internal error", "op", op, "err", err)
	http.Error(w, "internal error", http.StatusInternalServerError)
}

func (a *App) writeBotCheckError(ctx context.Context, w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, botcheck.ErrFailed):
		http.Error(w, "bot check failed", http.StatusUnauthorized)
	case errors.Is(err, botcheck.ErrNotConfigured):
		http.Error(w, "bot check is not configured", http.StatusServiceUnavailable)
	default:
		a.writeInternalError(ctx, w, "bot check", err)
	}
}

func (a *App) writeValidationErrors(ctx context.Context, w http.ResponseWriter, errs map[string]string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusBadRequest)
	if err := json.NewEncoder(w).Encode(map[string]any{"errors": errs}); err != nil {
		a.log.ErrorContext(ctx, "write validation errors failed", "err", err)
	}
}

func writeDecodeError(w http.ResponseWriter, err error) {
	if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
		http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
		return
	}
	http.Error(w, "invalid json body", http.StatusBadRequest)
}
