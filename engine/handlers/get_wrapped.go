package handlers

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/utils"
)

const (
	// wrappedLiveConcurrency limits live Wrapped generation per instance.
	wrappedLiveConcurrency = 2
	wrappedLiveTimeout     = 60 * time.Second
)

func GetWrappedHandler(store db.WrappedStore) http.HandlerFunc {
	return getWrappedHandler(store, wrappedLiveTimeout)
}

func getWrappedHandler(store db.WrappedStore, timeout time.Duration) http.HandlerFunc {
	active := make(chan struct{}, wrappedLiveConcurrency)
	return func(w http.ResponseWriter, r *http.Request) {
		loc := parseTZ(r)
		now := time.Now().In(loc)
		params := r.URL.Query()
		year := now.Year()
		if raw := params.Get("year"); raw != "" {
			parsed, err := strconv.Atoi(raw)
			if err != nil || parsed < 1 || parsed > year {
				utils.WriteError(w, "invalid calendar year", http.StatusBadRequest)
				return
			}
			year = parsed
		}
		rankBy := params.Get("rank_by")
		switch rankBy {
		case "":
			rankBy = "plays"
		case "plays", "time":
		default:
			utils.WriteError(w, "invalid ranking metric", http.StatusBadRequest)
			return
		}

		select {
		case active <- struct{}{}:
			defer func() { <-active }()
		default:
			w.Header().Set("Retry-After", "5")
			utils.WriteError(w, "Wrapped generation is busy. Try again shortly.", http.StatusTooManyRequests)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), timeout)
		defer cancel()

		period := db.NewWrappedPeriod(year, loc, now)
		period.MetadataSource = activeProfileSource()
		report, err := store.GetWrappedYear(ctx, period, rankBy)
		if err != nil && errors.Is(ctx.Err(), context.DeadlineExceeded) {
			logger.FromContext(r.Context()).Warn().Msg("Wrapped generation timed out")
			utils.WriteError(w, "Wrapped generation timed out", http.StatusServiceUnavailable)
			return
		}
		if err != nil {
			logger.FromContext(r.Context()).Err(err).Msg("Failed to generate Wrapped")
			utils.WriteError(w, "failed to generate Wrapped", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		utils.WriteJSON(w, http.StatusOK, report)
	}
}
