package handlers

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/gabehf/koito/internal/cfg"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/utils"
)

const (
	// wrappedLiveConcurrency limits live Wrapped generation per instance.
	wrappedLiveConcurrency = 2
	wrappedLiveTimeout     = 60 * time.Second
)

func WrappedHandlers(legacy db.WrappedStore, personal db.ScopedWrappedStore) (http.HandlerFunc, http.HandlerFunc) {
	active := make(chan struct{}, wrappedLiveConcurrency)
	return wrappedHandler(legacy, nil, active, wrappedLiveTimeout),
		wrappedHandler(nil, personal, active, wrappedLiveTimeout)
}

func getWrappedHandler(store db.WrappedStore, timeout time.Duration) http.HandlerFunc {
	return wrappedHandler(store, nil, make(chan struct{}, wrappedLiveConcurrency), timeout)
}

func wrappedHandler(legacy db.WrappedStore, personal db.ScopedWrappedStore, active chan struct{}, timeout time.Duration) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var scope db.AnalyticsScope
		mode := db.DurationEstimated
		if personal != nil {
			var ok bool
			scope, ok = analyticsQueryScope(w, r, "year", "tz", "rank_by", "duration_mode")
			if !ok {
				return
			}
			query := r.URL.Query()
			if query.Has("duration_mode") {
				mode = db.DurationMode(query.Get("duration_mode"))
				if !mode.Valid() {
					utils.WriteError(w, "invalid duration mode", http.StatusBadRequest)
					return
				}
			}
			if tz := query.Get("tz"); tz != "" && cfg.ForceTZ() == nil {
				if _, err := time.LoadLocation(tz); err != nil {
					utils.WriteError(w, "invalid timezone", http.StatusBadRequest)
					return
				}
			}
		}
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

		var report *db.WrappedYear
		var err error
		if personal == nil {
			period := db.NewWrappedPeriod(year, loc, now)
			period.MetadataSource = activeProfileSource()
			report, err = legacy.GetWrappedYear(ctx, period, rankBy)
		} else {
			opts, invalid := db.NewWrappedGeneration(scope, year, loc, now, activeProfileSource(), rankBy, mode)
			if invalid != nil {
				utils.WriteError(w, "invalid Wrapped generation scope", http.StatusBadRequest)
				return
			}
			report, err = personal.GetScopedWrappedYear(ctx, opts)
		}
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
		if personal == nil {
			w.Header().Set("Cache-Control", "no-store")
		}
		utils.WriteJSON(w, http.StatusOK, report)
	}
}
