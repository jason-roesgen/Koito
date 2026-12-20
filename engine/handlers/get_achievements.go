package handlers

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/utils"
)

func GetAchievementHistoryHandler(store db.AchievementHistoryStore) http.HandlerFunc {
	return achievementHistoryHandler(store.GetAchievementHistory, nil)
}

func AnalyticsAchievementHistoryHandler(store db.ScopedCertificationStore) http.HandlerFunc {
	return achievementHistoryHandler(nil, store)
}

func achievementHistoryHandler(legacy func(context.Context, time.Time, time.Time, string, int) (*db.AchievementHistory, error), personal db.ScopedCertificationStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		loc := parseTZ(r)
		now := time.Now().In(loc)
		q := r.URL.Query()
		month := q.Get("month")
		if month == "" {
			month = now.Format("2006-01")
		}
		start, err := time.ParseInLocation("2006-01", month, loc)
		var scope db.AnalyticsScope
		var nextMonth time.Time
		if personal != nil {
			var ok bool
			scope, ok = analyticsQueryScope(w, r, "metric", "month", "page", "tz")
			if !ok {
				return
			}
			if civil, parseErr := time.Parse("2006-01", month); parseErr == nil && civil.Year() > 0 {
				start, err = analyticsCivilStart(civil, loc), nil
				nextMonth = analyticsCivilStart(civil.AddDate(0, 1, 0), loc)
			}
		}
		if err != nil || start.Year() < 1 || start.Format("2006-01") != month || start.After(now) {
			utils.WriteError(w, "invalid certification month", http.StatusBadRequest)
			return
		}
		metric := q.Get("metric")
		if metric == "" {
			metric = db.CertificationPlays
		}
		if metric != db.CertificationPlays && metric != db.CertificationTime {
			utils.WriteError(w, "invalid certification metric", http.StatusBadRequest)
			return
		}
		page := 1
		if raw := q.Get("page"); raw != "" {
			page, err = strconv.Atoi(raw)
			if err != nil || page < 1 || page > 1000000 {
				utils.WriteError(w, "invalid certification page", http.StatusBadRequest)
				return
			}
		}
		end := nextMonth
		if end.IsZero() {
			end = start.AddDate(0, 1, 0)
		}
		if cutoff := now.Truncate(time.Second).Add(time.Second); cutoff.Before(end) {
			end = cutoff
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		var history *db.AchievementHistory
		if personal != nil {
			history, err = personal.GetScopedAchievementHistory(ctx, scope, start, end, metric, page)
			if err == nil {
				sources := scope.Sources()
				history.Sources = &sources
			}
		} else {
			history, err = legacy(ctx, start, end, metric, page)
		}
		if err != nil {
			logger.FromContext(ctx).Err(err).Msg("Failed to generate certification history")
			utils.WriteError(w, "failed to generate certification history", http.StatusInternalServerError)
			return
		}
		history.CurrentMonth = now.Format("2006-01")
		w.Header().Set("Cache-Control", "private, no-store")
		utils.WriteJSON(w, http.StatusOK, history)
	}
}
