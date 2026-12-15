package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"time"

	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/spotifyhistory"
	"github.com/gabehf/koito/internal/utils"
	"github.com/go-chi/chi/v5"
)

func SpotifyPreviewRoutes(r chi.Router, store db.SpotifyHistoryPreviewStore) {
	slot := make(chan struct{}, 1)
	var drafts spotifyhistory.Drafts
	r.Post("/preview", spotifyHistoryPreviewHandler(store, slot))
	r.Route("/plans", func(r chi.Router) { spotifyPlanRoutes(r, store) })
	r.Route("/drafts", func(r chi.Router) {
		r.Use(spotifyDraftAuthorization)
		r.Post("/", func(w http.ResponseWriter, r *http.Request) {
			var request struct {
				Account string                `json:"account"`
				Policy  spotifyhistory.Policy `json:"policy"`
			}
			decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
			decoder.DisallowUnknownFields()
			if decoder.Decode(&request) != nil || decoder.Decode(new(any)) != io.EOF || !request.Policy.Valid() {
				writeSpotifyDraftError(w, spotifyhistory.ErrFormat)
				return
			}
			owner := middleware.GetUserFromContext(r.Context()).ID
			owned, err := store.HasSpotifyAccount(r.Context(), owner, request.Account)
			if err != nil {
				writeSpotifyDraftError(w, err)
				return
			}
			if !owned {
				writeSpotifyDraftError(w, spotifyhistory.ErrAccount)
				return
			}
			id, err := drafts.Start(owner, request.Account, request.Policy)
			if err != nil {
				writeSpotifyDraftError(w, err)
				return
			}
			utils.WriteJSON(w, http.StatusCreated, struct {
				ID string `json:"id"`
			}{id})
		})
		r.Post("/{id}/files", func(w http.ResponseWriter, r *http.Request) {
			media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if media != "application/json" {
				utils.WriteError(w, "expected a Spotify JSON file", http.StatusUnsupportedMediaType)
				return
			}
			if r.ContentLength > spotifyhistory.DraftMaxFileBytes {
				writeSpotifyDraftError(w, spotifyhistory.ErrLimit)
				return
			}
			ctx, cancel, ok := spotifyDraftDeadline(w, r, 90*time.Second)
			if !ok {
				return
			}
			defer cancel()
			receipt, err := drafts.Upload(ctx, middleware.GetUserFromContext(ctx).ID, chi.URLParam(r, "id"), r.Body)
			if err != nil {
				writeSpotifyDraftError(w, err)
				return
			}
			utils.WriteJSON(w, http.StatusOK, receipt)
		})
		r.Post("/{id}/preview", spotifyDraftAnalyze(store, &drafts, slot, false))
		r.Post("/{id}/plan", spotifyDraftAnalyze(store, &drafts, slot, true))
		r.Delete("/{id}", func(w http.ResponseWriter, r *http.Request) {
			err := drafts.Delete(middleware.GetUserFromContext(r.Context()).ID, chi.URLParam(r, "id"))
			if err != nil {
				writeSpotifyDraftError(w, err)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		})
	})
}

func spotifyDraftAnalyze(store db.SpotifyHistoryPreviewStore, drafts *spotifyhistory.Drafts, slot chan struct{}, preparePlan bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		select {
		case slot <- struct{}{}:
			defer func() { <-slot }()
		default:
			writeSpotifyDraftError(w, spotifyhistory.ErrDraftBusy)
			return
		}
		ctx, cancel, ok := spotifyDraftDeadline(w, r, 12*time.Minute)
		if !ok {
			return
		}
		defer cancel()
		owner := middleware.GetUserFromContext(ctx).ID
		writeSpotifyAnalysis(ctx, w, func() bool { return false }, func(progress func(spotifyhistory.Progress) error) (report spotifyhistory.Report, err error) {
			err = drafts.Review(ctx, owner, chi.URLParam(r, "id"), func(ctx context.Context, account string, policy spotifyhistory.Policy, receipts []spotifyhistory.FileReceipt, records spotifyhistory.Observations) error {
				if preparePlan {
					plan, err := store.PrepareSpotifyPlan(ctx, owner, account, policy, receipts, records, progress)
					report = plan.Report
					report.PlanID = plan.ID
					return err
				}
				var analyzeErr error
				report, analyzeErr = store.PreviewSpotifyObservations(ctx, owner, account, policy, records,
					spotifyhistory.PreviewLimits{Files: spotifyhistory.DraftMaxFiles, Records: spotifyhistory.DraftMaxRecords}, progress)
				return analyzeErr
			})
			return report, err
		})
	}
}

func spotifyDraftAuthorization(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
		if middleware.GetUserFromContext(r.Context()) == nil {
			utils.WriteError(w, "session required", http.StatusUnauthorized)
			return
		}
		if r.Header.Get("X-Koito-Spotify-Preview") != "1" {
			utils.WriteError(w, "preview header required", http.StatusBadRequest)
			return
		}
		next.ServeHTTP(w, r)
	})

}

func spotifyDraftDeadline(w http.ResponseWriter, r *http.Request, timeout time.Duration) (context.Context, context.CancelFunc, bool) {
	deadline := time.Now().Add(timeout)
	control := http.NewResponseController(w)
	for _, err := range []error{control.SetReadDeadline(deadline), control.SetWriteDeadline(deadline)} {
		if err != nil && !errors.Is(err, http.ErrNotSupported) {
			utils.WriteError(w, "could not set draft deadline", http.StatusInternalServerError)
			return nil, nil, false
		}
	}
	ctx, cancel := context.WithDeadline(r.Context(), deadline)
	return ctx, cancel, true
}

func writeSpotifyDraftError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, spotifyhistory.ErrDraftUnavailable):
		utils.WriteError(w, err.Error(), http.StatusNotFound)
	case errors.Is(err, spotifyhistory.ErrDraftBusy):
		w.Header().Set("Retry-After", "5")
		utils.WriteError(w, err.Error(), http.StatusTooManyRequests)
	case errors.Is(err, spotifyhistory.ErrLimit):
		utils.WriteError(w, err.Error(), http.StatusRequestEntityTooLarge)
	case errors.Is(err, spotifyhistory.ErrAccount), errors.Is(err, spotifyhistory.ErrFormat), errors.Is(err, spotifyhistory.ErrMalformed):
		utils.WriteError(w, err.Error(), http.StatusBadRequest)
	default:
		utils.WriteError(w, "Spotify draft operation failed", http.StatusInternalServerError)
	}
}
