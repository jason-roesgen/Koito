package handlers

import (
	"context"
	"net/http"

	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/internal/cfg"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/spotifyhistory"
	"github.com/gabehf/koito/internal/utils"
	"github.com/go-chi/chi/v5"
)

func spotifyExecutionRoutes(r chi.Router, store db.SpotifyExecutionStore) {
	respond := func(w http.ResponseWriter, r *http.Request) {
		owner := middleware.GetUserFromContext(r.Context()).ID
		status, err := store.GetSpotifyExecution(r.Context(), owner, chi.URLParam(r, "id"))
		writeSpotifyPlan(w, struct {
			spotifyhistory.Execution
			Enabled bool `json:"enabled"`
		}{status, cfg.SpotifyImportExecutionEnabled()}, err)
	}
	r.Get("/", respond)
	r.Post("/{action}", func(w http.ResponseWriter, r *http.Request) {
		if !cfg.SpotifyImportExecutionEnabled() {
			utils.WriteError(w, "Spotify execution is disabled", http.StatusForbidden)
			return
		}
		var input struct {
			Revision int64 `json:"revision"`
		}
		if !readSpotifyPlanBody(w, r, &input) || input.Revision < 1 {
			writeSpotifyPlan(w, nil, spotifyhistory.ErrPlanDecision)
			return
		}
		ctx := r.Context()
		owner := middleware.GetUserFromContext(ctx).ID
		plan := chi.URLParam(r, "id")
		var err error
		switch chi.URLParam(r, "action") {
		case "start":
			var lease string
			lease, err = store.ClaimSpotifyExecution(ctx, owner, plan, input.Revision)
			if err == nil {
				// The approved execution survives loss of the requesting browser.
				go store.RunSpotifyExecution(context.Background(), plan, lease)
			}
		case "cancel":
			err = store.CancelSpotifyExecution(ctx, owner, plan, input.Revision)
		case "retire":
			err = store.RetireSpotifyExecution(ctx, owner, plan, input.Revision)
		default:
			http.NotFound(w, r)
			return
		}
		if err != nil {
			writeSpotifyPlan(w, nil, err)
			return
		}
		respond(w, r)
	})
}
