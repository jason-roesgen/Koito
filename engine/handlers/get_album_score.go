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
	return albumScoreHandler(store, false)
}

func AnalyticsAlbumScoreHandler(store db.AlbumScoreStore) http.HandlerFunc {
	return albumScoreHandler(store, true)
}

func albumScoreHandler(store db.AlbumScoreStore, personal bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var scope db.AnalyticsScope
		if personal {
			var ok bool
			scope, ok = analyticsQueryScope(w, r)
			if !ok {
				return
			}
		}
		id, err := utils.ParseIDParam(r, "id")
		if err != nil {
			utils.WriteError(w, "invalid album id", http.StatusBadRequest)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()
		var score *db.AlbumScore
		source, asOf := activeProfileSource(), time.Now().Unix()
		if personal {
			score, err = store.GetScopedAlbumScore(ctx, scope, id, source, asOf)
		} else {
			score, err = store.GetAlbumScore(ctx, id, source, asOf)
		}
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
		if personal {
			utils.WriteJSON(w, http.StatusOK, struct {
				Sources []string       `json:"sources"`
				Score   *db.AlbumScore `json:"score"`
			}{scope.Sources(), score})
			return
		}
		utils.WriteJSON(w, http.StatusOK, score)
	}
}
