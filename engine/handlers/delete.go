package handlers

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/utils"
)

func DeleteListenHandler(store db.ListenStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		user := middleware.GetUserFromContext(ctx)
		if user == nil {
			utils.WriteError(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		q := r.URL.Query()
		var err error
		if q.Has("event_id") {
			id, parseErr := strconv.ParseInt(q.Get("event_id"), 10, 64)
			if parseErr != nil || id <= 0 || q.Has("track_id") || q.Has("unix") {
				utils.WriteError(w, "invalid event identifier", http.StatusBadRequest)
				return
			}
			err = store.DeleteListenByID(ctx, user.ID, id)
		} else {
			track, trackErr := strconv.ParseInt(q.Get("track_id"), 10, 32)
			unix, timeErr := strconv.ParseInt(q.Get("unix"), 10, 64)
			if trackErr != nil || track <= 0 || timeErr != nil {
				utils.WriteError(w, "track_id and unix timestamp are required", http.StatusBadRequest)
				return
			}
			err = store.DeleteListen(ctx, user.ID, int32(track), time.Unix(unix, 0))
		}
		if errors.Is(err, db.ErrNotFound) {
			utils.WriteError(w, "listen not found", http.StatusNotFound)
			return
		}
		if errors.Is(err, db.ErrAmbiguousListen) {
			utils.WriteError(w, "multiple listens match this track and timestamp", http.StatusConflict)
			return
		}
		if err != nil {
			l.Err(err).Msg("DeleteListenHandler: Failed to delete listen record")
			utils.WriteError(w, "failed to delete listen", http.StatusInternalServerError)
			return
		}

		w.WriteHeader(http.StatusNoContent)
	}
}

func PurgeAllDataHandler(store db.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		l := logger.FromContext(ctx)

		l.Debug().Msg("PurgeAllDataHandler: Received request to purge all data")

		if err := store.PurgeAllData(ctx); err != nil {
			l.Err(err).Msg("PurgeAllDataHandler: Failed to purge all data")
			utils.WriteError(w, "failed to purge data", http.StatusInternalServerError)
			return
		}

		l.Debug().Msg("PurgeAllDataHandler: Successfully purged all data")
		w.WriteHeader(http.StatusNoContent)
	}
}
