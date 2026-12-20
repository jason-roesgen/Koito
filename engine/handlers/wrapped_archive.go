package handlers

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/models"
	"github.com/gabehf/koito/internal/utils"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

const wrappedArchiveCreateTimeout = 90 * time.Second

func WrappedArchiveRoutes(router chi.Router, store db.WrappedArchiveStore, version string, premiere *WrappedPremiere) {
	createSlot := make(chan struct{}, 1)
	router.Route("/wrapped/editions", func(r chi.Router) {
		r.Use(wrappedArchiveHeaders)
		r.Get("/", func(w http.ResponseWriter, r *http.Request) {
			user := r.Context().Value(middleware.UserContextKey).(*models.User)
			editions, err := store.ListWrappedEditions(r.Context(), user.ID)
			if err != nil {
				writeWrappedArchiveError(w, r, err)
				return
			}
			utils.WriteJSON(w, http.StatusOK, premiere.status(r, false).filterEditions(editions))
		})
		r.Post("/", func(w http.ResponseWriter, r *http.Request) {
			user := r.Context().Value(middleware.UserContextKey).(*models.User)
			loc := parseTZ(r)
			state := premiere.status(r, false)
			now := state.ServerTime.In(loc)
			var body struct {
				Name   string `json:"name"`
				Year   int    `json:"year"`
				RankBy string `json:"rank_by"`
			}
			if !readWrappedArchiveBody(w, r, &body) {
				return
			}
			name, valid := wrappedEditionName(body.Name)
			if !valid || body.Year < 1 || body.Year > now.Year() || body.RankBy != "plays" && body.RankBy != "time" {
				utils.WriteError(w, "invalid name, year or ranking metric", http.StatusBadRequest)
				return
			}
			if state.block(w, body.Year) {
				return
			}
			select {
			case createSlot <- struct{}{}:
				defer func() { <-createSlot }()
			default:
				utils.WriteError(w, "another Wrapped edition is being generated", http.StatusTooManyRequests)
				return
			}
			// Finish well before the server's two-minute write deadline so a
			// committed edition can still be reported to the client.
			ctx, cancel := context.WithTimeout(r.Context(), wrappedArchiveCreateTimeout)
			defer cancel()
			period := db.NewWrappedPeriod(body.Year, loc, now)
			period.MetadataSource = activeProfileSource()
			edition, err := store.CreateWrappedEdition(ctx, user.ID, name, version, period, body.RankBy)
			if err != nil {
				writeWrappedArchiveError(w, r, err)
				return
			}
			w.Header().Set("Location", "/apis/web/v1/wrapped/editions/"+edition.ID)
			utils.WriteJSON(w, http.StatusCreated, edition)
		})
		r.Route("/{id}", func(r chi.Router) {
			r.Get("/", func(w http.ResponseWriter, r *http.Request) {
				withWrappedEdition(w, r, func(owner int32, id string) error {
					state := premiere.status(r, false)
					if state.Locked {
						year, err := store.WrappedEditionYear(r.Context(), owner, id)
						if err != nil || state.block(w, year) {
							return err
						}
					}
					edition, err := store.GetWrappedEdition(r.Context(), owner, id)
					if err != nil {
						return err
					}
					if err := state.maskSnapshot(edition); err != nil {
						return err
					}
					utils.WriteJSON(w, http.StatusOK, edition)
					return nil
				})
			})
			r.Patch("/", func(w http.ResponseWriter, r *http.Request) {
				withWrappedEdition(w, r, func(owner int32, id string) error {
					var body struct {
						Name string `json:"name"`
					}
					if !readWrappedArchiveBody(w, r, &body) {
						return nil
					}
					name, valid := wrappedEditionName(body.Name)
					if !valid {
						utils.WriteError(w, "invalid edition name", http.StatusBadRequest)
						return nil
					}
					if err := store.RenameWrappedEdition(r.Context(), owner, id, name); err != nil {
						return err
					}
					w.WriteHeader(http.StatusNoContent)
					return nil
				})
			})
			r.Delete("/", func(w http.ResponseWriter, r *http.Request) {
				withWrappedEdition(w, r, func(owner int32, id string) error {
					if err := store.DeleteWrappedEdition(r.Context(), owner, id); err != nil {
						return err
					}
					w.WriteHeader(http.StatusNoContent)
					return nil
				})
			})
		})
	})
}

func wrappedArchiveHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
		next.ServeHTTP(w, r)
	})
}

func withWrappedEdition(w http.ResponseWriter, r *http.Request, action func(int32, string) error) {
	user := r.Context().Value(middleware.UserContextKey).(*models.User)
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		utils.WriteError(w, "Wrapped edition not found", http.StatusNotFound)
		return
	}
	if err := action(user.ID, id.String()); err != nil {
		writeWrappedArchiveError(w, r, err)
	}
}

func readWrappedArchiveBody(w http.ResponseWriter, r *http.Request, into any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(into); err != nil || decoder.Decode(new(any)) != io.EOF {
		utils.WriteError(w, "invalid Wrapped edition request", http.StatusBadRequest)
		return false
	}
	return true
}

func wrappedEditionName(name string) (string, bool) {
	name = strings.TrimSpace(name)
	return name, name != "" && utf8.RuneCountInString(name) <= 100 && strings.IndexFunc(name, unicode.IsControl) < 0
}

func writeWrappedArchiveError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, sql.ErrNoRows):
		utils.WriteError(w, "Wrapped edition not found", http.StatusNotFound)
	case errors.Is(err, db.ErrWrappedArchiveQuota):
		utils.WriteError(w, "Wrapped archive is full. Remove a saved edition before creating another.", http.StatusConflict)
	case errors.Is(err, db.ErrWrappedEditionSize):
		utils.WriteError(w, "This recap exceeds the saved edition size limit.", http.StatusRequestEntityTooLarge)
	default:
		logger.FromContext(r.Context()).Err(err).Msg("Wrapped archive request failed")
		utils.WriteError(w, "Wrapped archive request failed", http.StatusInternalServerError)
	}
}
