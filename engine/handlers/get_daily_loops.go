package handlers

import (
	"net/http"
	"strconv"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/utils"
)

func GetDailyLoopsHandler(store db.DailyLoopStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		page := 1
		if raw := r.URL.Query().Get("page"); raw != "" {
			parsed, err := strconv.Atoi(raw)
			if err != nil || parsed < 1 || parsed > 1_000_000 {
				utils.WriteError(w, "invalid page", http.StatusBadRequest)
				return
			}
			page = parsed
		}
		result, err := store.GetDailyLoops(r.Context(), parseTZ(r), page)
		if err != nil {
			logger.FromContext(r.Context()).Err(err).Msg("Failed to retrieve daily loops")
			utils.WriteError(w, "failed to retrieve daily loops", http.StatusInternalServerError)
			return
		}
		utils.WriteJSON(w, http.StatusOK, result)
	}
}
