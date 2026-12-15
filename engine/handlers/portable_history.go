package handlers

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/portable"
	"github.com/gabehf/koito/internal/utils"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

const portableMediaType = "application/x-ndjson"
const portablePreviewTTL = 5 * time.Minute
const maxPortablePreviews = 256

type portablePreview struct {
	id      string
	digest  [32]byte
	expires time.Time
}

type portablePreviews map[int32]portablePreview

func (p portablePreviews) prune(now time.Time) {
	for owner, item := range p {
		if !now.Before(item.expires) {
			delete(p, owner)
		}
	}
}

func (p portablePreviews) consume(owner int32, id string, now time.Time) (portablePreview, bool) {
	item, ok := p[owner]
	if !ok || item.id != id || !now.Before(item.expires) {
		return portablePreview{}, false
	}
	delete(p, owner)
	return item, true
}

func PortableHistoryRoutes(r chi.Router, store db.PortableHistoryStore) {
	slot := make(chan struct{}, 1)
	// Every access to previews takes slot. Only digests and tokens are retained.
	previews := make(portablePreviews)
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch chi.URLParam(r, "version") {
			case "v2", "v3", "v4":
			default:
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Cache-Control", "private, no-store")
			w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
			if middleware.GetUserFromContext(r.Context()) == nil {
				utils.WriteError(w, "session required", http.StatusUnauthorized)
				return
			}
			select {
			case slot <- struct{}{}:
				defer func() { <-slot }()
			default:
				utils.WriteError(w, "another portable history operation is running", http.StatusTooManyRequests)
				return
			}
			deadline := time.Now().Add(5 * time.Minute)
			control := http.NewResponseController(w)
			for _, err := range []error{control.SetReadDeadline(deadline), control.SetWriteDeadline(deadline)} {
				if err != nil && !errors.Is(err, http.ErrNotSupported) {
					utils.WriteError(w, "could not set transfer deadline", http.StatusInternalServerError)
					return
				}
			}
			ctx, cancel := context.WithDeadline(r.Context(), deadline)
			defer cancel()
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	})
	r.Get("/", func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		owner := middleware.GetUserFromContext(ctx).ID
		file, err := os.CreateTemp("", "koito-history-*.ndjson")
		if err != nil {
			logger.FromContext(ctx).Err(err).Msg("portable history spool")
			utils.WriteError(w, "could not prepare export", http.StatusInternalServerError)
			return
		}
		defer os.Remove(file.Name())
		defer file.Close()
		info, err := spoolPortableExport(ctx, store, owner, file, portableHistoryVersion(r))
		if err != nil {
			if errors.Is(err, portable.ErrTimestampEvidence) {
				utils.WriteError(w, "use portable history v4 to export Spotify timestamp evidence", http.StatusConflict)
				return
			}
			if errors.Is(err, portable.ErrPrecision) {
				utils.WriteError(w, "use portable history v3 to export precise timestamps", http.StatusConflict)
				return
			}
			logger.FromContext(ctx).Err(err).Msg("portable history export")
			utils.WriteError(w, "could not complete portable export", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", portableMediaType)
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="koito-history-v%d.ndjson"`, portableHistoryVersion(r)))
		w.Header().Set("Content-Length", strconv.FormatInt(info.Size(), 10))
		if _, err = io.Copy(w, file); err != nil {
			logger.FromContext(ctx).Debug().Err(err).Msg("portable history download interrupted")
		}
	})
	r.Post("/", func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		owner := middleware.GetUserFromContext(ctx).ID
		media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || media != portableMediaType {
			utils.WriteError(w, "expected a portable NDJSON history file", http.StatusUnsupportedMediaType)
			return
		}
		if r.Header.Get("X-Koito-History-Destination") != strconv.FormatInt(int64(owner), 10) {
			utils.WriteError(w, "restore destination must be the signed-in account", http.StatusForbidden)
			return
		}
		mode := r.Header.Get("X-Koito-History-Mode")
		if mode != "preview" && mode != "restore" {
			utils.WriteError(w, "explicit preview or restore mode required", http.StatusBadRequest)
			return
		}
		now := time.Now()
		previews.prune(now)
		var previewID string
		var digest [32]byte
		opts := portable.RestoreOptions{Preview: mode == "preview", MaxVersion: portableHistoryVersion(r)}
		if opts.Preview {
			delete(previews, owner)
			if len(previews) >= maxPortablePreviews {
				utils.WriteError(w, "too many pending portable previews", http.StatusTooManyRequests)
				return
			}
			opts.Verify = func(sum [32]byte) error { digest = sum; return nil }
		} else {
			approved, ok := previews.consume(owner, r.Header.Get("X-Koito-History-Preview"), now)
			if !ok {
				utils.WriteError(w, "restore preview unavailable. Preview the file again", http.StatusConflict)
				return
			}
			opts.Verify = func(sum [32]byte) error {
				if !time.Now().Before(approved.expires) {
					return fmt.Errorf("%w: restore preview expired", portable.ErrConflict)
				}
				if sum != approved.digest {
					return fmt.Errorf("%w: file differs from the preview", portable.ErrConflict)
				}
				return nil
			}
		}
		r.Body = http.MaxBytesReader(w, r.Body, portable.MaxFile)
		defer r.Body.Close()
		result, err := store.RestorePortableHistory(ctx, owner, r.Body, opts)
		if err == nil {
			if opts.Preview {
				id, err := uuid.NewRandom()
				if err != nil {
					utils.WriteError(w, "could not create restore preview", http.StatusInternalServerError)
					return
				}
				previewID = id.String()
				previews[owner] = portablePreview{previewID, digest, time.Now().Add(portablePreviewTTL)}
			}
			utils.WriteJSON(w, http.StatusOK, struct {
				portable.Result
				PreviewID string `json:"preview_id,omitempty"`
			}{result, previewID})
			return
		}
		status, message := http.StatusInternalServerError, "portable restore did not commit"
		switch {
		case errors.Is(err, portable.ErrInvalid):
			status, message = http.StatusBadRequest, err.Error()
		case errors.Is(err, portable.ErrConflict):
			status, message = http.StatusConflict, err.Error()
		default:
			logger.FromContext(ctx).Err(err).Msg("portable history restore")
		}
		utils.WriteJSON(w, status, struct {
			portable.Result
			Error string `json:"error"`
		}{result, message})
	})
}

func portableHistoryVersion(r *http.Request) int {
	switch chi.URLParam(r, "version") {
	case "v4":
		return portable.Version4
	case "v3":
		return portable.Version3
	}
	return portable.Version2
}

func spoolPortableExport(ctx context.Context, store db.PortableHistoryStore, owner int32, file *os.File, version int) (os.FileInfo, error) {
	if err := store.ExportPortableHistoryVersion(ctx, owner, file, version); err != nil {
		return nil, err
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	return file.Stat()
}
