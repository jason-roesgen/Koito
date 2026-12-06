package handlers

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/utils"
)

func GetWrappedHandler(store db.WrappedStore) http.HandlerFunc {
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

		period := db.NewWrappedPeriod(year, loc, now)
		period.MetadataSource = activeProfileSource()
		report, err := store.GetWrappedYear(r.Context(), period, rankBy)
		if err != nil {
			logger.FromContext(r.Context()).Err(err).Msg("Failed to generate Wrapped")
			utils.WriteError(w, "failed to generate Wrapped", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		utils.WriteJSON(w, http.StatusOK, report)
	}
}
