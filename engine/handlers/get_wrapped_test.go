package handlers

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/internal/cfg"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/require"
)

// blockingWrappedStore holds each generation until released or canceled.
type blockingWrappedStore struct {
	started chan struct{}
	release chan error
}

func (s *blockingWrappedStore) GetWrappedYear(ctx context.Context, period db.WrappedPeriod, rankBy string) (*db.WrappedYear, error) {
	s.started <- struct{}{}
	select {
	case err := <-s.release:
		if err != nil {
			return nil, err
		}
		return &db.WrappedYear{SchemaVersion: db.WrappedSchemaVersion, Period: period, RankBy: rankBy}, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func serveWrapped(handler http.Handler, ctx context.Context) <-chan int {
	code := make(chan int, 1)
	go func() {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/?year=2025&tz=UTC", nil).WithContext(ctx))
		code <- response.Code
	}()
	return code
}

func TestWrappedLiveGenerationLimitsConcurrency(t *testing.T) {
	require.NoError(t, cfg.Load(func(string) string { return "" }, "test"))
	store := &blockingWrappedStore{started: make(chan struct{}, 4), release: make(chan error, 4)}
	handler := getWrappedHandler(store, time.Minute)

	// Two generations occupy both slots.
	first, second := serveWrapped(handler, context.Background()), serveWrapped(handler, context.Background())
	<-store.started
	<-store.started

	busy := httptest.NewRecorder()
	handler.ServeHTTP(busy, httptest.NewRequest(http.MethodGet, "/?year=2025", nil))
	require.Equal(t, http.StatusTooManyRequests, busy.Code)
	require.NotEmpty(t, busy.Header().Get("Retry-After"))
	require.JSONEq(t, `{"error":"Wrapped generation is busy. Try again shortly."}`, busy.Body.String())

	// Validation errors are answered without taking a slot.
	invalid := httptest.NewRecorder()
	handler.ServeHTTP(invalid, httptest.NewRequest(http.MethodGet, "/?rank_by=skips", nil))
	require.Equal(t, http.StatusBadRequest, invalid.Code)

	// A successful generation and a failed one both release their slots.
	// Either waiting request may receive either outcome.
	store.release <- nil
	store.release <- errors.New("database unavailable")
	require.ElementsMatch(t, []int{http.StatusOK, http.StatusInternalServerError}, []int{<-first, <-second})

	third, fourth := serveWrapped(handler, context.Background()), serveWrapped(handler, context.Background())
	<-store.started
	<-store.started
	store.release <- nil
	store.release <- nil
	require.Equal(t, http.StatusOK, <-third)
	require.Equal(t, http.StatusOK, <-fourth)
}

func TestWrappedLiveGenerationReleasesSlotOnCancellationAndTimeout(t *testing.T) {
	require.NoError(t, cfg.Load(func(string) string { return "" }, "test"))
	store := &blockingWrappedStore{started: make(chan struct{}, 4), release: make(chan error, 4)}
	handler := getWrappedHandler(store, 100*time.Millisecond)

	// A client disconnect and the generation timeout each release a slot.
	ctx, cancel := context.WithCancel(context.Background())
	canceled := serveWrapped(handler, ctx)
	timedOut := serveWrapped(handler, context.Background())
	<-store.started
	<-store.started
	cancel()
	require.Equal(t, http.StatusInternalServerError, <-canceled)
	require.Equal(t, http.StatusServiceUnavailable, <-timedOut)

	for range wrappedLiveConcurrency {
		store.release <- nil
	}
	codes := []<-chan int{serveWrapped(handler, context.Background()), serveWrapped(handler, context.Background())}
	for _, code := range codes {
		<-store.started
		require.Equal(t, http.StatusOK, <-code)
	}
}

func (s *blockingWrappedStore) GetScopedWrappedYear(ctx context.Context, opts db.WrappedGeneration) (*db.WrappedYear, error) {
	return s.GetWrappedYear(ctx, opts.Period, opts.RankBy)
}

type blockingWrappedArchive struct {
	db.WrappedPersonalArchiveStore
	generation *blockingWrappedStore
}

func (s blockingWrappedArchive) StageWrappedEdition(ctx context.Context, opts db.WrappedGeneration, _ string) (*db.WrappedEditionPreview, error) {
	report, err := s.generation.GetScopedWrappedYear(ctx, opts)
	if err != nil {
		return nil, err
	}
	return &db.WrappedEditionPreview{Reference: "2faef7bd-a78b-45fa-bf08-d561f1c158cb", Report: report}, nil
}

func TestWrappedLegacyPersonalAndPreviewShareLiveLimit(t *testing.T) {
	require.NoError(t, cfg.Load(func(key string) string {
		if key == cfg.FORCE_TZ {
			return "Europe/Berlin"
		}
		return ""
	}, "test"))
	store := &blockingWrappedStore{started: make(chan struct{}, 3), release: make(chan error, 3)}
	legacy, personal, active := WrappedHandlers(store, store, nil)
	archive := chi.NewRouter()
	WrappedPersonalEditionRoutes(archive, blockingWrappedArchive{generation: store}, "test", active, nil)
	auth := context.WithValue(context.Background(), middleware.UserContextKey, &models.User{ID: 1})
	stage := func() *httptest.ResponseRecorder {
		response := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/wrapped/personal-editions/preview?tz=UTC", strings.NewReader(`{"year":2024}`))
		archive.ServeHTTP(response, req.WithContext(auth))
		return response
	}
	first := serveWrapped(legacy, context.Background())
	second := make(chan int, 1)
	go func() { second <- stage().Code }()
	<-store.started
	<-store.started
	busy := httptest.NewRecorder()
	personal.ServeHTTP(busy, httptest.NewRequest(http.MethodGet, "/?year=2024", nil).WithContext(auth))
	for _, response := range []*httptest.ResponseRecorder{busy, stage()} {
		require.Equal(t, http.StatusTooManyRequests, response.Code)
		require.Equal(t, "private, no-store", response.Header().Get("Cache-Control"))
		require.Equal(t, "5", response.Header().Get("Retry-After"))
	}
	store.release <- nil
	store.release <- nil
	require.Equal(t, http.StatusOK, <-first)
	require.Equal(t, http.StatusCreated, <-second)
}
