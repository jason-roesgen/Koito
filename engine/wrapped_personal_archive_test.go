package engine_test

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/gabehf/koito/internal/db"
	"github.com/stretchr/testify/require"
)

func TestWrappedPersonalEditionHTTP(t *testing.T) {
	truncateTestData(t)
	t.Cleanup(func() { truncateTestData(t) })
	owner, first := acceptanceSession(t, "archive-first")
	other, second := acceptanceSession(t, "archive-second")
	require.NoError(t, store.Exec(`INSERT INTO releases(id) VALUES(1);
		INSERT INTO tracks(id,release_id,duration) VALUES(1,1,240);
		INSERT INTO listens(user_id,track_id,listened_at,source,provenance,measured_ms)
		VALUES (?,1,unixepoch('2024-02-29'),'spotify','import_format',0),
		       (?,1,unixepoch('2024-02-29'),'navidrome','connection',NULL)`, owner, other))
	const path = "/apis/web/v1/wrapped/personal-editions"
	request := func(method, endpoint, cookie, body string, status int) []byte {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), method, host()+endpoint, strings.NewReader(body))
		require.NoError(t, err)
		req.Header.Set("Content-Type", "application/json")
		if cookie != "" {
			req.AddCookie(&http.Cookie{Name: "koito_session", Value: cookie})
		}
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()
		content, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		require.Equal(t, status, resp.StatusCode, "%s %s: %s", method, endpoint, content)
		if status >= 200 && status < 300 {
			require.Equal(t, "private, no-store", resp.Header.Get("Cache-Control"))
		}
		return content
	}
	const requestPreview = `{"year":2024,"sources":["spotify","spotify"],"duration_mode":"measured","rank_by":"time"}`
	request("POST", path+"/preview", "", requestPreview, 401)
	request("GET", path, "", "", 401)
	request("POST", path+"/preview?tz=UTC&tz=UTC", first, requestPreview, 400)
	request("POST", path+"/preview?source=spotify", first, requestPreview, 400)
	request("POST", path+"/preview", first, `{"year":2024,"owner":2}`, 400)
	request("POST", path+"/preview", first, `{"year":2024,"sources":["made-up"]}`, 400)
	request("POST", path+"/preview", first, `{"year":2024,"duration_mode":"not-a-mode"}`, 400)
	minimal, err := http.NewRequestWithContext(t.Context(), "POST", host()+path+"/preview?tz=UTC", strings.NewReader(requestPreview))
	require.NoError(t, err)
	minimal.AddCookie(&http.Cookie{Name: "koito_session", Value: first})
	minimal.Header.Set("Content-Type", "application/json")
	minimal.Header.Set("Prefer", "return=minimal")
	response, err := http.DefaultClient.Do(minimal)
	require.NoError(t, err)
	body, err := io.ReadAll(response.Body)
	require.NoError(t, response.Body.Close())
	require.NoError(t, err)
	require.Equal(t, http.StatusCreated, response.StatusCode)
	require.Empty(t, body)
	require.Equal(t, "return=minimal", response.Header.Get("Preference-Applied"))
	location := response.Header.Get("Location")
	require.True(t, strings.HasPrefix(location, path+"/preview/"))
	request("GET", location, second, "", 404)
	var reopened db.WrappedEditionPreview
	require.NoError(t, json.Unmarshal(request("GET", location, first, "", 200), &reopened))
	require.Equal(t, location, path+"/preview/"+reopened.Reference)
	require.Equal(t, "0", *reopened.Report.Duration.SelectedMS)
	request("GET", path+"/preview/not-a-reference", first, "", 404)
	request("DELETE", location, first, "", 204)

	var preview db.WrappedEditionPreview
	generated := request("POST", path+"/preview?tz=UTC", first, requestPreview, 201)
	require.NoError(t, json.Unmarshal(generated, &preview))
	previewPath := path + "/preview/" + preview.Reference
	request("GET", previewPath, "", "", 401)
	request("GET", previewPath, second, "", 404)
	require.JSONEq(t, string(generated), string(request("GET", previewPath, first, "", 200)))
	require.Equal(t, []string{"spotify"}, *preview.Report.Sources)
	require.Equal(t, "0", *preview.Report.Duration.SelectedMS)
	require.EqualValues(t, 1, preview.Report.Duration.MeasuredEvents)
	require.JSONEq(t, "[]", string(request("GET", path, first, "", 200)))
	request("GET", path+"/"+preview.Reference, first, "", 404)
	request("DELETE", path+"/"+preview.Reference, first, "", 404)
	request("DELETE", path+"/preview/"+preview.Reference, second, "", 404)
	save := `{"reference":"` + preview.Reference + `","name":"Test report"}`
	request("POST", path, second, save, 404)
	request("POST", path, first, strings.TrimSuffix(save, "}")+`,"report":{},"owner":2}`, 400)
	request("POST", path+"?tz=UTC", first, save, 400)
	crossOrigin, err := http.NewRequestWithContext(t.Context(), "POST", host()+path, strings.NewReader(save))
	require.NoError(t, err)
	crossOrigin.AddCookie(&http.Cookie{Name: "koito_session", Value: first})
	crossOrigin.Header.Set("Origin", "https://other.invalid")
	crossOrigin.Header.Set("Sec-Fetch-Site", "cross-site")
	result, err := http.DefaultClient.Do(crossOrigin)
	require.NoError(t, err)
	require.NoError(t, result.Body.Close())
	require.Equal(t, http.StatusForbidden, result.StatusCode)

	saved := request("POST", path, first, save, 201) // Simulate losing this reply by retrying the same operation.
	require.JSONEq(t, string(saved), string(request("POST", path, first, save, 200)))
	request("GET", previewPath, first, "", 404)
	request("DELETE", path+"/preview/"+preview.Reference, first, "", 404)
	var detail db.WrappedEditionDetail
	require.NoError(t, json.Unmarshal(request("GET", path+"/"+preview.Reference, first, "", 200), &detail))
	var snapshot db.WrappedArchiveSnapshot
	require.NoError(t, json.Unmarshal(detail.Snapshot, &snapshot))
	require.Equal(t, preview.Report, snapshot.Report)
	require.Equal(t, 2, detail.Edition.ArchiveVersion)
	projection := path + "/" + preview.Reference + "?view=report"
	request("GET", projection, second, "", 404)
	var presentation struct {
		Edition db.WrappedEdition `json:"edition"`
		Report  *db.WrappedYear   `json:"report"`
	}
	projected := request("GET", projection, first, "", 200)
	require.NoError(t, json.Unmarshal(projected, &presentation))
	require.Equal(t, detail.Edition, presentation.Edition)
	require.Equal(t, preview.Report, presentation.Report)
	require.NotContains(t, string(projected), `"snapshot"`)

	require.JSONEq(t, "[]", string(request("GET", path, second, "", 200)))
	request("GET", path+"/"+preview.Reference, second, "", 404)
	request("DELETE", path+"/"+preview.Reference, second, "", 404)
	legacy := "/apis/web/v1/wrapped/editions"
	require.JSONEq(t, "[]", string(request("GET", legacy, first, "", 200)))
	request("GET", legacy+"/"+preview.Reference, first, "", 404)
	request("PATCH", legacy+"/"+preview.Reference, first, `{"name":"tampered"}`, 404)
	request("DELETE", legacy+"/"+preview.Reference, first, "", 404)
	request("DELETE", legacy+"/2024", first, "", 404)
	request("DELETE", path+"/"+preview.Reference, first, "", 204)
	request("POST", path, first, save, 404)
}
