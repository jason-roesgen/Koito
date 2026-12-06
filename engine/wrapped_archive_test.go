package engine_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/gabehf/koito/internal/cfg"
	"github.com/gabehf/koito/internal/db"
	"github.com/stretchr/testify/require"
)

func TestWrappedArchiveAPIRequiresSessionAndPreservesEdition(t *testing.T) {
	login(t)
	cfg.SetLoginGate(false)
	url := host() + "/apis/web/v1/wrapped/editions"
	request := func(method, suffix, body string, authorized bool, status int) *http.Response {
		req, err := http.NewRequest(method, url+suffix, strings.NewReader(body))
		require.NoError(t, err)
		req.Header.Set("Content-Type", "application/json")
		if authorized {
			req.AddCookie(&http.Cookie{Name: "koito_session", Value: session})
		}
		res, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		t.Cleanup(func() { res.Body.Close() })
		require.Equal(t, status, res.StatusCode)
		return res
	}
	request("GET", "", "", false, 401)
	request("POST", "", `{"name":"Other user","year":2024,"rank_by":"plays","owner":2}`, true, 400)
	request("POST", "", `{"name":"Wrong scope","year":2024,"rank_by":"plays","source_scope":"spotify"}`, true, 400)
	res := request("POST", "?tz=Europe/Berlin", `{"name":"Test Wrapped","year":2024,"rank_by":"time"}`, true, 201)
	var first db.WrappedEdition
	require.NoError(t, json.NewDecoder(res.Body).Decode(&first))
	require.NotEmpty(t, first.ID)
	require.Equal(t, first.ID, strings.TrimPrefix(res.Header.Get("Location"), "/apis/web/v1/wrapped/editions/"))
	require.Equal(t, "Europe/Berlin", first.Timezone)
	item := "/" + first.ID
	request("GET", item, "", false, 401)
	request("PATCH", item, `{"name":"New title"}`, true, 204)
	res = request("GET", item, "", true, 200)
	require.Equal(t, "private, no-store", res.Header.Get("Cache-Control"))
	var saved db.WrappedEditionDetail
	require.NoError(t, json.NewDecoder(res.Body).Decode(&saved))
	require.Equal(t, "New title", saved.Edition.Name)
	var snapshot db.WrappedArchiveSnapshot
	require.NoError(t, json.Unmarshal(saved.Snapshot, &snapshot))
	require.Equal(t, db.WrappedSchemaVersion, snapshot.Report.SchemaVersion)
	require.Equal(t, first.Totals, snapshot.Report.Totals)
	request("DELETE", item, "", true, 204)
	request("GET", item, "", true, 404)
}
