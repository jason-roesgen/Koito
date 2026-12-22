package engine_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
	"github.com/gabehf/koito/internal/portable"
	"github.com/stretchr/testify/require"
)

func TestPortableHistoryAuthorizationAndDestination(t *testing.T) {
	truncateTestData(t)
	t.Cleanup(func() { truncateTestData(t) })
	ctx := t.Context()
	login(t)
	other, err := store.SaveUser(ctx, db.SaveUserOpts{Username: "portable-fixture", Password: "Disposable-password", Role: models.UserRoleUser})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Exec("DELETE FROM users WHERE id=?", other.ID)) })
	otherSession, err := store.SaveSession(ctx, other.ID, time.Now().Add(time.Hour), false)
	require.NoError(t, err)
	require.NoError(t, store.Exec(`INSERT INTO releases(id) VALUES(9100); INSERT INTO tracks(id,release_id) VALUES(9100,9100);
		INSERT INTO listens(track_id,user_id,listened_at,client) VALUES(9100,1,123,'owner-fixture')`))

	request := func(method, path, cookie, destination, mode string, body []byte, site string, status int, previewID ...string) []byte {
		t.Helper()
		req, err := http.NewRequestWithContext(ctx, method, host()+path, bytes.NewReader(body))
		require.NoError(t, err)
		if cookie != "" {
			req.AddCookie(&http.Cookie{Name: "koito_session", Value: cookie})
		}
		if method == "POST" {
			req.Header.Set("Content-Type", "application/x-ndjson")
			req.Header.Set("X-Koito-History-Destination", destination)
			req.Header.Set("X-Koito-History-Mode", mode)
			if len(previewID) > 0 {
				req.Header.Set("X-Koito-History-Preview", previewID[0])
			}
		}
		if site != "" {
			req.Header.Set("Sec-Fetch-Site", site)
		}
		res, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer res.Body.Close()
		raw, err := io.ReadAll(res.Body)
		require.NoError(t, err)
		require.Equal(t, status, res.StatusCode, "%s %s: %s", method, path, raw)
		return raw
	}
	const endpoint = "/apis/portable-history/v2/"
	const endpointV4 = "/apis/portable-history/v4/"
	request("GET", endpointV4, "", "", "", nil, "", 401)
	require.Contains(t, string(request("GET", endpointV4, session, "", "", nil, "", 200)), portable.HeaderV4)
	request("GET", endpoint, "", "", "", nil, "", 401)
	exported := request("GET", endpoint, session, "", "", nil, "", 200)
	require.Contains(t, string(exported), "owner-fixture")
	otherExport := request("GET", endpoint, otherSession.ID.String(), "", "", nil, "", 200)
	require.NotContains(t, string(otherExport), "owner-fixture")
	request("POST", endpoint, otherSession.ID.String(), "1", "restore", exported, "", 403)
	destination := strconv.Itoa(int(other.ID))
	request("POST", endpointV4, otherSession.ID.String(), destination, "preview", exported, "same-origin", 200)
	request("POST", endpoint, otherSession.ID.String(), destination, "restore", exported, "cross-site", 403)
	type previewResponse struct {
		portable.Result
		ID string `json:"preview_id"`
	}
	previewFor := func(file []byte) previewResponse {
		var p previewResponse
		raw := request("POST", endpoint, otherSession.ID.String(), destination, "preview", file, "same-origin", 200)
		require.NoError(t, json.Unmarshal(raw, &p))
		require.NotEmpty(t, p.ID)
		return p
	}
	approval := previewFor(exported)
	require.Equal(t, portable.Result{Preview: true, Inserted: 1}, approval.Result)
	request("POST", endpoint, session, "1", "restore", exported, "same-origin", 409, approval.ID)
	request("POST", endpoint, otherSession.ID.String(), destination, "restore", otherExport, "same-origin", 409, approval.ID)
	request("POST", endpoint, otherSession.ID.String(), destination, "restore", exported, "same-origin", 409, approval.ID)
	var n int
	require.NoError(t, store.QueryRow("SELECT count(*) FROM listens WHERE user_id=?", other.ID).Scan(&n))
	require.Zero(t, n)
	approval = previewFor(exported)
	var result portable.Result
	restored := request("POST", endpoint, otherSession.ID.String(), destination, "restore", exported, "same-origin", 200, approval.ID)
	require.NoError(t, json.Unmarshal(restored, &result))
	require.Equal(t, portable.Result{Inserted: 1}, result)
	require.NoError(t, store.QueryRow("SELECT count(*) FROM listens WHERE user_id=?", other.ID).Scan(&n))
	require.Equal(t, 1, n)
	request("POST", endpoint, otherSession.ID.String(), destination, "restore", exported, "same-origin", 409, approval.ID)
	approval = previewFor(exported)
	present := request("POST", endpoint, otherSession.ID.String(), destination, "restore", exported, "same-origin", 200, approval.ID)
	require.NoError(t, json.Unmarshal(present, &result))
	require.Equal(t, portable.Result{Replays: 1}, result)
	require.Contains(t, string(request("GET", "/apis/web/v1/export", session, "", "", nil, "", 200)), `"version": "1"`)
}

func TestPortableStagedRestore(t *testing.T) {
	truncateTestData(t)
	t.Cleanup(func() { truncateTestData(t) })
	login(t)
	ctx := t.Context()
	other, err := store.SaveUser(ctx, db.SaveUserOpts{Username: "staged-fixture", Password: "Disposable-password", Role: models.UserRoleUser})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Exec("DELETE FROM users WHERE id=?", other.ID)) })
	cookie, err := store.SaveSession(ctx, other.ID, time.Now().Add(time.Hour), false)
	require.NoError(t, err)
	// Reanalysis after the destination length changes needs an independently
	// identifiable recording. An anonymous projection must fail that check.
	require.NoError(t, store.Exec(`INSERT INTO artists(id) VALUES(9100);
		INSERT INTO artist_aliases VALUES(9100,'Staged artist','fixture',1);
		INSERT INTO releases(id) VALUES(9100);
		INSERT INTO release_aliases VALUES(9100,'Staged release','fixture',1);
		INSERT INTO artist_releases VALUES(9100,9100,1);
		INSERT INTO tracks(id,release_id) VALUES(9100,9100);
		INSERT INTO track_aliases VALUES(9100,'Staged recording','fixture',1);
		INSERT INTO artist_tracks VALUES(9100,9100,1);
		INSERT INTO listens(track_id,user_id,listened_at,listened_at_nanos,measured_ms) VALUES(9100,1,123,456,789)`))
	var export bytes.Buffer
	require.NoError(t, store.ExportPortableHistoryVersion(ctx, 1, &export, portable.Version4))
	const endpoint = "/apis/portable-restore/"
	type status struct {
		ID       string          `json:"id"`
		Digest   string          `json:"sha256"`
		State    string          `json:"state"`
		Revision string          `json:"revision"`
		Result   portable.Result `json:"result"`
	}
	request := func(method, path, auth string, body []byte, extra map[string]string, want int) status {
		t.Helper()
		req, err := http.NewRequestWithContext(ctx, method, host()+path, bytes.NewReader(body))
		require.NoError(t, err)
		if auth != "" {
			req.AddCookie(&http.Cookie{Name: "koito_session", Value: auth})
		}
		req.Header.Set("X-Koito-Portable-Restore", "1")
		for key, value := range extra {
			req.Header.Set(key, value)
		}
		res, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer res.Body.Close()
		raw, err := io.ReadAll(res.Body)
		require.NoError(t, err)
		require.Equal(t, want, res.StatusCode, "%s %s: %s", method, path, raw)
		var state status
		if want < 400 && len(raw) != 0 {
			require.NoError(t, json.Unmarshal(raw, &state))
		}
		return state
	}
	token := cookie.ID.String()
	headers := map[string]string{
		"X-Koito-History-Destination": strconv.Itoa(int(other.ID)), "Content-Type": "application/x-ndjson",
	}
	staged := func() status {
		job := request("POST", endpoint, token, export.Bytes(), headers, 201)
		require.Equal(t, "staged", job.State)
		require.NotEmpty(t, job.Digest)
		return job
	}
	poll := func(expected string) status {
		t.Helper()
		var job status
		require.Eventually(t, func() bool {
			job = request("GET", endpoint, token, nil, nil, 200)
			return job.State == expected
		}, 5*time.Second, 10*time.Millisecond, "last job: %+v", &job)
		return job
	}
	confirmation := func(job status) map[string]string {
		return map[string]string{"X-Koito-History-Preview": job.Revision, "X-Koito-History-Digest": job.Digest}
	}

	request("GET", endpoint, "", nil, nil, 401)
	request("POST", endpoint, session, export.Bytes(), headers, 403)
	request("POST", endpoint, token, export.Bytes(), map[string]string{
		"Sec-Fetch-Site": "cross-site", "X-Koito-History-Destination": headers["X-Koito-History-Destination"],
	}, 403)
	job := staged()
	path := endpoint + job.ID
	t.Cleanup(func() {
		req, _ := http.NewRequest("DELETE", host()+path, nil)
		req.AddCookie(&http.Cookie{Name: "koito_session", Value: token})
		req.Header.Set("X-Koito-Portable-Restore", "1")
		if res, err := http.DefaultClient.Do(req); err == nil {
			res.Body.Close()
		}
	})
	require.Empty(t, request("GET", endpoint, session, nil, nil, 200).ID)
	request("POST", path+"/analyze", session, nil, nil, 404)
	request("POST", path+"/apply", token, nil, nil, 409)
	request("POST", path+"/analyze", token, nil, nil, 202)
	job = poll("review")
	require.Equal(t, portable.Result{Preview: true, Inserted: 1}, job.Result)
	request("POST", path+"/apply", token, nil, map[string]string{
		"X-Koito-History-Preview": job.Revision, "X-Koito-History-Digest": "different",
	}, 409)
	// A commit on a different connection invalidates the reviewed snapshot.
	require.NoError(t, store.Exec("UPDATE tracks SET duration=17 WHERE id=9100"))
	request("POST", path+"/apply", token, nil, confirmation(job), 202)
	poll("staged")
	var listens int
	require.NoError(t, store.QueryRow("SELECT count(*) FROM listens WHERE user_id=?", other.ID).Scan(&listens))
	require.Zero(t, listens)

	request("POST", path+"/analyze", token, nil, nil, 202)
	job = poll("review")
	request("POST", path+"/apply", token, nil, confirmation(job), 202)
	request("POST", path+"/apply", token, nil, confirmation(job), 409)
	job = poll("completed")
	require.Equal(t, portable.Result{Inserted: 1}, job.Result)
	var nanos, measured, track, length int
	require.NoError(t, store.QueryRow(`SELECT listened_at_nanos,measured_ms,track_id,t.duration
		FROM listens l JOIN tracks t ON t.id=l.track_id WHERE l.user_id=?`, other.ID).Scan(&nanos, &measured, &track, &length))
	require.Equal(t, 9100, track)
	require.Equal(t, 17, length)
	require.Equal(t, 456, nanos)
	require.Equal(t, 789, measured)
	require.NoError(t, store.Exec("UPDATE listens SET source='navidrome',provenance='user_confirmed' WHERE user_id=?", other.ID))
	request("DELETE", path, token, nil, nil, 204)

	job = staged()
	path = endpoint + job.ID
	request("POST", path+"/analyze", token, nil, nil, 202)
	job = poll("review")
	require.Equal(t, portable.Result{Preview: true, Replays: 1}, job.Result)
	request("POST", path+"/apply", token, nil, confirmation(job), 202)
	job = poll("completed")
	require.Equal(t, portable.Result{Replays: 1}, job.Result)
	request("DELETE", path, token, nil, nil, 204)

	require.NoError(t, store.Exec("DELETE FROM listens WHERE user_id=1"))
	for _, version := range []int{portable.Version2, portable.Version3} {
		if version == portable.Version2 {
			require.NoError(t, store.Exec("INSERT INTO listens(track_id,user_id,listened_at) VALUES(9100,1,124)"))
		} else {
			require.NoError(t, store.Exec("INSERT INTO listens(track_id,user_id,listened_at,listened_at_nanos) VALUES(9100,1,125,321)"))
		}
		export.Reset()
		require.NoError(t, store.ExportPortableHistoryVersion(ctx, 1, &export, version))
		job = staged()
		path = endpoint + job.ID
		request("POST", path+"/analyze", token, nil, nil, 202)
		job = poll("review")
		require.EqualValues(t, 1, job.Result.Inserted)
		request("POST", path+"/apply", token, nil, confirmation(job), 202)
		job = poll("completed")
		require.EqualValues(t, 1, job.Result.Inserted)
		request("DELETE", path, token, nil, nil, 204)
	}
	require.NoError(t, store.QueryRow("SELECT listened_at_nanos FROM listens WHERE user_id=? AND listened_at=125", other.ID).Scan(&nanos))
	require.Equal(t, 321, nanos)
}
