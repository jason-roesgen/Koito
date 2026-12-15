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
