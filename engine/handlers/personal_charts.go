package handlers

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/gabehf/koito/internal/cfg"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/utils"
)

func PersonalChartsHandlers(store db.PersonalChartStore) (http.HandlerFunc, http.HandlerFunc) {
	slot := make(chan struct{}, 1)
	return personalChartsHandler(store, slot, false), personalChartsHandler(store, slot, true)
}

func personalChartsHandler(store db.PersonalChartStore, slot chan struct{}, personal bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if raw := r.URL.Query().Get("tz"); raw != "" && cfg.ForceTZ() == nil {
			if _, err := time.LoadLocation(raw); err != nil {
				utils.WriteError(w, "invalid timezone", http.StatusBadRequest)
				return
			}
		}
		var scope db.AnalyticsScope
		if personal {
			var ok bool
			scope, ok = analyticsQueryScope(w, r, "kind", "period", "rank_by", "duration_mode",
				"view", "movement", "tz", "page", "limit", "id", "at", "from", "to")
			if !ok {
				return
			}
		}
		o, err := personalChartOptions(r.URL.Query(), time.Now(), parseTZ(r))
		if err != nil {
			utils.WriteError(w, err.Error(), http.StatusBadRequest)
			return
		}
		if personal {
			o.Scope = &scope
			o.Duration = db.DurationEstimated
			if query := r.URL.Query(); query.Has("duration_mode") {
				mode := db.DurationMode(query.Get("duration_mode"))
				if !mode.Valid() {
					utils.WriteError(w, "invalid duration mode", http.StatusBadRequest)
					return
				}
				if o.Metric == "time" {
					o.Duration = mode
				}
			}
		}
		select {
		case slot <- struct{}{}:
			defer func() { <-slot }()
		default:
			w.Header().Set("Retry-After", "1")
			utils.WriteError(w, "a chart is already being calculated", http.StatusTooManyRequests)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		report, err := store.GetPersonalCharts(ctx, o)
		if err != nil {
			if errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
				utils.WriteError(w, "chart calculation timed out", http.StatusServiceUnavailable)
			} else if ctx.Err() == nil {
				logger.FromContext(ctx).Err(err).Msg("Personal chart calculation failed")
				utils.WriteError(w, "could not calculate chart", http.StatusInternalServerError)
			}
			return
		}
		utils.WriteJSON(w, http.StatusOK, report)
	}
}

func personalChartOptions(q url.Values, now time.Time, loc *time.Location) (db.PersonalChartOptions, error) {
	o := db.PersonalChartOptions{Kind: q.Get("kind"), Frequency: q.Get("period"), Metric: q.Get("rank_by"),
		View: q.Get("view"), Movement: q.Get("movement"), Location: loc, Now: now}
	if o.Kind == "" {
		o.Kind = "songs"
	}
	if o.Frequency == "" {
		o.Frequency = "weekly"
	}
	if o.Metric == "" {
		o.Metric = "plays"
	}
	if o.View == "" {
		o.View = "standings"
	}
	if !slices.Contains([]string{"songs", "artists", "albums"}, o.Kind) ||
		!slices.Contains([]string{"weekly", "monthly", "yearly"}, o.Frequency) ||
		!slices.Contains([]string{"plays", "time"}, o.Metric) ||
		!slices.Contains([]string{"standings", "history", "records", "leaders", "race"}, o.View) {
		return o, errors.New("invalid chart kind, period, metric or view")
	}
	if o.Movement != "" && (o.View != "standings" ||
		!slices.Contains([]string{"up", "down", "same", "new", "reentry", "exit"}, o.Movement)) {
		return o, errors.New("invalid movement filter")
	}
	parseInt := func(key string, fallback, maximum int) (int, error) {
		if q.Get(key) == "" {
			return fallback, nil
		}
		n, err := strconv.Atoi(q.Get(key))
		if err != nil || n < 1 || n > maximum {
			return 0, errors.New("invalid " + key)
		}
		return n, nil
	}
	var err error
	o.Page, err = parseInt("page", 1, 10000)
	if err != nil {
		return o, err
	}
	o.Limit, err = parseInt("limit", 25, db.PersonalChartDepth)
	if err != nil {
		return o, err
	}
	id, err := parseInt("id", 0, 2147483647)
	if err != nil || o.View == "history" && id == 0 {
		return o, errors.New("a positive entity id is required for history")
	}
	o.Entity = int32(id)
	current := db.ChartPeriod(db.ChartDate(now.In(loc)), o.Frequency)
	parseDate := func(key string) (time.Time, error) {
		if q.Get(key) == "" {
			return time.Time{}, nil
		}
		date, err := time.Parse(time.DateOnly, q.Get(key))
		if err != nil || date.IsZero() || !date.Equal(db.ChartPeriod(date, o.Frequency)) || date.After(current) {
			return time.Time{}, errors.New("invalid chart period start for " + key)
		}
		return date, nil
	}
	if o.At, err = parseDate("at"); err != nil {
		return o, err
	}
	if o.From, err = parseDate("from"); err != nil {
		return o, err
	}
	if o.To, err = parseDate("to"); err != nil {
		return o, err
	}
	if o.View == "race" {
		if o.To.IsZero() {
			o.To = current
		}
		if !o.From.IsZero() && o.From.Before(db.StepChartPeriod(o.To, o.Frequency, -59)) {
			return o, errors.New("a race can include up to 60 periods")
		}
	}
	if !o.From.IsZero() && (o.To.IsZero() && o.From.After(current) || !o.To.IsZero() && o.From.After(o.To)) {
		return o, errors.New("chart range is reversed")
	}
	return o, nil
}
