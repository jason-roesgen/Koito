package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/internal/cfg"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/db/sqlite"
	"github.com/gabehf/koito/internal/mbz"
	"github.com/gabehf/koito/internal/memkv"
	"github.com/gabehf/koito/internal/models"
	"github.com/stretchr/testify/require"
)

type blockedListenStore struct {
	*sqlite.Sqlite
	first            sync.Once
	entered, release chan struct{}
}

func (s *blockedListenStore) SaveListen(ctx context.Context, opts db.SaveListenOpts) error {
	block := false
	s.first.Do(func() {
		block = true
		close(s.entered)
	})
	if block {
		select {
		case <-s.release:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return s.Sqlite.SaveListen(ctx, opts)
}

func TestConcurrentListenBrainzSubmissions(t *testing.T) {
	dir := t.TempDir()
	settings := map[string]string{
		cfg.CONFIG_DIR_ENV: dir, cfg.DISABLE_MUSICBRAINZ_ENV: "true",
		cfg.DISABLE_DEEZER_ENV: "true", cfg.DISABLE_COVER_ART_ARCHIVE_ENV: "true",
	}
	require.NoError(t, cfg.Load(func(key string) string { return settings[key] }, "test"))
	t.Cleanup(func() { memkv.Store.Delete("1") })
	const second = 1700000000
	for _, tc := range []struct {
		name  string
		owner int32
		at    int64
		kind  LbzListenType
		want  int
	}{
		{"different owners", 2, second, ListenTypeSingle, 2},
		{"different timestamps", 1, second + 1, ListenTypeSingle, 2},
		{"replay", 1, second, ListenTypeSingle, 1},
		{"playing now", 1, 0, ListenTypePlayingNow, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base, err := sqlite.NewInMemory()
			require.NoError(t, err)
			require.NoError(t, base.Exec(`INSERT INTO users(id,username,password) VALUES(1,'fixture-one','unused'),(2,'fixture-two','unused')`))
			store := &blockedListenStore{Sqlite: base, entered: make(chan struct{}), release: make(chan struct{})}
			handler := LbzSubmitListenHandler(store, &mbz.MbzErrorCaller{})
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			var release sync.Once
			defer release.Do(func() { close(store.release) })
			run := func(owner int32, at int64, kind LbzListenType) <-chan int {
				body, err := json.Marshal(LbzSubmitListenRequest{ListenType: kind, Payload: []LbzSubmitListenPayload{{
					ListenedAt: at, TrackMeta: LbzTrackMeta{
						ArtistName: "Generated artist", TrackName: "Generated track", ReleaseName: "Generated release",
					},
				}}})
				require.NoError(t, err)
				req := httptest.NewRequestWithContext(context.WithValue(ctx, middleware.UserContextKey, &models.User{ID: owner}),
					http.MethodPost, "/submit-listens", bytes.NewReader(body))
				result := make(chan int, 1)
				go func() {
					w := httptest.NewRecorder()
					handler(w, req)
					result <- w.Code
				}()
				return result
			}
			first := run(1, second, ListenTypeSingle)
			select {
			case <-store.entered:
			case code := <-first:
				t.Fatalf("first request exited before storage: %d", code)
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			secondResponse := run(tc.owner, tc.at, tc.kind)
			select {
			case code := <-secondResponse:
				require.Equal(t, http.StatusOK, code)
			case <-ctx.Done():
				t.Fatal("second request waited for the unrelated event write")
			}
			release.Do(func() { close(store.release) })
			require.Equal(t, http.StatusOK, <-first)
			count, err := store.Count("SELECT COUNT(*) FROM listens")
			require.NoError(t, err)
			require.Equal(t, tc.want, count)
			if tc.name == "replay" {
				for _, source := range []string{"navidrome", "spotify"} {
					require.NoError(t, store.Exec("UPDATE listens SET source=?,provenance='user_confirmed'", source))
					require.Equal(t, http.StatusOK, <-run(1, second, ListenTypeSingle))
					owned, err := store.Count("SELECT COUNT(*) FROM listens WHERE source=? AND user_id=1", source)
					require.NoError(t, err)
					require.Equal(t, 1, owned)
				}
				total, err := store.Count("SELECT COUNT(*) FROM listens")
				require.NoError(t, err)
				require.Equal(t, 1, total)
			}

			if tc.want == 2 {
				count, err := store.Count("SELECT COUNT(*) FROM listens WHERE user_id=? AND listened_at=?", tc.owner, tc.at)
				require.NoError(t, err)
				require.Equal(t, 1, count)
			}
		})
	}
}
