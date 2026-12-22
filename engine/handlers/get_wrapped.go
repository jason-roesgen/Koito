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

func WrappedHandlers(legacy db.WrappedStore, personal db.ScopedWrappedStore, premiere *WrappedPremiere) (http.HandlerFunc, http.HandlerFunc, chan struct{}) {
	active := make(chan struct{}, wrappedLiveConcurrency)
	return wrappedHandler(legacy, nil, active, wrappedLiveTimeout, premiere),
		wrappedHandler(nil, personal, active, wrappedLiveTimeout, premiere), active
}

func personalWrappedTimezone(r *http.Request) (*time.Location, error) {
	if tz := r.URL.Query().Get("tz"); tz != "" && cfg.ForceTZ() == nil {
		if _, err := time.LoadLocation(tz); err != nil {
			return nil, errors.New("invalid timezone")
		}
	}
	return parseTZ(r), nil
}

func takeWrappedSlot(w http.ResponseWriter, active chan struct{}) bool {
	select {
	case active <- struct{}{}:
		return true
	default:
		w.Header().Set("Retry-After", "5")
		utils.WriteError(w, "Wrapped generation is busy. Try again shortly.", http.StatusTooManyRequests)
		return false
	}
}

func getWrappedHandler(store db.WrappedStore, timeout time.Duration) http.HandlerFunc {
	return wrappedHandler(store, nil, make(chan struct{}, wrappedLiveConcurrency), timeout, nil)
}

func wrappedHandler(legacy db.WrappedStore, personal db.ScopedWrappedStore, active chan struct{}, timeout time.Duration, premiere *WrappedPremiere) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var scope db.AnalyticsScope
		mode := db.DurationEstimated
		var loc *time.Location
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
			var err error
			loc, err = personalWrappedTimezone(r)
			if err != nil {
				utils.WriteError(w, err.Error(), http.StatusBadRequest)
				return
			}
		} else {
			loc = parseTZ(r)
		}
		state := premiere.status(r, false)
		now := state.ServerTime.In(loc)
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

		if state.block(w, year) {
			return
		}

		if !takeWrappedSlot(w, active) {
			return
		}
		defer func() { <-active }()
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
		state.maskMemories(&report.Memories)
		utils.WriteJSON(w, http.StatusOK, report)
	}
}
