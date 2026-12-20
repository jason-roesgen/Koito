package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/internal/cfg"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
	"github.com/stretchr/testify/require"
)

type blockingChartsStore struct{ started chan struct{} }

func (s blockingChartsStore) GetPersonalCharts(ctx context.Context, _ db.PersonalChartOptions) (*db.PersonalCharts, error) {
	close(s.started)
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestPersonalChartsValidationAndConcurrency(t *testing.T) {
	require.NoError(t, cfg.Load(func(string) string { return "" }, "test"))
	store := blockingChartsStore{started: make(chan struct{})}
	handler, scoped := PersonalChartsHandlers(store)
	for _, q := range []string{"kind=tracks", "period=daily", "rank_by=measured", "rank_by=Time", "rank_by=%20plays", "view=summary",
		"view=history&id=0", "view=history&id=2147483648", "page=0", "limit=101", "movement=arbitrary", "tz=Invalid/Test",
		"at=2024-12-31", "at=2025-02-30", "view=race&from=2000-01-03", "from=2024-01-08&to=2024-01-01"} {
		result := httptest.NewRecorder()
		handler(result, httptest.NewRequest(http.MethodGet, "/?"+q, nil))
		require.Equal(t, http.StatusBadRequest, result.Code, q)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var work sync.WaitGroup
	work.Go(func() {
		handler(httptest.NewRecorder(), httptest.NewRequestWithContext(ctx, http.MethodGet, "/", nil))
	})
	select {
	case <-store.started:
	case <-time.After(time.Second):
		t.Fatal("chart request did not start")
	}
	result := httptest.NewRecorder()
	handler(result, httptest.NewRequest(http.MethodGet, "/", nil))
	require.Equal(t, http.StatusTooManyRequests, result.Code)
	require.Equal(t, "1", result.Header().Get("Retry-After"))
	scopedResult := httptest.NewRecorder()
	session := context.WithValue(context.Background(), middleware.UserContextKey, &models.User{ID: 1})
	scoped(scopedResult, httptest.NewRequestWithContext(session, http.MethodGet, "/?source=spotify", nil))
	require.Equal(t, http.StatusTooManyRequests, scopedResult.Code)
	require.Equal(t, "1", scopedResult.Header().Get("Retry-After"))

	cancel()
	work.Wait()
}

func TestPersonalChartsRankingOptions(t *testing.T) {
	for _, metric := range []string{"", "plays", "time"} {
		o, err := personalChartOptions(url.Values{"rank_by": {metric}}, time.Now(), time.UTC)
		require.NoError(t, err)
		if metric == "" {
			metric = "plays"
		}
		require.Equal(t, metric, o.Metric)
	}
}
