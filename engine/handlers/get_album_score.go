package handlers

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"time"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/utils"
)

func GetAlbumScoreHandler(store db.AlbumScoreStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := utils.ParseIDParam(r, "id")
		if err != nil {
			utils.WriteError(w, "invalid album id", http.StatusBadRequest)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()
		score, err := store.GetAlbumScore(ctx, id, activeProfileSource(), time.Now().Unix())
		if errors.Is(err, sql.ErrNoRows) {
			utils.WriteError(w, "album not found", http.StatusNotFound)
			return
		}
		if err != nil {
			logger.FromContext(ctx).Err(err).Msg("Failed to calculate Album Score")
			utils.WriteError(w, "failed to calculate Album Score", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		utils.WriteJSON(w, http.StatusOK, score)
	}
}
