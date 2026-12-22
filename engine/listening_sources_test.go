package engine_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gabehf/koito/internal/cfg"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/importer"
	"github.com/gabehf/koito/internal/mbz"
	"github.com/gabehf/koito/internal/models"
	"github.com/stretchr/testify/require"
)

func TestListeningSourcesAPIAndIngestion(t *testing.T) {
	truncateTestData(t)
	t.Cleanup(func() { truncateTestData(t) })
	ctx := t.Context()
	const endpoint = "/apis/web/v1/listening-sources"
	type actor struct {
		user    *models.User
		session string
		key     *models.ApiKey
	}
	makeActor := func(name string, role models.UserRole) actor {
		u, err := store.SaveUser(ctx, db.SaveUserOpts{Username: name, Password: "Disposable-password", Role: role})
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, store.Exec("DELETE FROM users WHERE id=?", u.ID)) })
		s, err := store.SaveSession(ctx, u.ID, time.Now().Add(time.Hour), false)
		require.NoError(t, err)
		k, err := store.SaveApiKey(ctx, db.SaveApiKeyOpts{UserID: u.ID, Key: "fixture-" + name + "-token", Label: name + " key"})
		require.NoError(t, err)
		return actor{u, s.ID.String(), k}
	}
	// Startup import belongs to the existing installation import owner.
	login(t)
	getApiKey(t, session)
	owner := actor{session: session, user: &models.User{ID: 1}, key: &models.ApiKey{Key: apikey}}
	outsider := makeActor("sources_other", models.UserRoleUser)
	admin := makeActor("sources_admin", models.UserRoleAdmin)
	request := func(a actor, method, path string, data any, want int) []byte {
		var body io.Reader
		if data != nil {
			raw, err := json.Marshal(data)
			require.NoError(t, err)
			body = bytes.NewReader(raw)
		}
		req, err := http.NewRequestWithContext(ctx, method, host()+path, body)
		require.NoError(t, err)
		req.Header.Set("Content-Type", "application/json")
		if a.session != "" {
			req.AddCookie(&http.Cookie{Name: "koito_session", Value: a.session})
		}
		if a.key != nil {
			req.Header.Set("Authorization", "Token "+a.key.Key)
		}
		res, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer res.Body.Close()
		out, err := io.ReadAll(res.Body)
		require.NoError(t, err)
		require.Equal(t, want, res.StatusCode, "%s %s: %s", method, path, out)
		return out
	}
	ownerKeys, err := store.GetApiKeysByUserID(ctx, 1)
	require.NoError(t, err)
	for _, key := range ownerKeys {
		if key.Key == apikey {
			owner.key.ID = key.ID
			break
		}
	}
	require.NotZero(t, owner.key.ID)
	t.Cleanup(func() {
		require.NoError(t, store.Exec("UPDATE api_keys SET listening_source='unknown' WHERE id=?", owner.key.ID))
	})
	ingest := func(a actor, second int64) {
		request(a, "POST", "/apis/listenbrainz/1/submit-listens", map[string]any{"listen_type": "single", "payload": []any{
			map[string]any{"listened_at": second, "track_metadata": map[string]any{"artist_name": "Synthetic Sources Artist", "track_name": "Synthetic Sources Track", "release_name": "Synthetic Sources Release", "additional_info": map[string]string{"submission_client": "  Fictional client  "}}},
		}}, 200)
	}
	const second = 1700000000
	ingest(owner, second)
	ingest(outsider, second)
	spotifyFile := "Streaming_History_Audio_source_review.json"
	spotifyPath := filepath.Join(cfg.ConfigDir(), "import", spotifyFile)
	t.Cleanup(func() {
		_ = os.Remove(spotifyPath)
		_ = os.Remove(filepath.Join(cfg.ConfigDir(), "import_complete", spotifyFile))
	})
	reimport := func() {
		require.NoError(t, os.WriteFile(spotifyPath, []byte(`[{"ts":"2024-01-05T12:34:00Z","reason_end":"trackdone","ms_played":0,
			"master_metadata_track_name":"Fictional Spotify Track","master_metadata_album_artist_name":"Fictional Spotify Artist",
			"master_metadata_album_album_name":"Fictional Spotify Release"}]`), 0600))
		require.NoError(t, importer.ImportSpotifyFile(ctx, store, &mbz.MbzErrorCaller{}, spotifyFile))
	}
	reimport()
	sourceOverview := func(a actor) db.SourceOverview {
		var overview db.SourceOverview
		body := request(a, "GET", endpoint, nil, 200)
		require.NoError(t, json.Unmarshal(body, &overview))
		require.NotContains(t, string(body), owner.key.Key)
		require.NotContains(t, string(body), outsider.key.Key)
		return overview
	}
	before := sourceOverview(owner)
	require.EqualValues(t, 2, before.Total)
	require.EqualValues(t, 1, sourceOverview(outsider).Total)
	require.EqualValues(t, 0, sourceOverview(admin).Total)
	request(actor{}, "GET", endpoint, nil, 401)
	for _, page := range []string{"1.0", "1e1", "0x1", "%201", "100001"} {
		request(owner, "GET", endpoint+"?page="+page, nil, 400)
	}
	for _, id := range []string{"0", "-1", "1.0", "2147483648", "abc"} {
		request(owner, "PATCH", endpoint+"/connections/"+id, map[string]string{"source": "navidrome", "revision": strings.Repeat("a", 64)}, 400)
	}
	for _, group := range []string{"01:unknown", "9223372036854775808:unknown", "1:bogus"} {
		request(owner, "POST", endpoint+"/preview", db.SourceSelection{Mode: "groups", Destination: db.SourceNavidrome, Groups: []string{group}}, 400)
	}
	request(actor{key: owner.key}, "GET", endpoint, nil, 401)
	cross, err := http.NewRequestWithContext(ctx, "POST", host()+endpoint+"/preview",
		bytes.NewBufferString(`{"mode":"unclassified","destination":"spotify"}`))
	require.NoError(t, err)
	cross.AddCookie(&http.Cookie{Name: "koito_session", Value: owner.session})
	cross.Header.Set("Sec-Fetch-Site", "cross-site")
	cross.Header.Set("Origin", "https://invalid.example")
	res, err := http.DefaultClient.Do(cross)
	require.NoError(t, err)
	res.Body.Close()
	require.Equal(t, http.StatusForbidden, res.StatusCode)

	request(owner, "POST", endpoint+"/preview", map[string]string{"mode": "unclassified", "destination": "unsupported"}, 400)
	request(owner, "POST", endpoint+"/preview", map[string]any{"mode": "unclassified", "destination": "spotify", "owner": outsider.user.ID}, 400)
	keyPath := "/apis/web/v1/user/apikeys"
	var original models.ApiKey
	require.NoError(t, json.Unmarshal(request(owner, "POST", keyPath, map[string]string{"label": "Original synthetic key"}, 201), &original))
	revisionFor := func(id int32) string {
		for _, key := range sourceOverview(owner).Connections {
			if key.ID == id {
				return key.Revision
			}
		}
		t.Fatalf("key %d not found", id)
		return ""
	}
	stale := revisionFor(original.ID)
	request(owner, "DELETE", keyPath+"/"+fmt.Sprint(original.ID), nil, 204)
	var replacement models.ApiKey
	require.NoError(t, json.Unmarshal(request(owner, "POST", keyPath, map[string]string{"label": "Replacement synthetic key"}, 201), &replacement))
	t.Cleanup(func() { require.NoError(t, store.Exec("DELETE FROM api_keys WHERE id=?", replacement.ID)) })
	require.Equal(t, original.ID, replacement.ID)
	require.NotEqual(t, original.Key, replacement.Key)
	fresh := revisionFor(replacement.ID)
	require.NotEqual(t, stale, fresh)
	request(owner, "PATCH", endpoint+"/connections/"+fmt.Sprint(original.ID), map[string]string{"source": "navidrome", "revision": stale}, 409)
	require.Equal(t, fresh, revisionFor(replacement.ID))

	pathForKey := func(id int32) string { return endpoint + "/connections/" + fmt.Sprint(id) }
	request(admin, "PATCH", pathForKey(owner.key.ID), map[string]string{"source": "navidrome", "revision": revisionFor(owner.key.ID)}, 404)
	request(owner, "PATCH", pathForKey(outsider.key.ID), map[string]string{"source": "navidrome", "revision": revisionFor(owner.key.ID)}, 404)
	request(owner, "PATCH", pathForKey(owner.key.ID), map[string]string{"source": "spotify"}, 400)
	preview := func(o db.SourceSelection) string {
		var result struct {
			ID string `json:"preview_id"`
		}
		require.NoError(t, json.Unmarshal(request(owner, "POST", endpoint+"/preview", o, 200), &result))
		require.NotEmpty(t, result.ID)
		return result.ID
	}
	confirm := func(a actor, id string, status int) int64 {
		raw := request(a, "POST", endpoint+"/confirm", map[string]any{"preview_id": id, "confirm": true}, status)
		if status != 200 {
			return 0
		}
		var result struct {
			Updated int64 `json:"updated"`
		}
		require.NoError(t, json.Unmarshal(raw, &result))
		return result.Updated
	}
	groupID := func(a actor, client, source string) string {
		for _, group := range sourceOverview(a).Groups {
			if group.Client == client && group.Source == source {
				return group.ID
			}
		}
		t.Fatalf("client group not found: %q (%s)", client, source)
		return ""
	}
	request(outsider, "POST", endpoint+"/preview", db.SourceSelection{Mode: "groups", Destination: db.SourceNavidrome, Groups: []string{groupID(owner, "spotify", db.SourceUnknown)}}, 409)
	spotifyGroup := db.SourceSelection{Mode: "groups", Destination: db.SourceSpotify, Groups: []string{groupID(owner, "spotify", db.SourceUnknown)}}
	id := preview(spotifyGroup)
	confirm(outsider, id, 409)
	confirm(admin, id, 409)
	request(owner, "POST", endpoint+"/confirm", map[string]any{"preview_id": id, "confirm": false}, 400)
	require.EqualValues(t, 1, confirm(owner, id, 200))
	confirm(owner, id, 409)
	reimport()
	require.EqualValues(t, 2, sourceOverview(owner).Total)
	require.EqualValues(t, 1, sourceOverview(owner).Sources[1].Measured)

	request(owner, "PATCH", pathForKey(owner.key.ID), map[string]string{"source": "navidrome", "revision": revisionFor(owner.key.ID)}, 204)
	ingest(owner, second) // Retry a pre-configuration submission.
	afterBinding := sourceOverview(owner)
	require.EqualValues(t, 2, afterBinding.Total)
	require.EqualValues(t, 1, afterBinding.Sources[2].Plays)
	require.Equal(t, 1, afterBinding.Sources[0].ConfiguredKeys)
	ingest(owner, second+1)
	require.EqualValues(t, 1, sourceOverview(owner).Sources[0].Plays)
	request(owner, "PATCH", pathForKey(owner.key.ID), map[string]string{"source": "unknown", "revision": revisionFor(owner.key.ID)}, 204)
	bulk := db.SourceSelection{Mode: "unclassified", Destination: db.SourceNavidrome}
	id = preview(bulk)
	ingest(owner, second+2)
	confirm(owner, id, 409)
	require.EqualValues(t, 2, confirm(owner, preview(bulk), 200))
	ingest(owner, second)
	require.EqualValues(t, 4, sourceOverview(owner).Total)
	require.EqualValues(t, 1, sourceOverview(owner).Sources[1].Plays)
	var unchanged int
	require.NoError(t, store.QueryRow(`SELECT COUNT(*) FROM listens WHERE user_id=1 AND source='navidrome'
		AND provenance='connection' AND replay_namespace='legacy' AND listened_at=?`, second+1).Scan(&unchanged))
	require.Equal(t, 1, unchanged)

	identity := func() string {
		var current string
		require.NoError(t, store.QueryRow(`SELECT json_group_array(json_array(event_id,track_id,user_id,listened_at,client,ingestion,measured_ms,replay_namespace,external_key))
			FROM (SELECT * FROM listens ORDER BY event_id)`).Scan(&current))
		return current
	}
	beforeIDs := identity()
	statsBefore := request(owner, "GET", "/apis/web/v1/stats?period=all_time", nil, 200)
	correction := db.SourceSelection{Mode: "groups", Destination: db.SourceUnknown, Groups: []string{groupID(owner, "  Fictional client  ", db.SourceNavidrome)}}
	require.EqualValues(t, 3, confirm(owner, preview(correction), 200))
	ingest(owner, second)
	reimport()
	require.Equal(t, beforeIDs, identity())
	require.JSONEq(t, string(statsBefore), string(request(owner, "GET", "/apis/web/v1/stats?period=all_time", nil, 200)))
	require.EqualValues(t, 3, sourceOverview(owner).Sources[2].Plays)
	require.EqualValues(t, 1, sourceOverview(outsider).Sources[2].Plays)
}
