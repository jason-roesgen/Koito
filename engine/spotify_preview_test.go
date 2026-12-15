package engine_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"

	"github.com/gabehf/koito/internal/spotifyhistory"
	"github.com/stretchr/testify/require"
)

func TestSpotifyPreviewRequiresSessionAndReturnsOnlyAggregates(t *testing.T) {
	truncateTestData(t)
	t.Cleanup(func() { truncateTestData(t) })
	login(t)
	account, err := store.CreateSpotifyAccount(t.Context(), 1, "Synthetic")
	require.NoError(t, err)
	file := `[{"ts":"2021-01-01T00:00:00Z","spotify_track_uri":"spotify:track:AAAAAAAAAAAAAAAAAAAAAA",
	   "master_metadata_track_name":"Private fixture title","master_metadata_album_artist_name":"Artist",
	   "ms_played":3456,"reason_end":"trackdone","platform":"fixture-device","ip_addr":"fixture-address"}]`
	send := func(cookie, site string, expected int, files ...string) []byte {
		t.Helper()
		var body bytes.Buffer
		writer := multipart.NewWriter(&body)
		for _, data := range files {
			part, err := writer.CreateFormFile("history", "private-filename.json")
			require.NoError(t, err)
			_, err = io.WriteString(part, data)
			require.NoError(t, err)
		}
		require.NoError(t, writer.Close())
		req, err := http.NewRequestWithContext(t.Context(), "POST", host()+"/apis/spotify-history/preview?policy=completed&account="+account.ID, &body)
		require.NoError(t, err)
		req.Header.Set("Content-Type", writer.FormDataContentType())
		req.Header.Set("X-Koito-Spotify-Preview", "1")
		if site != "" {
			req.Header.Set("Sec-Fetch-Site", site)
		}
		if cookie != "" {
			req.AddCookie(&http.Cookie{Name: "koito_session", Value: cookie})
		}
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()
		raw, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		require.Equal(t, expected, resp.StatusCode, "%s", raw)
		return raw
	}
	send("", "", 401, file)
	send(session, "cross-site", 403, file)
	bad := send(session, "same-origin", 400, file, `[{"ts":null}`)
	require.NotContains(t, string(bad), "private-filename.json")
	raw := send(session, "same-origin", 200, file, file)
	for _, value := range []string{"fixture-device", "fixture-address", "Private fixture title", "private-filename.json"} {
		require.NotContains(t, string(raw), value)
	}
	type message struct {
		Progress *spotifyhistory.Progress
		Report   *spotifyhistory.Report
	}
	reader := json.NewDecoder(bytes.NewReader(raw))
	var m message
	require.NoError(t, reader.Decode(&m))
	require.Equal(t, &spotifyhistory.Progress{Eligible: 2}, m.Progress)
	m = message{}
	require.NoError(t, reader.Decode(&m))
	require.Equal(t, &spotifyhistory.Progress{Analyzed: 2, Eligible: 2}, m.Progress)
	m = message{}
	require.NoError(t, reader.Decode(&m))
	require.NotNil(t, m.Report)
	require.EqualValues(t, 2, m.Report.Eligible)
	require.EqualValues(t, 1, m.Report.Repeated)
	require.EqualValues(t, 1, m.Report.Review)
	require.Zero(t, m.Report.New)
	require.ErrorIs(t, reader.Decode(&m), io.EOF)
	for _, table := range []string{"listens", "tracks", "releases", "artists"} {
		n, err := store.Count("SELECT count(*) FROM " + table)
		require.NoError(t, err)
		require.Zero(t, n)
	}
}

func TestSpotifyAccountScopeRoutes(t *testing.T) {
	truncateTestData(t)
	t.Cleanup(func() { truncateTestData(t) })
	login(t)
	request := func(method, cookie, site, body string, status int) []byte {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), method, host()+"/apis/spotify-history/accounts", bytes.NewBufferString(body))
		require.NoError(t, err)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Koito-Spotify-Preview", "1")
		if site != "" {
			req.Header.Set("Sec-Fetch-Site", site)
		}
		if cookie != "" {
			req.AddCookie(&http.Cookie{Name: "koito_session", Value: cookie})
		}
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()
		raw, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		require.Equal(t, status, resp.StatusCode, "%s", raw)
		return raw
	}
	request("GET", "", "", "", 401)
	request("POST", session, "cross-site", `{"label":"Fixture"}`, 403)
	request("POST", session, "same-origin", `{"label":"Fixture","owner":42}`, 400)
	body := request("POST", session, "same-origin", `{"label":"  Fixture  "}`, 201)
	var account spotifyhistory.Account
	require.NoError(t, json.Unmarshal(body, &account))
	require.True(t, spotifyhistory.ValidAccount(account.ID))
	require.Equal(t, "Fixture", account.Label)
	var scopes []spotifyhistory.Account
	require.NoError(t, json.Unmarshal(request("GET", session, "same-origin", "", 200), &scopes))
	require.Contains(t, scopes, account)
}

func TestSpotifyStagedPreviewHTTP(t *testing.T) {
	truncateTestData(t)
	t.Cleanup(func() { truncateTestData(t) })
	login(t)
	account, err := store.CreateSpotifyAccount(t.Context(), 1, "Staged archive fixture")
	require.NoError(t, err)
	request := func(method, path, contentType, body, cookie, site string, status int) []byte {
		t.Helper()
		prefix := "/apis/spotify-history/drafts"
		if strings.HasPrefix(path, "/plans") {
			prefix = "/apis/spotify-history"
		}
		req, err := http.NewRequestWithContext(t.Context(), method, host()+prefix+path, strings.NewReader(body))
		require.NoError(t, err)
		req.Header.Set("X-Koito-Spotify-Preview", "1")
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}
		if site != "" {
			req.Header.Set("Sec-Fetch-Site", site)
		}
		if cookie != "" {
			req.AddCookie(&http.Cookie{Name: "koito_session", Value: cookie})
		}
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()
		data, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		require.Equal(t, status, resp.StatusCode, "%s", data)
		return data
	}
	start := `{"account":"` + account.ID + `","policy":{"mode":"completed","minimum_ms":0}}`
	request("POST", "", "application/json", start, "", "", 401)
	request("POST", "", "application/json", start, session, "cross-site", 403)
	var draft struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.Unmarshal(request("POST", "", "application/json", start, session, "same-origin", 201), &draft))
	require.NotEmpty(t, draft.ID)
	path := "/" + draft.ID
	t.Cleanup(func() {
		// Ensure later tests can obtain the single draft slot after an early failure.
		req, err := http.NewRequest(http.MethodDelete, host()+"/apis/spotify-history/drafts"+path, nil)
		if err == nil {
			req.Header.Set("X-Koito-Spotify-Preview", "1")
			req.AddCookie(&http.Cookie{Name: "koito_session", Value: session})
			if resp, err := http.DefaultClient.Do(req); err == nil {
				resp.Body.Close()
			}
		}
	})
	request("POST", "", "application/json", start, session, "same-origin", 429)
	const history = `[{"ts":"2020-01-01T00:00:00.000000001Z","spotify_track_uri":"spotify:track:AAAAAAAAAAAAAAAAAAAAAA","master_metadata_track_name":"Track","master_metadata_album_artist_name":"Artist","reason_end":"trackdone","ms_played":1234}]`
	request("POST", path+"/files", "application/json", history, "", "", 401)
	request("POST", path+"/files", "application/json", history+" trailing", session, "same-origin", 400)
	var receipt spotifyhistory.FileReceipt
	require.NoError(t, json.Unmarshal(request("POST", path+"/files", "application/json", history, session, "same-origin", 200), &receipt))
	require.EqualValues(t, 1, receipt.Records)
	require.False(t, receipt.Repeated)
	var repeated spotifyhistory.FileReceipt
	require.NoError(t, json.Unmarshal(request("POST", path+"/files", "application/json", history, session, "same-origin", 200), &repeated))
	require.Equal(t, receipt.Digest, repeated.Digest)
	require.True(t, repeated.Repeated)
	stream := request("POST", path+"/preview", "", "", session, "same-origin", 200)
	require.Contains(t, string(stream), `"measured_ms":1234`)
	require.Contains(t, string(stream), `"files":1`)
	stream = request("POST", path+"/plan", "", "", session, "same-origin", 200)
	lines := bytes.Split(bytes.TrimSpace(stream), []byte("\n"))
	var terminal struct{ Report spotifyhistory.Report }
	require.NoError(t, json.Unmarshal(lines[len(lines)-1], &terminal))
	require.NotEmpty(t, terminal.Report.PlanID)
	planURL := "/plans/" + terminal.Report.PlanID
	request("GET", planURL, "", "", "", "", 401)
	var page spotifyhistory.PlanPage
	require.NoError(t, json.Unmarshal(request("GET", planURL+"/groups", "", "", session, "same-origin", 200), &page))
	require.Len(t, page.Groups, 1)
	groupURL := fmt.Sprintf("%s/groups/%d", planURL, page.Groups[0].ID)
	request("POST", planURL+"/challenge", "application/json", `{"revision":1}`, session, "same-origin", 409)
	request("POST", groupURL, "application/json", `{"revision":1,"action":"exclude"}`, session, "cross-site", 403)
	request("POST", groupURL, "application/json", `{"revision":1,"action":"exclude"}`, session, "same-origin", 200)
	var confirmation spotifyhistory.Confirmation
	require.NoError(t, json.Unmarshal(request("POST", planURL+"/challenge", "application/json", `{"revision":2}`, session, "same-origin", 200), &confirmation))
	payload, err := json.Marshal(confirmation)
	require.NoError(t, err)
	var approved spotifyhistory.Plan
	require.NoError(t, json.Unmarshal(request("POST", planURL+"/confirm", "application/json", string(payload), session, "same-origin", 200), &approved))
	require.True(t, approved.Approved)
	require.EqualValues(t, 1, approved.Excluded)
	request("POST", planURL+"/confirm", "application/json", string(payload), session, "same-origin", 409)
	request("POST", planURL+"/abandon", "application/json", `{"revision":2}`, session, "cross-site", 403)
	request("POST", planURL+"/abandon", "application/json", `{"revision":1}`, session, "same-origin", 404)
	request("POST", planURL+"/abandon", "application/json", `{"revision":2}`, session, "same-origin", 204)
	request("GET", planURL, "", "", session, "same-origin", 404)

	request("DELETE", path, "", "", session, "same-origin", 204)
	request("POST", path+"/preview", "", "", session, "same-origin", 404)
	for _, table := range []string{"tracks", "artists", "releases", "listens"} {
		n, err := store.Count("SELECT count(*) FROM " + table)
		require.NoError(t, err)
		require.Zero(t, n)
	}
}
