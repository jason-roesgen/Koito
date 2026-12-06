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
	return func(w http.ResponseWriter, r *http.Request) {
		loc := parseTZ(r)
		now := time.Now().In(loc)
		q := r.URL.Query()
		month := q.Get("month")
		if month == "" {
			month = now.Format("2006-01")
		}
		start, err := time.ParseInLocation("2006-01", month, loc)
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
		end := start.AddDate(0, 1, 0)
		if cutoff := now.Truncate(time.Second).Add(time.Second); cutoff.Before(end) {
			end = cutoff
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		history, err := store.GetAchievementHistory(ctx, start, end, metric, page)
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
