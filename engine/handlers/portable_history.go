package handlers

import (
	"context"
	"errors"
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
)

const portableMediaType = "application/x-ndjson"

func PortableHistoryRoutes(r chi.Router, store db.PortableHistoryStore) {
	slot := make(chan struct{}, 1)
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
		info, err := spoolPortableExport(ctx, store, owner, file)
		if err != nil {
			logger.FromContext(ctx).Err(err).Msg("portable history export")
			utils.WriteError(w, "could not complete portable export", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", portableMediaType)
		w.Header().Set("Content-Disposition", `attachment; filename="koito-history-v2.ndjson"`)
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
			utils.WriteError(w, "expected a v2 NDJSON history file", http.StatusUnsupportedMediaType)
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
		r.Body = http.MaxBytesReader(w, r.Body, portable.MaxFile)
		defer r.Body.Close()
		result, err := store.RestorePortableHistory(ctx, owner, r.Body, mode == "preview")
		if err == nil {
			utils.WriteJSON(w, http.StatusOK, result)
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

func spoolPortableExport(ctx context.Context, store db.PortableHistoryStore, owner int32, file *os.File) (os.FileInfo, error) {
	if err := store.ExportPortableHistory(ctx, owner, file); err != nil {
		return nil, err
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	return file.Stat()
}
