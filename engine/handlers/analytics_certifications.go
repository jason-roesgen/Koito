package handlers

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/utils"
	"github.com/go-chi/chi/v5"
)

func certificationScope(w http.ResponseWriter, r *http.Request, allowed ...string) (db.AnalyticsScope, bool) {
	w.Header().Set("Cache-Control", "private, no-store")
	user := middleware.GetUserFromContext(r.Context())
	if user == nil {
		utils.WriteError(w, "session required", http.StatusUnauthorized)
		return db.AnalyticsScope{}, false
	}
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err == nil {
		for key, values := range query {
			if key != "source" && (!slices.Contains(allowed, key) || len(values) != 1) {
				utils.WriteError(w, "invalid certification filters", http.StatusBadRequest)
				return db.AnalyticsScope{}, false
			}
		}
		scope, err := db.NewAnalyticsScope(user.ID, query["source"])
		if err == nil {
			return scope, true
		}
	}
	utils.WriteError(w, "invalid certification filters", http.StatusBadRequest)
	return db.AnalyticsScope{}, false
}

func AnalyticsCertificationsHandler(store db.ScopedCertificationStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		scope, ok := certificationScope(w, r, "metric")
		if !ok {
			return
		}
		kind := chi.URLParam(r, "kind")
		id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 32)
		metric := r.URL.Query().Get("metric")
		if err != nil || id <= 0 || (kind != "track" && kind != "album" && kind != "artist") ||
			(metric != "" && metric != db.CertificationPlays && metric != db.CertificationTime) {
			utils.WriteError(w, "invalid certification filters", http.StatusBadRequest)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		var result any
		sources := scope.Sources()
		if kind == "track" {
			board, loadErr := store.GetScopedTrackCertifications(ctx, scope, int32(id), metric)
			err = loadErr
			if err == nil {
				board.Sources = &sources
				result = board
			}
		} else {
			board, loadErr := store.GetScopedCollectionCertifications(ctx, scope, db.AnalyticsEntity{Kind: kind, ID: int32(id)}, metric)
			err = loadErr
			if err == nil {
				board.Sources = &sources
				result = board
			}
		}
		if errors.Is(err, db.ErrNotFound) {
			utils.WriteError(w, "item not found", http.StatusNotFound)
			return
		}
		if err != nil {
			logger.FromContext(ctx).Err(err).Msg("Failed to retrieve scoped certifications")
			utils.WriteError(w, "failed to retrieve certifications", http.StatusInternalServerError)
			return
		}
		utils.WriteJSON(w, http.StatusOK, result)
	}
}
