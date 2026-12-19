package handlers

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/utils"
)

func AnalyticsOverviewHandler(store db.AnalyticsStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		user := middleware.GetUserFromContext(r.Context())
		if user == nil {
			utils.WriteError(w, "session required", http.StatusUnauthorized)
			return
		}
		q, err := url.ParseQuery(r.URL.RawQuery)
		if err != nil {
			utils.WriteError(w, "invalid analytics query", http.StatusBadRequest)
			return
		}
		scope, err := db.NewAnalyticsScope(user.ID, q["source"])
		if err != nil {
			utils.WriteError(w, "invalid analytics source", http.StatusBadRequest)
			return
		}
		tf, ok := analyticsTimeframe(q, parseTZ(r))
		if !ok {
			utils.WriteError(w, "invalid analytics filters", http.StatusBadRequest)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()
		overview, err := store.GetAnalyticsOverview(ctx, scope, tf)
		if err != nil {
			switch {
			case errors.Is(ctx.Err(), context.DeadlineExceeded):
				utils.WriteError(w, "analytics timed out", http.StatusServiceUnavailable)
			case ctx.Err() == nil:
				logger.FromContext(ctx).Err(err).Msg("could not load analytics overview")
				utils.WriteError(w, "could not load analytics overview", http.StatusInternalServerError)
			}
			return
		}
		utils.WriteJSON(w, http.StatusOK, overview)
	}
}

func AnalyticsPreferenceKeyHandler(store db.AnalyticsStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		user := middleware.GetUserFromContext(r.Context())
		if user == nil {
			utils.WriteError(w, "session required", http.StatusUnauthorized)
			return
		}
		key, err := store.GetAnalyticsPreferenceKey(r.Context(), user.ID)
		if err != nil {
			logger.FromContext(r.Context()).Err(err).Msg("could not load analytics preference key")
			utils.WriteError(w, "could not load analytics preferences", http.StatusInternalServerError)
			return
		}
		utils.WriteJSON(w, http.StatusOK, map[string]string{"key": key})
	}
}

func analyticsTimeframe(q url.Values, loc *time.Location) (db.Timeframe, bool) {
	tf := db.Timeframe{Timezone: loc, Period: db.PeriodAllTime}
	for key, values := range q {
		switch key {
		case "source":
			continue
		case "period", "from", "to", "tz":
			if len(values) != 1 {
				return tf, false
			}
		default:
			return tf, false
		}
	}
	if q.Has("period") {
		tf.Period = db.Period(q.Get("period"))
		switch tf.Period {
		case db.PeriodAllTime, db.PeriodDay, db.PeriodWeek, db.PeriodMonth, db.PeriodYear:
		default:
			return tf, false
		}
	}
	if q.Has("from") || q.Has("to") {
		from, errFrom := strconv.ParseInt(q.Get("from"), 10, 64)
		to, errTo := strconv.ParseInt(q.Get("to"), 10, 64)
		if errFrom != nil || errTo != nil || from > to || from < -62135596800 || to > 253402300799 || q.Has("period") {
			return tf, false
		}
		tf.From, tf.To = time.Unix(from, 0), time.Unix(to, 0)
	}
	return tf, true
}
