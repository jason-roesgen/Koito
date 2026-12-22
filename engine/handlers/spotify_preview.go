package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/spotifyhistory"
	"github.com/gabehf/koito/internal/utils"
)

func spotifyHistoryPreviewHandler(store db.SpotifyHistoryPreviewStore, slot chan struct{}) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
		user := middleware.GetUserFromContext(r.Context())
		if user == nil {
			utils.WriteError(w, "session required", http.StatusUnauthorized)
			return
		}
		if r.Header.Get("X-Koito-Spotify-Preview") != "1" {
			utils.WriteError(w, "preview header required", http.StatusBadRequest)
			return
		}
		query := r.URL.Query()
		policy := spotifyhistory.Policy{Mode: query.Get("policy")}
		if raw := query.Get("minimum_ms"); raw != "" {
			var err error
			policy.MinimumMS, err = strconv.ParseInt(raw, 10, 64)
			if err != nil {
				utils.WriteError(w, "invalid minimum duration", http.StatusBadRequest)
				return
			}
		}
		if !policy.Valid() {
			utils.WriteError(w, "invalid eligibility policy", http.StatusBadRequest)
			return
		}
		if r.ContentLength > spotifyhistory.MaxUpload {
			utils.WriteError(w, "upload exceeds the preview limit", http.StatusRequestEntityTooLarge)
			return
		}
		select {
		case slot <- struct{}{}:
			defer func() { <-slot }()
		default:
			w.Header().Set("Retry-After", "5")
			utils.WriteError(w, "another Spotify preview is running", http.StatusTooManyRequests)
			return
		}
		deadline := time.Now().Add(4 * time.Minute)
		control := http.NewResponseController(w)
		for _, err := range []error{control.SetReadDeadline(deadline), control.SetWriteDeadline(deadline)} {
			if err != nil && !errors.Is(err, http.ErrNotSupported) {
				utils.WriteError(w, "could not set preview deadline", http.StatusInternalServerError)
				return
			}
		}
		ctx, cancel := context.WithDeadline(r.Context(), deadline)
		defer cancel()
		r.Body = http.MaxBytesReader(w, r.Body, spotifyhistory.MaxUpload)
		defer r.Body.Close()
		var oversized bool
		r.Body = &spotifyLimitObserver{ReadCloser: r.Body, oversized: &oversized}
		reader, err := r.MultipartReader()
		if err != nil {
			utils.WriteError(w, "select one or more history JSON files", http.StatusBadRequest)
			return
		}
		files := func(visit func(io.Reader) error) error {
			for {
				part, err := reader.NextPart()
				if errors.Is(err, io.EOF) {
					return nil
				}
				if err != nil {
					return spotifyhistory.ErrMalformed
				}
				if part.FormName() != "history" || part.FileName() == "" {
					return spotifyhistory.ErrFormat
				}
				if err = visit(part); err != nil {
					return err
				}
				if err = part.Close(); err != nil {
					return spotifyhistory.ErrMalformed
				}
			}
		}
		writeSpotifyAnalysis(ctx, w, func() bool { return oversized }, func(progress func(spotifyhistory.Progress) error) (spotifyhistory.Report, error) {
			return store.PreviewSpotifyHistory(ctx, user.ID, query.Get("account"), policy, files, progress)
		})
	}
}

func writeSpotifyAnalysis(ctx context.Context, w http.ResponseWriter, oversized func() bool,
	analyze func(func(spotifyhistory.Progress) error) (spotifyhistory.Report, error)) {
	control := http.NewResponseController(w)
	started := false
	send := func(message any) error {
		encoded, err := json.Marshal(message)
		if err != nil {
			return err
		}
		if !started {
			w.Header().Set("Content-Type", "application/x-ndjson")
			w.Header().Set("X-Accel-Buffering", "no")
			started = true
		}
		if _, err := w.Write(append(encoded, '\n')); err != nil {
			return err
		}
		if err := control.Flush(); err != nil && !errors.Is(err, http.ErrNotSupported) {
			return err
		}
		return nil
	}
	report, err := analyze(func(progress spotifyhistory.Progress) error {
		return send(map[string]any{"progress": progress})
	})
	if err == nil {
		err = send(map[string]any{"report": report})
		if err == nil {
			return
		}
		// Marshal happens before writing. If the report cannot be
		// encoded, a started stream still receives a terminal error.
		var invalid *json.MarshalerError
		var unsupported *json.UnsupportedValueError
		if !errors.As(err, &invalid) && !errors.As(err, &unsupported) {
			return // Connection or response deadline failed.
		}
	}
	if ctx.Err() != nil {
		return
	}
	status, message := http.StatusInternalServerError, "Spotify history preview failed"
	switch {
	case oversized() || errors.Is(err, spotifyhistory.ErrLimit):
		status, message = http.StatusRequestEntityTooLarge, "history exceeds the preview limits"
	case errors.Is(err, spotifyhistory.ErrDraftBusy):
		status, message = http.StatusTooManyRequests, err.Error()
	case errors.Is(err, spotifyhistory.ErrDraftUnavailable):
		status, message = http.StatusNotFound, err.Error()
	case errors.Is(err, spotifyhistory.ErrPlanStale), errors.Is(err, spotifyhistory.ErrPlanConflict):
		status, message = http.StatusConflict, err.Error()
	case errors.Is(err, spotifyhistory.ErrAccount):
		status, message = http.StatusBadRequest, err.Error()
	case errors.Is(err, spotifyhistory.ErrMalformed), errors.Is(err, spotifyhistory.ErrFormat):
		status, message = http.StatusBadRequest, err.Error()
	default:
		// Do not log arbitrary parser errors, filenames or event contents.
		logger.FromContext(ctx).Warn().Msg("Spotify history preview could not complete")
	}
	if started {
		_ = send(map[string]string{"error": message})
	} else {
		utils.WriteError(w, message, status)
	}
}

type spotifyLimitObserver struct {
	io.ReadCloser
	oversized *bool
}

func (r *spotifyLimitObserver) Read(p []byte) (int, error) {
	n, err := r.ReadCloser.Read(p)
	var limit *http.MaxBytesError
	if errors.As(err, &limit) {
		*r.oversized = true
	}
	return n, err
}
