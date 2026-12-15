package handlers

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/spotifyhistory"
	"github.com/gabehf/koito/internal/utils"
	"github.com/go-chi/chi/v5"
)

func spotifyPlanRoutes(r chi.Router, store db.SpotifyHistoryPreviewStore) {
	r.Use(spotifyDraftAuthorization)
	r.Route("/{id}/execution", func(r chi.Router) { spotifyExecutionRoutes(r, store) })
	owner := func(r *http.Request) int32 { return middleware.GetUserFromContext(r.Context()).ID }
	id := func(r *http.Request) string { return chi.URLParam(r, "id") }
	r.Get("/", func(w http.ResponseWriter, r *http.Request) {
		ids, err := store.ListSpotifyPlans(r.Context(), owner(r))
		writeSpotifyPlan(w, ids, err)
	})
	r.Get("/{id}", func(w http.ResponseWriter, r *http.Request) {
		plan, err := store.GetSpotifyPlan(r.Context(), owner(r), id(r))
		writeSpotifyPlan(w, plan, err)
	})
	r.Get("/{id}/files", func(w http.ResponseWriter, r *http.Request) {
		files, err := store.ListSpotifyPlanFiles(r.Context(), owner(r), id(r))
		writeSpotifyPlan(w, files, err)
	})
	r.Get("/{id}/groups", func(w http.ResponseWriter, r *http.Request) {
		var after int64
		if raw := r.URL.Query().Get("after"); raw != "" {
			var err error
			after, err = strconv.ParseInt(raw, 10, 64)
			if err != nil || after < 0 {
				writeSpotifyPlan(w, nil, spotifyhistory.ErrPlanDecision)
				return
			}
		}
		page, err := store.ListSpotifyPlanGroups(r.Context(), owner(r), id(r), after)
		writeSpotifyPlan(w, page, err)
	})
	r.Post("/{id}/groups/{group}", func(w http.ResponseWriter, r *http.Request) {
		var decision spotifyhistory.Decision
		group, err := strconv.ParseInt(chi.URLParam(r, "group"), 10, 64)
		if err != nil || group <= 0 || !readSpotifyPlanBody(w, r, &decision) {
			writeSpotifyPlan(w, nil, spotifyhistory.ErrPlanDecision)
			return
		}
		plan, err := store.DecideSpotifyPlanGroup(r.Context(), owner(r), id(r), group, decision)
		writeSpotifyPlan(w, plan, err)
	})
	r.Post("/{id}/challenge", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Revision int64 `json:"revision"`
		}
		if !readSpotifyPlanBody(w, r, &input) {
			writeSpotifyPlan(w, nil, spotifyhistory.ErrPlanDecision)
			return
		}
		challenge, err := store.ChallengeSpotifyPlan(r.Context(), owner(r), id(r), input.Revision)
		writeSpotifyPlan(w, challenge, err)
	})
	r.Post("/{id}/confirm", func(w http.ResponseWriter, r *http.Request) {
		var input spotifyhistory.Confirmation
		if !readSpotifyPlanBody(w, r, &input) {
			writeSpotifyPlan(w, nil, spotifyhistory.ErrPlanDecision)
			return
		}
		plan, err := store.ConfirmSpotifyPlan(r.Context(), owner(r), id(r), input)
		writeSpotifyPlan(w, plan, err)
	})
	r.Post("/{id}/abandon", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Revision int64 `json:"revision"`
		}
		if !readSpotifyPlanBody(w, r, &input) || input.Revision < 1 {
			writeSpotifyPlan(w, nil, spotifyhistory.ErrPlanDecision)
			return
		}
		if err := store.AbandonSpotifyPlan(r.Context(), owner(r), id(r), input.Revision); err != nil {
			writeSpotifyPlan(w, nil, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	r.Delete("/{id}", func(w http.ResponseWriter, r *http.Request) {
		if err := store.DeleteSpotifyPlan(r.Context(), owner(r), id(r)); err != nil {
			writeSpotifyPlan(w, nil, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}

func readSpotifyPlanBody(w http.ResponseWriter, r *http.Request, dst any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	return decoder.Decode(dst) == nil && decoder.Decode(new(any)) == io.EOF
}

func writeSpotifyPlan(w http.ResponseWriter, value any, err error) {
	switch {
	case err == nil:
		utils.WriteJSON(w, http.StatusOK, value)
	case errors.Is(err, spotifyhistory.ErrPlanUnavailable):
		utils.WriteError(w, err.Error(), http.StatusNotFound)
	case errors.Is(err, spotifyhistory.ErrPlanDecision):
		utils.WriteError(w, err.Error(), http.StatusBadRequest)
	case errors.Is(err, spotifyhistory.ErrPlanStale), errors.Is(err, spotifyhistory.ErrPlanConflict):
		utils.WriteError(w, err.Error(), http.StatusConflict)
	default:
		utils.WriteError(w, "Spotify import plan operation failed", http.StatusInternalServerError)
	}
}
