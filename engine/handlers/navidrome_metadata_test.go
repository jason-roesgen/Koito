package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"
	"testing"

	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/internal/db/sqlite"
	"github.com/gabehf/koito/internal/models"
	"github.com/gabehf/koito/internal/navidrome"
	"github.com/stretchr/testify/require"
)

func TestNavidromeMetadataPreviewAndApply(t *testing.T) {
	checkMetadataFlow(t, 51, 3)
}

func BenchmarkNavidromeMetadata9000(b *testing.B) {
	checkMetadataFlow(b, 9000, b.N)
}

func checkMetadataFlow(t testing.TB, size, runs int) {
	store, err := sqlite.NewInMemory()
	require.NoError(t, err)
	t.Cleanup(func() { store.Close(context.Background()) })
	require.NoError(t, store.Exec(fmt.Sprintf(`
		INSERT INTO users (id,username,password) VALUES (1,'test','test');
		WITH RECURSIVE n(x) AS (VALUES(1) UNION ALL SELECT x+1 FROM n WHERE x<%d)
		INSERT INTO releases(id) SELECT x FROM n;
		INSERT INTO release_aliases SELECT id,'Album '||id,'test',1 FROM releases;
		INSERT INTO artists(id) VALUES (1);
		INSERT INTO artist_aliases VALUES (1,'Test Artist','test',1);
		WITH RECURSIVE n(x) AS (VALUES(1) UNION ALL SELECT x+1 FROM n WHERE x<%d)
		INSERT INTO tracks(id,release_id,duration) SELECT x,(x-1)/10+1,200 FROM n;
		INSERT INTO track_aliases SELECT id,'Song '||id,'test',1 FROM tracks;
		INSERT INTO artist_tracks SELECT 1,id,1 FROM tracks;
		INSERT INTO listens(track_id,listened_at,user_id) SELECT id,1,1 FROM tracks
	`, (size+9)/10, size)))
	var calls atomic.Int64
	var broken atomic.Bool
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		q := r.URL.Query()
		if broken.Load() || r.URL.Path != "/rest/search3" || q.Get("u") != "fixture" || q.Get("t") != "fake-secret" ||
			!q.Has("query") || q.Get("musicFolderId") != "folder" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		result := map[string]any{}
		if q.Get("songCount") != "0" {
			offset, _ := strconv.Atoi(q.Get("songOffset"))
			limit, _ := strconv.Atoi(q.Get("songCount"))
			items := []map[string]any{}
			for index := offset + 1; index <= min(size, offset+limit); index++ {
				items = append(items, map[string]any{"id": fmt.Sprint(index), "title": fmt.Sprintf("Song %d", index),
					"artist": "Test Artist", "album": fmt.Sprintf("Album %d", (index-1)/10+1), "albumId": fmt.Sprintf("album-%d", (index-1)/10+1), "duration": 200, "track": (index-1)%10 + 1,
					"genres": []map[string]string{{"name": "Rock"}}, "moods": []string{"Calm"}, "bpm": 130})
			}
			result["song"] = items
		} else {
			offset, _ := strconv.Atoi(q.Get("albumOffset"))
			limit, _ := strconv.Atoi(q.Get("albumCount"))
			items := []map[string]any{}
			for index := offset + 1; index <= min((size+9)/10, offset+limit); index++ {
				items = append(items, map[string]any{"id": fmt.Sprintf("album-%d", index), "name": fmt.Sprintf("Album %d", index),
					"songCount": min(10, size-(index-1)*10), "releaseDate": map[string]any{"year": 2026}, "releaseTypes": []string{"Album"}})
			}
			result["album"] = items
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"subsonic-response": map[string]any{"status": "ok", "searchResult3": result}})
	}))
	t.Cleanup(mock.Close)
	router := metadataRouter(store, func() (bool, string, string, string) {
		return true, mock.URL, "u=fixture&t=fake-secret&s=salt", "folder"
	})
	send := func(method, path string, user *models.User) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, nil)
		if user != nil {
			r = r.WithContext(context.WithValue(r.Context(), middleware.UserContextKey, user))
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		require.NotContains(t, w.Body.String(), "fake-secret")
		return w
	}
	admin := &models.User{ID: 1, Role: models.UserRoleAdmin}
	admin2 := &models.User{ID: 2, Role: models.UserRoleAdmin}
	require.Equal(t, 403, send("GET", "/", nil).Code)
	require.Equal(t, 403, send("POST", "/preview", &models.User{ID: 3, Role: models.UserRoleUser}).Code)
	require.Equal(t, 409, send("POST", "/apply/arbitrary", admin).Code)
	require.Zero(t, calls.Load())
	if b, ok := t.(*testing.B); ok {
		b.ReportAllocs()
		b.ResetTimer()
	}
	pages := (size+249)/250 + ((size+9)/10+249)/250 + 2
	for run := range runs {
		w := send("POST", "/preview", admin)
		require.Equal(t, 200, w.Code, w.Body.String())
		var preview struct {
			ID     string           `json:"preview_id"`
			Report navidrome.Report `json:"report"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &preview))
		require.Equal(t, size, preview.Report.Matched)
		require.Equal(t, size, preview.Report.Discovered)
		require.EqualValues(t, size*200, preview.Report.Fields["genre"].Seconds)
		require.Equal(t, size, preview.Report.Fields["album_tracklist"].Tracks)
		if _, isBenchmark := t.(*testing.B); !isBenchmark {
			status := send("GET", "/", admin)
			if run == 0 {
				require.Contains(t, status.Body.String(), `"report":null`)
			}
			require.Equal(t, 409, send("POST", "/apply/"+preview.ID, admin2).Code)
		}
		require.Equal(t, 200, send("POST", "/apply/"+preview.ID, admin).Code)
	}
	if b, ok := t.(*testing.B); ok {
		b.StopTimer()
		b.ReportMetric(float64(calls.Load())/float64(runs), "pages/op")
	}
	require.EqualValues(t, runs*pages, calls.Load())
	require.Contains(t, send("GET", "/", admin).Body.String(), fmt.Sprintf(`"matched":%d`, size))
	broken.Store(true)
	require.Equal(t, 502, send("POST", "/preview", admin).Code)
	require.Contains(t, send("GET", "/", admin).Body.String(), fmt.Sprintf(`"matched":%d`, size))
	listens, err := store.Count("SELECT COUNT(*) FROM listens")
	require.NoError(t, err)
	require.Equal(t, size, listens)
}
