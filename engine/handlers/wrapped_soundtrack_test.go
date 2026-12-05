package handlers

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gabehf/koito/internal/db"
	"github.com/stretchr/testify/require"
)

func TestWrappedSoundtrackRequiresUniqueRecording(t *testing.T) {
	local := db.WrappedRecording{Title: "Track", Artist: "Artist", Album: "Release", Duration: 161}
	exact := soundtrackSong{ID: "1", Title: "TRACK", Artist: " Artist ", Album: "Release", Duration: 160}
	require.Equal(t, "1", uniqueSoundtrack(local, []soundtrackSong{exact}))
	remix := exact
	remix.ID, remix.Album = "2", "Remixes"
	require.Equal(t, "1", uniqueSoundtrack(local, []soundtrackSong{remix, exact}))
	remix.Album = exact.Album
	require.Empty(t, uniqueSoundtrack(local, []soundtrackSong{remix, exact}))
	local.MusicBrainzID = "expected"
	require.Empty(t, uniqueSoundtrack(local, []soundtrackSong{exact}))
	exact.MusicBrainzID = local.MusicBrainzID
	require.Equal(t, "1", uniqueSoundtrack(local, []soundtrackSong{exact, remix}))
	require.Empty(t, uniqueSoundtrack(local, append(make([]soundtrackSong, soundtrackSearchLimit-1), exact)))
}

func TestWrappedSoundtrackUsesOnlySearchAndStream(t *testing.T) {
	paths := make(chan string, 2)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths <- r.URL.Path
		if r.URL.Query().Get("u") != "test" || r.URL.Query().Get("c") != "koito-wrapped" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		switch r.URL.Path {
		case "/library/rest/search3":
			fmt.Fprint(w, `{"subsonic-response":{"status":"ok","searchResult3":{"song":[{"id":"local","musicBrainzId":"match"}]}}}`)
		case "/library/rest/stream":
			if r.Header.Get("Range") != "bytes=0-2" || r.URL.Query().Get("id") != "local" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			w.Header().Set("Content-Type", "audio/mpeg")
			w.Header().Set("Content-Range", "bytes 0-2/30")
			w.Header().Set("Set-Cookie", "upstream=ignored")
			w.WriteHeader(http.StatusPartialContent)
			fmt.Fprint(w, "ABC")
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer upstream.Close()
	ctx := context.Background()
	base := upstream.URL + "/library"
	id, err := resolveSoundtrack(ctx, base, "u=test&p=secret&c=ignored&endpoint=scrobble", db.WrappedRecording{MusicBrainzID: "match"})
	require.NoError(t, err)
	require.Equal(t, "local", id)
	output := httptest.NewRecorder()
	serveSoundtrack(output, ctx, base, "u=test&p=secret", id, "bytes=0-2")
	require.Equal(t, http.StatusPartialContent, output.Code)
	require.Equal(t, "ABC", output.Body.String())
	require.Equal(t, "bytes 0-2/30", output.Header().Get("Content-Range"))
	require.Empty(t, output.Header().Get("Set-Cookie"))
	require.Equal(t, "/library/rest/search3", <-paths)
	require.Equal(t, "/library/rest/stream", <-paths)
}

func TestWrappedSoundtrackRejectsRedirectsAndNonAudio(t *testing.T) {
	external := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("soundtrack must not follow redirects")
	}))
	defer external.Close()
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("id") == "non-audio" {
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, "{}")
			return
		}
		http.Redirect(w, r, external.URL, http.StatusFound)
	}))
	defer upstream.Close()
	ctx := context.Background()
	_, err := resolveSoundtrack(ctx, upstream.URL, "u=test&p=secret", db.WrappedRecording{MusicBrainzID: "match"})
	require.Error(t, err)
	for _, id := range []string{"redirect", "non-audio"} {
		output := httptest.NewRecorder()
		serveSoundtrack(output, ctx, upstream.URL, "u=test&p=secret", id, "")
		require.Equal(t, http.StatusBadGateway, output.Code)
		require.Empty(t, output.Header().Get("Location"))
	}
}
