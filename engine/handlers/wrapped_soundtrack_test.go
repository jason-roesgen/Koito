package handlers

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gabehf/koito/internal/db"
	chimiddleware "github.com/go-chi/chi/v5/middleware"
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

func TestWrappedSoundtrackWriteDeadlineStaysWithinStreamLimit(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	require.Equal(t, now.Add(soundtrackWriteIdle), soundtrackWriteDeadline(now, now.Add(soundtrackStreamLimit)))
	limit := now.Add(soundtrackWriteIdle / 2)
	require.Equal(t, limit, soundtrackWriteDeadline(now, limit))
}

// soundtrackProxy serves serveSoundtrack behind chi's wrapped response writer,
// as the production logger middleware does, with the given server write timeout.
func soundtrackProxy(t *testing.T, upstream string, writeTimeout, limit time.Duration, done chan<- struct{}) *httptest.Server {
	proxy := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer close(done)
		ctx, cancel := context.WithTimeout(r.Context(), limit)
		defer cancel()
		serveSoundtrack(chimiddleware.NewWrapResponseWriter(w, r.ProtoMajor), ctx, upstream, "u=test&p=secret", "song", "")
	}))
	proxy.Config.WriteTimeout = writeTimeout
	proxy.Start()
	t.Cleanup(proxy.Close)
	return proxy
}

// streamingUpstream writes chunks until count is reached or the request ends,
// and closes canceled when the proxy abandons the upstream request.
// The caller must not reuse canceled for a finite stream that completes.
func streamingUpstream(t *testing.T, chunk []byte, count int, interval time.Duration, canceled chan<- struct{}) *httptest.Server {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "audio/mpeg")
		w.WriteHeader(http.StatusOK)
		for i := 0; count < 0 || i < count; i++ {
			if _, err := w.Write(chunk); err != nil {
				close(canceled) // the proxy closed the upstream connection
				return
			}
			w.(http.Flusher).Flush()
			select {
			case <-r.Context().Done():
				close(canceled)
				return
			case <-time.After(interval):
			}
		}
	}))
	t.Cleanup(upstream.Close)
	return upstream
}

func TestWrappedSoundtrackOutlastsServerWriteTimeout(t *testing.T) {
	chunk := bytes.Repeat([]byte{0xff}, 8<<10)
	upstream := streamingUpstream(t, chunk, 8, 60*time.Millisecond, make(chan struct{}))
	done := make(chan struct{})
	proxy := soundtrackProxy(t, upstream.URL, 150*time.Millisecond, soundtrackStreamLimit, done)

	resp, err := http.Get(proxy.URL)
	require.NoError(t, err)
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err, "the stream must not be cut off by the server's fixed write timeout")
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Len(t, body, 8*len(chunk))
	<-done
}

func TestWrappedSoundtrackStreamLimitCancelsUpstream(t *testing.T) {
	canceled := make(chan struct{})
	upstream := streamingUpstream(t, bytes.Repeat([]byte{0xff}, 1<<10), -1, 20*time.Millisecond, canceled)
	done := make(chan struct{})
	proxy := soundtrackProxy(t, upstream.URL, time.Minute, 300*time.Millisecond, done)

	resp, err := http.Get(proxy.URL)
	require.NoError(t, err)
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	for name, signal := range map[string]chan struct{}{"proxy handler": done, "upstream request": canceled} {
		select {
		case <-signal:
		case <-time.After(5 * time.Second):
			t.Fatalf("%s was not released after the total stream limit", name)
		}
	}
}

func TestWrappedSoundtrackStalledClientReleasesStream(t *testing.T) {
	idle := soundtrackWriteIdle
	soundtrackWriteIdle = 100 * time.Millisecond
	t.Cleanup(func() { soundtrackWriteIdle = idle })
	canceled := make(chan struct{})
	upstream := streamingUpstream(t, bytes.Repeat([]byte{0xff}, 256<<10), -1, time.Millisecond, canceled)
	done := make(chan struct{})
	proxy := soundtrackProxy(t, upstream.URL, time.Minute, soundtrackStreamLimit, done)

	// Open the stream and never read it, so the proxy's writes block.
	conn, err := net.Dial("tcp", proxy.Listener.Addr().String())
	require.NoError(t, err)
	defer conn.Close()
	_, err = fmt.Fprintf(conn, "GET / HTTP/1.1\r\nHost: koito\r\n\r\n")
	require.NoError(t, err)
	for name, signal := range map[string]chan struct{}{"proxy handler": done, "upstream request": canceled} {
		select {
		case <-signal:
		case <-time.After(10 * time.Second):
			t.Fatalf("%s was not released for a stalled client", name)
		}
	}
}
