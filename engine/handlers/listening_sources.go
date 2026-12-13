package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/utils"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

const (
	sourcePreviewLifetime = 5 * time.Minute
	maxSourcePreviews     = 256
	sourceRequestTimeout  = 12 * time.Second
)

type pendingSourcePreview struct {
	id          uuid.UUID
	selection   db.SourceSelection
	fingerprint [32]byte
	expires     time.Time
}

func ListeningSourcesRoutes(r chi.Router, store db.ListeningSourcesStore) {
	var mu sync.Mutex
	pending := make(map[int32]pendingSourcePreview)

	r.Route("/listening-sources", func(r chi.Router) {
		r.Use(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				w.Header().Set("Cache-Control", "private, no-store")
				if middleware.GetUserFromContext(req.Context()) == nil {
					utils.WriteError(w, "session required", http.StatusUnauthorized)
					return
				}
				ctx, cancel := context.WithTimeout(req.Context(), sourceRequestTimeout)
				defer cancel()
				next.ServeHTTP(w, req.WithContext(ctx))
			})
		})

		r.Get("/", func(w http.ResponseWriter, req *http.Request) {
			page := 1
			if raw := req.URL.Query().Get("page"); raw != "" {
				var err error
				page, err = strconv.Atoi(raw)
				if err != nil || page < 1 || page > 100000 {
					utils.WriteError(w, "invalid client group page", http.StatusBadRequest)
					return
				}
			}
			owner := middleware.GetUserFromContext(req.Context()).ID
			result, err := store.GetSourceOverview(req.Context(), owner, page)
			if err != nil {
				utils.WriteError(w, "could not load listening sources", http.StatusInternalServerError)
				return
			}
			utils.WriteJSON(w, http.StatusOK, result)
		})
		r.Post("/preview", func(w http.ResponseWriter, req *http.Request) {
			var selection db.SourceSelection
			if !decodeSourceRequest(w, req, &selection) || !selection.Valid() {
				utils.WriteError(w, "invalid source selection", http.StatusBadRequest)
				return
			}
			owner := middleware.GetUserFromContext(req.Context()).ID
			preview, err := store.PreviewSourceSelection(req.Context(), owner, selection)
			if errors.Is(err, db.ErrStaleSourcePreview) {
				utils.WriteError(w, "client groups changed or are unavailable. Refresh and select again", http.StatusConflict)
				return
			}
			if err != nil {
				utils.WriteError(w, "could not preview classification", http.StatusInternalServerError)
				return
			}
			if preview.Plays == 0 {
				utils.WriteError(w, "no eligible events match this selection", http.StatusConflict)
				return
			}
			id, err := uuid.NewRandom()
			if err != nil {
				utils.WriteError(w, "could not create preview", http.StatusInternalServerError)
				return
			}
			now := time.Now()
			mu.Lock()
			for user, item := range pending {
				if !item.expires.After(now) {
					delete(pending, user)
				}
			}
			if _, exists := pending[owner]; !exists && len(pending) >= maxSourcePreviews {
				mu.Unlock()
				utils.WriteError(w, "too many pending previews", http.StatusTooManyRequests)
				return
			}
			pending[owner] = pendingSourcePreview{id, selection, preview.Fingerprint, now.Add(sourcePreviewLifetime)}
			mu.Unlock()
			utils.WriteJSON(w, http.StatusOK, struct {
				PreviewID uuid.UUID `json:"preview_id"`
				db.SourcePreview
			}{id, preview})
		})
		r.Post("/confirm", func(w http.ResponseWriter, req *http.Request) {
			var body struct {
				PreviewID uuid.UUID `json:"preview_id"`
				Confirm   bool      `json:"confirm"`
			}
			if !decodeSourceRequest(w, req, &body) || body.PreviewID == uuid.Nil || !body.Confirm {
				utils.WriteError(w, "explicit confirmation and a preview are required", http.StatusBadRequest)
				return
			}
			owner := middleware.GetUserFromContext(req.Context()).ID
			mu.Lock()
			item, ok := pending[owner]
			ok = ok && item.id == body.PreviewID && item.expires.After(time.Now())
			if ok {
				delete(pending, owner)
			}
			mu.Unlock()
			if !ok {
				utils.WriteError(w, "preview unavailable. Review the selection again", http.StatusConflict)
				return
			}
			count, err := store.ApplySourceSelection(req.Context(), owner, item.selection, item.fingerprint)
			if errors.Is(err, db.ErrStaleSourcePreview) {
				utils.WriteError(w, "listening history changed. Review a new preview", http.StatusConflict)
				return
			}
			if err != nil {
				utils.WriteError(w, "could not apply classification. Review a new preview before retrying", http.StatusInternalServerError)
				return
			}
			utils.WriteJSON(w, http.StatusOK, map[string]int64{"updated": count})
		})
		r.Patch("/connections/{id}", func(w http.ResponseWriter, req *http.Request) {
			id, err := utils.ParseIDParam(req, "id")
			var body struct {
				Source   string `json:"source"`
				Revision string `json:"revision"`
			}
			if err != nil || id <= 0 || !decodeSourceRequest(w, req, &body) ||
				!db.ValidConnectionRevision(body.Revision) ||
				(body.Source != db.SourceUnknown && body.Source != db.SourceNavidrome) {
				utils.WriteError(w, "invalid listening connection", http.StatusBadRequest)
				return
			}
			owner := middleware.GetUserFromContext(req.Context()).ID
			err = store.SetSourceConnection(req.Context(), owner, id, body.Source, body.Revision)
			if errors.Is(err, db.ErrStaleSourceConnection) {
				utils.WriteError(w, "connection changed. Review the current attribution before saving", http.StatusConflict)
				return
			}
			if errors.Is(err, db.ErrNotFound) {
				utils.WriteError(w, "connection not found", http.StatusNotFound)
				return
			}
			if err != nil {
				utils.WriteError(w, "could not update listening connection", http.StatusInternalServerError)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		})
	})
}

func decodeSourceRequest(w http.ResponseWriter, r *http.Request, into any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(into); err != nil {
		return false
	}
	return decoder.Decode(new(any)) == io.EOF
}
