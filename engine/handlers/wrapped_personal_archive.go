package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"time"

	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/utils"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

const wrappedPersonalPath = "/apis/web/v1/wrapped/personal-editions"

func WrappedPersonalEditionRoutes(router chi.Router, store db.WrappedPersonalArchiveStore, version string, active chan struct{}, premiere *WrappedPremiere) {
	router.Route("/wrapped/personal-editions", func(r chi.Router) {
		r.Use(wrappedArchiveHeaders)
		r.Post("/preview", func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Year     int              `json:"year"`
				Sources  []string         `json:"sources"`
				RankBy   string           `json:"rank_by"`
				Duration *db.DurationMode `json:"duration_mode"`
			}
			if !readWrappedArchiveBody(w, r, &body) {
				return
			}
			values, err := url.ParseQuery(r.URL.RawQuery)
			if err != nil || len(values) > 1 || (len(values) == 1 && len(values["tz"]) != 1) {
				utils.WriteError(w, "invalid Wrapped preview filters", http.StatusBadRequest)
				return
			}
			loc, err := personalWrappedTimezone(r)
			if err != nil {
				utils.WriteError(w, err.Error(), http.StatusBadRequest)
				return
			}
			user := middleware.GetUserFromContext(r.Context())
			scope, err := db.NewAnalyticsScope(user.ID, body.Sources)
			if err != nil {
				utils.WriteError(w, "invalid Wrapped source scope", http.StatusBadRequest)
				return
			}
			mode := db.DurationEstimated
			if body.Duration != nil {
				mode = *body.Duration
			}
			if body.RankBy == "" {
				body.RankBy = "plays"
			}
			state := premiere.status(r, false)
			if state.block(w, body.Year) {
				return
			}
			opts, err := db.NewWrappedGeneration(scope, body.Year, loc, state.ServerTime, activeProfileSource(), body.RankBy, mode)
			if err != nil {
				utils.WriteError(w, "invalid Wrapped year, ranking metric or duration mode", http.StatusBadRequest)
				return
			}
			if !takeWrappedSlot(w, active) {
				return
			}
			defer func() { <-active }()
			ctx, cancel := context.WithTimeout(r.Context(), wrappedLiveTimeout)
			defer cancel()
			preview, err := store.StageWrappedEdition(ctx, opts, version)
			switch {
			case errors.Is(err, db.ErrWrappedPreviewQuota):
				utils.WriteError(w, "Wrapped preview storage is full. Save or discard a preview, or wait for it to expire.", http.StatusConflict)
			case err != nil && errors.Is(ctx.Err(), context.DeadlineExceeded):
				utils.WriteError(w, "Wrapped generation timed out", http.StatusServiceUnavailable)
			case err != nil:
				writeWrappedArchiveError(w, r, err)
			default:
				w.Header().Set("Location", wrappedPersonalPath+"/preview/"+preview.Reference)
				w.Header().Add("Vary", "Prefer")
				if r.Header.Get("Prefer") == "return=minimal" {
					w.Header().Set("Preference-Applied", "return=minimal")
					w.WriteHeader(http.StatusCreated)
					return
				}
				state.maskMemories(&preview.Report.Memories)
				utils.WriteJSON(w, http.StatusCreated, preview)
			}
		})
		r.Get("/preview/{id}", func(w http.ResponseWriter, r *http.Request) {
			withWrappedEdition(w, r, func(owner int32, id string) error {
				state := premiere.status(r, false)
				if state.Locked {
					year, err := store.WrappedPersonalEditionYear(r.Context(), owner, id)
					if err != nil || state.block(w, year) {
						return err
					}
				}
				preview, err := store.GetWrappedEditionPreview(r.Context(), owner, id)
				if err == nil {
					state.maskMemories(&preview.Report.Memories)
					utils.WriteJSON(w, http.StatusOK, preview)
				}
				return err
			})
		})
		r.Delete("/preview/{id}", func(w http.ResponseWriter, r *http.Request) {
			withWrappedEdition(w, r, func(owner int32, id string) error {
				if err := store.DiscardWrappedEditionPreview(r.Context(), owner, id); err != nil {
					return err
				}
				w.WriteHeader(http.StatusNoContent)
				return nil
			})
		})
		r.Post("/", func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Reference string `json:"reference"`
				Name      string `json:"name"`
			}
			if r.URL.RawQuery != "" {
				utils.WriteError(w, "Wrapped save accepts only a reference and name", http.StatusBadRequest)
				return
			}
			if !readWrappedArchiveBody(w, r, &body) {
				return
			}
			name, valid := wrappedEditionName(body.Name)
			id, err := uuid.Parse(body.Reference)
			if !valid || err != nil {
				utils.WriteError(w, "invalid Wrapped preview reference or name", http.StatusBadRequest)
				return
			}
			ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
			defer cancel()
			user := middleware.GetUserFromContext(ctx)
			state := premiere.status(r, false)
			if state.Locked {
				year, err := store.WrappedPersonalEditionYear(ctx, user.ID, id.String())
				if err != nil {
					writeWrappedArchiveError(w, r, err)
					return
				}
				if state.block(w, year) {
					return
				}
			}
			edition, created, err := store.SaveWrappedPersonalEdition(ctx, user.ID, id.String(), name)
			if err != nil {
				writeWrappedArchiveError(w, r, err)
				return
			}
			status := http.StatusOK
			if created {
				status = http.StatusCreated
			}
			w.Header().Set("Location", wrappedPersonalPath+"/"+edition.ID)
			utils.WriteJSON(w, status, edition)
		})
		r.Get("/", func(w http.ResponseWriter, r *http.Request) {
			user := middleware.GetUserFromContext(r.Context())
			editions, err := store.ListWrappedPersonalEditions(r.Context(), user.ID)
			if err != nil {
				writeWrappedArchiveError(w, r, err)
				return
			}
			utils.WriteJSON(w, http.StatusOK, premiere.status(r, false).filterEditions(editions))
		})
		r.Route("/{id}", func(r chi.Router) {
			r.Get("/", func(w http.ResponseWriter, r *http.Request) {
				withWrappedEdition(w, r, func(owner int32, id string) error {
					state := premiere.status(r, false)
					if state.Locked {
						year, err := store.WrappedPersonalEditionYear(r.Context(), owner, id)
						if err != nil || state.block(w, year) {
							return err
						}
					}
					edition, err := store.GetWrappedPersonalEdition(r.Context(), owner, id)
					if err != nil {
						return err
					}
					if err := state.maskSnapshot(edition); err != nil {
						return err
					}
					if r.URL.Query().Get("view") == "report" {
						// The presentation needs the frozen report, without the frozen catalog
						// evidence included in an archive download.
						var snapshot struct {
							Report json.RawMessage `json:"report"`
						}
						if err := json.Unmarshal(edition.Snapshot, &snapshot); err != nil {
							return err
						}
						if len(snapshot.Report) == 0 {
							return errors.New("missing Wrapped archive report")
						}
						utils.WriteJSON(w, http.StatusOK, struct {
							Edition db.WrappedEdition `json:"edition"`
							Report  json.RawMessage   `json:"report"`
						}{Edition: edition.Edition, Report: snapshot.Report})
						return nil
					}
					utils.WriteJSON(w, http.StatusOK, edition)
					return nil
				})
			})
			r.Delete("/", func(w http.ResponseWriter, r *http.Request) {
				withWrappedEdition(w, r, func(owner int32, id string) error {
					if err := store.DeleteWrappedPersonalEdition(r.Context(), owner, id); err != nil {
						return err
					}
					w.WriteHeader(http.StatusNoContent)
					return nil
				})
			})
		})
	})
}
