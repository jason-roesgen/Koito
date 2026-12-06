package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gabehf/koito/internal/cfg"
	"github.com/gabehf/koito/internal/db"
	"github.com/go-chi/chi/v5"
)

const (
	soundtrackSearchLimit = 100
	// soundtrackStreamLimit bounds one proxied stream in total.
	soundtrackStreamLimit = 30 * time.Minute
)

// soundtrackWriteIdle is the rolling write deadline while audio is flowing. It
// replaces the server's fixed WriteTimeout for this response only, so a stalled
// client still releases its stream slot. A variable so tests can shorten it.
var soundtrackWriteIdle = 2 * time.Minute

var soundtrackRange = regexp.MustCompile(`^bytes=([0-9]{1,19}-[0-9]{0,19}|-[0-9]{1,19})$`)
var soundtrackHTTP = func() *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.ResponseHeaderTimeout = 12 * time.Second
	return &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}()

type soundtrackSong struct {
	ID, Title, Artist, Album string
	MusicBrainzID            string `json:"musicBrainzId"`
	Duration                 int64
}

func WrappedSoundtrackStatus() http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if !cfg.WrappedSoundtrackEnabled() {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func WrappedSoundtrack(store db.WrappedSoundtrackStore) http.HandlerFunc {
	active := make(chan struct{}, 8)
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if !cfg.WrappedSoundtrackEnabled() || r.Method != http.MethodGet ||
			r.Header.Get("Sec-Fetch-Site") == "cross-site" || r.Header.Get("Sec-Fetch-Site") == "same-site" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 32)
		if err != nil || id < 1 {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		rangeValue := r.Header.Get("Range")
		if rangeValue != "" && !soundtrackRange.MatchString(rangeValue) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		select {
		case active <- struct{}{}:
			defer func() { <-active }()
		default:
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()
		recording, err := store.GetWrappedRecording(ctx, int32(id))
		if err != nil {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		server, params := cfg.SubsonicUrl(), cfg.SubsonicParams()
		songID, err := resolveSoundtrack(ctx, server, params, recording)
		if err != nil {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		if songID == "" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		stream, end := context.WithTimeout(r.Context(), soundtrackStreamLimit)
		defer end()
		serveSoundtrack(w, stream, server, params, songID, rangeValue)
	}
}

func soundtrackRequest(ctx context.Context, server, auth, endpoint string, query url.Values) (*http.Request, error) {
	return subsonicRequest(ctx, server, auth, endpoint, query, "koito-wrapped", "Koito Wrapped")
}

func subsonicRequest(ctx context.Context, server, auth, endpoint string, query url.Values, client, userAgent string) (*http.Request, error) {
	base, err := url.Parse(server)
	values, authErr := url.ParseQuery(auth)
	if err != nil || authErr != nil || base.Hostname() == "" || (base.Scheme != "https" && base.Scheme != "http") ||
		base.User != nil || base.RawQuery != "" || base.Fragment != "" {
		return nil, errors.New("invalid Subsonic configuration")
	}
	for _, key := range []string{"u", "p", "s", "t", "apiKey"} {
		if value := values.Get(key); value != "" {
			query.Set(key, value)
		}
	}
	query.Set("c", client)
	query.Set("v", "1.16.1")
	query.Set("f", "json")
	base.Path = strings.TrimRight(base.Path, "/") + "/rest/" + endpoint
	base.RawPath = ""
	base.RawQuery = query.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base.String(), nil)
	if err == nil {
		req.Header.Set("User-Agent", userAgent)
	}
	return req, err
}

func resolveSoundtrack(ctx context.Context, server, auth string, recording db.WrappedRecording) (string, error) {
	query := recording.MusicBrainzID
	if query == "" {
		if recording.Title == "" || recording.Artist == "" || recording.Album == "" || recording.Duration <= 0 {
			return "", nil
		}
		query = recording.Title
	}
	req, err := soundtrackRequest(ctx, server, auth, "search3", url.Values{
		"query": {query}, "songCount": {strconv.Itoa(soundtrackSearchLimit)}, "albumCount": {"0"}, "artistCount": {"0"},
	})
	if err != nil {
		return "", err
	}
	resp, err := soundtrackHTTP.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var result struct {
		Response struct {
			Status string
			Search struct {
				Songs []soundtrackSong `json:"song"`
			} `json:"searchResult3"`
		} `json:"subsonic-response"`
	}
	if resp.StatusCode != http.StatusOK {
		return "", errors.New("soundtrack lookup failed")
	}
	const limit = 2 << 20
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || len(body) > limit || json.Unmarshal(body, &result) != nil || result.Response.Status != "ok" {
		return "", errors.New("invalid soundtrack search response")
	}
	return uniqueSoundtrack(recording, result.Response.Search.Songs), nil
}

func uniqueSoundtrack(recording db.WrappedRecording, candidates []soundtrackSong) string {
	if len(candidates) >= soundtrackSearchLimit {
		return ""
	}
	same := func(a, b string) bool {
		normalize := func(v string) string { return strings.Join(strings.Fields(v), " ") }
		return b != "" && strings.EqualFold(normalize(a), normalize(b))
	}
	var id string
	for _, song := range candidates {
		match := same(song.MusicBrainzID, recording.MusicBrainzID)
		if recording.MusicBrainzID == "" {
			match = same(song.Title, recording.Title) && same(song.Artist, recording.Artist) && same(song.Album, recording.Album) &&
				recording.Duration > 0 && song.Duration > 0 && song.Duration >= recording.Duration-2 && song.Duration <= recording.Duration+2
		}
		if match && song.ID != "" {
			if id != "" && id != song.ID {
				return ""
			}
			id = song.ID
		}
	}
	return id
}

func serveSoundtrack(w http.ResponseWriter, ctx context.Context, server, auth, id, rangeValue string) {
	req, err := soundtrackRequest(ctx, server, auth, "stream", url.Values{"id": {id}, "format": {"mp3"}, "maxBitRate": {"128"}})
	if err != nil {
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	if rangeValue != "" {
		req.Header.Set("Range", rangeValue)
	}
	resp, err := soundtrackHTTP.Do(req)
	if err != nil {
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusRequestedRangeNotSatisfiable {
		w.Header().Set("Content-Range", resp.Header.Get("Content-Range"))
		w.WriteHeader(resp.StatusCode)
		return
	}
	media, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	switch media {
	case "audio/mpeg", "audio/mp3", "audio/flac", "audio/ogg", "audio/opus", "audio/mp4", "audio/aac", "audio/wav", "audio/x-wav":
	default:
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	for _, header := range []string{"Content-Type", "Content-Length", "Content-Range", "Accept-Ranges"} {
		if value := resp.Header.Get(header); value != "" {
			w.Header().Set(header, value)
		}
	}
	w.WriteHeader(resp.StatusCode)
	copySoundtrack(w, resp.Body, ctx)
}

// soundtrackWriteDeadline returns the next rolling write deadline, never later
// than the stream's total deadline.
func soundtrackWriteDeadline(now, limit time.Time) time.Time {
	if next := now.Add(soundtrackWriteIdle); next.Before(limit) {
		return next
	}
	return limit
}

// copySoundtrack streams the upstream body and extends the connection's write
// deadline before each write. The context's deadline bounds the total duration;
// its cancellation aborts the upstream read, and the caller closes the body.
func copySoundtrack(w http.ResponseWriter, body io.Reader, ctx context.Context) {
	limit, ok := ctx.Deadline()
	if !ok {
		limit = time.Now().Add(soundtrackStreamLimit)
	}
	control := http.NewResponseController(w)
	buffer := make([]byte, 32<<10)
	for {
		n, readErr := body.Read(buffer)
		if n > 0 {
			if ctx.Err() != nil {
				return
			}
			if err := control.SetWriteDeadline(soundtrackWriteDeadline(time.Now(), limit)); err != nil && !errors.Is(err, http.ErrNotSupported) {
				return
			}
			if _, err := w.Write(buffer[:n]); err != nil {
				return
			}
		}
		if readErr != nil {
			return
		}
	}
}
