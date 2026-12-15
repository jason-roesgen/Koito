package engine_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
	"github.com/gabehf/koito/internal/spotifyhistory"
	"github.com/stretchr/testify/require"
)

func TestSpotifyExecutionHTTPWithScrobbling(t *testing.T) {
	truncateTestData(t)
	t.Cleanup(func() { truncateTestData(t) })
	login(t)
	getApiKey(t, session)
	ctx := t.Context()
	require.NoError(t, store.Exec(`INSERT INTO artists(id) VALUES(9100);
		INSERT INTO artist_aliases VALUES(9100,'Fixture Artist','fixture',1);
		INSERT INTO releases(id) VALUES(9100);
		INSERT INTO release_aliases VALUES(9100,'Fixture Album','fixture',1);
		INSERT INTO tracks(id,release_id,duration) VALUES(9100,9100,120);
		INSERT INTO track_aliases VALUES(9100,'Fixture Song','fixture',1);
		INSERT INTO artist_tracks VALUES(9100,9100,1)`))
	account, err := store.CreateSpotifyAccount(ctx, 1, "Synthetic execution")
	require.NoError(t, err)
	outsider, err := store.SaveUser(ctx, db.SaveUserOpts{Username: "spotify-execution-fixture", Password: "Synthetic-fixture-password", Role: models.UserRoleUser})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Exec("DELETE FROM users WHERE id=?", outsider.ID)) })
	other, err := store.SaveSession(ctx, outsider.ID, time.Now().Add(time.Hour), false)
	require.NoError(t, err)

	const observations = 384
	var data strings.Builder
	data.WriteByte('[')
	for i := range observations {
		if i > 0 {
			data.WriteByte(',')
		}
		fmt.Fprintf(&data, `{"ts":"2020-01-01T00:00:00Z","offline":true,"offline_timestamp":%d,"spotify_track_uri":"spotify:track:AAAAAAAAAAAAAAAAAAAAAA","master_metadata_track_name":"Fixture Song","master_metadata_album_artist_name":"Fixture Artist","master_metadata_album_album_name":"Fixture Album","ms_played":1234,"reason_end":"trackdone"}`, 1577664000000+1000*i)
	}
	data.WriteByte(']')
	var drafts spotifyhistory.Drafts
	id, err := drafts.Start(1, account.ID, spotifyhistory.Policy{Mode: "completed"})
	require.NoError(t, err)
	defer drafts.Delete(1, id)
	_, err = drafts.Upload(ctx, 1, id, strings.NewReader(data.String()))
	require.NoError(t, err)
	var plan spotifyhistory.Plan
	require.NoError(t, drafts.Review(ctx, 1, id, func(ctx context.Context, account string, policy spotifyhistory.Policy, files []spotifyhistory.FileReceipt, records spotifyhistory.Observations) error {
		plan, err = store.PrepareSpotifyPlan(ctx, 1, account, policy, files, records, func(spotifyhistory.Progress) error { return nil })
		return err
	}))
	token, err := store.ChallengeSpotifyPlan(ctx, 1, plan.ID, plan.Revision)
	require.NoError(t, err)
	plan, err = store.ConfirmSpotifyPlan(ctx, 1, plan.ID, token)
	require.NoError(t, err)
	path := "/apis/spotify-history/plans/" + plan.ID + "/execution"
	send := func(method, path, body, cookie, site, key string) (int, http.Header, []byte) {
		t.Helper()
		req, err := http.NewRequestWithContext(ctx, method, host()+path, bytes.NewBufferString(body))
		require.NoError(t, err)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Koito-Spotify-Preview", "1")
		req.Header.Set("Sec-Fetch-Site", site)
		if cookie != "" {
			req.AddCookie(&http.Cookie{Name: "koito_session", Value: cookie})
		}
		if key != "" {
			req.Header.Set("Authorization", "Token "+key)
		}
		res, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer res.Body.Close()
		out, err := io.ReadAll(res.Body)
		require.NoError(t, err)
		return res.StatusCode, res.Header, out
	}
	request := func(method, path, body, cookie, site, key string, want int) []byte {
		t.Helper()
		status, _, out := send(method, path, body, cookie, site, key)
		require.Equal(t, want, status, "%s %s: %s", method, path, out)
		return out
	}
	start := fmt.Sprintf(`{"revision":%d}`, plan.Revision)
	request("POST", path+"/start", start, "", "same-origin", "", 401)
	request("POST", path+"/start", start, other.ID.String(), "same-origin", "", 404)
	request("POST", path+"/start", start, session, "cross-site", "", 403)
	request("POST", path+"/start", start, session, "same-origin", "", 200)
	status, err := store.GetSpotifyExecution(ctx, 1, plan.ID)
	require.NoError(t, err)
	require.Contains(t, []string{spotifyhistory.ExecutionRunning, spotifyhistory.ExecutionCompleted}, status.State)
	retries := 0
	for i := range 12 {
		listen := fmt.Sprintf(`{"listen_type":"single","payload":[{"listened_at":%d,"track_metadata":{"artist_name":"Scrobble Fixture Artist","track_name":"Scrobble Fixture Song","release_name":"Scrobble Fixture Album"}}]}`, 1640995200+i)
		deadline := time.Now().Add(10 * time.Second)
		for {
			code, headers, out := send("POST", "/apis/listenbrainz/1/submit-listens", listen, session, "same-origin", apikey)
			if code == http.StatusOK {
				break
			}
			require.Equal(t, http.StatusServiceUnavailable, code, "%s", out)
			require.Equal(t, "5", headers.Get("Retry-After"))
			retries++
			require.True(t, time.Now().Before(deadline), "synthetic submission stayed busy")
			// Poll quickly in this disposable test. Real clients receive the
			// configured Retry-After value and replay the same submission.
			time.Sleep(50 * time.Millisecond)
		}
	}
	t.Logf("12 submissions acknowledged; %d retryable contention responses", retries)
	deadline := time.Now().Add(10 * time.Second)
	for status.State != spotifyhistory.ExecutionCompleted && time.Now().Before(deadline) {
		body := request("GET", path, "", session, "same-origin", "", 200)
		require.NoError(t, json.Unmarshal(body, &status))
		if status.State == spotifyhistory.ExecutionCompleted {
			break
		}
		require.Equal(t, spotifyhistory.ExecutionRunning, status.State)
		time.Sleep(30 * time.Millisecond)
	}
	require.Equal(t, spotifyhistory.ExecutionCompleted, status.State)
	require.EqualValues(t, observations, status.Committed)
	require.Zero(t, status.Pending)
	listens, err := store.Count("SELECT count(*) FROM listens WHERE user_id=1 AND ingestion='listenbrainz'")
	require.NoError(t, err)
	require.Equal(t, 12, listens)
}
