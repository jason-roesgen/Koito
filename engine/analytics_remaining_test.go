package engine_test

import (
	"net/http"
	"testing"

	"github.com/gabehf/koito/internal/db"
	"github.com/stretchr/testify/require"
)

func TestScopedMilestonesProfileAndAlbumScoreHTTP(t *testing.T) {
	truncateTestData(t)
	t.Cleanup(func() { truncateTestData(t) })
	owner, first := acceptanceSession(t, "remaining-owner")
	other, second := acceptanceSession(t, "remaining-other")
	require.NoError(t, store.Exec(`
		INSERT INTO releases(id) VALUES(1);
		INSERT INTO tracks(id,release_id,duration) VALUES(1,1,240);
		INSERT INTO listens(user_id,track_id,listened_at,source,provenance,measured_ms) VALUES
		  (?,1,unixepoch('2024-03-30 23:00:00'),'navidrome','connection',NULL),
		  (?,1,unixepoch('2024-03-31 21:59:59'),'spotify','import_format',0),
		  (?,1,unixepoch('2024-03-31 22:00:00'),'unknown','unclassified',NULL),
		  (?,1,unixepoch('2024-03-30 23:00:00'),'spotify','import_format',1000000)`, owner, owner, owner, other))
	login(t)
	getApiKey(t, session)
	for _, path := range []string{"milestones", "musical-profile", "album/1/score"} {
		endpoint := acceptanceAPI + path
		acceptanceResponse(t, endpoint, "", "", http.StatusUnauthorized)
		acceptanceResponse(t, endpoint, "", apikey, http.StatusUnauthorized)
		for _, query := range []string{"owner_id=1", "source=invalid", "duration_mode=measured"} {
			acceptanceResponse(t, endpoint+"?"+query, first, "", http.StatusBadRequest)
		}
	}
	type scopedMilestones struct {
		Sources []string `json:"sources"`
		db.MilestoneHistory
	}
	milestones := acceptanceReport[scopedMilestones](t, "milestones?source=spotify&source=navidrome", first)
	require.Equal(t, []string{"navidrome", "spotify"}, milestones.Sources)
	require.EqualValues(t, 2, milestones.Plays)
	require.EqualValues(t, 8, milestones.Minutes)
	all := acceptanceReport[scopedMilestones](t, "milestones", first)
	require.Equal(t, []string{}, all.Sources)
	require.EqualValues(t, 3, all.Plays)
	require.EqualValues(t, 1, acceptanceReport[scopedMilestones](t, "milestones", second).Plays)
	legacy := acceptanceResponse(t, "/apis/web/v1/milestones", first, "", http.StatusOK)
	require.NotContains(t, string(legacy), `"sources"`)
	require.Contains(t, string(legacy), `"plays":4`)
	const profilePath = "musical-profile?range=custom&from=2024-03-31&to=2024-03-31&tz=Europe/Berlin"
	profile := acceptanceReport[db.MusicalProfile](t, profilePath, first)
	require.EqualValues(t, 2, profile.Totals.Plays)
	require.EqualValues(t, 480, profile.Totals.Seconds)
	require.EqualValues(t, 1, acceptanceReport[db.MusicalProfile](t, profilePath, second).Totals.Plays)
	acceptanceResponse(t, acceptanceAPI+"musical-profile?tz=invalid", first, "", http.StatusBadRequest)
	score := acceptanceResponse(t, acceptanceAPI+"album/1/score?source=unknown", first, "", http.StatusOK)
	require.JSONEq(t, `{"sources":["unknown"],"score":null}`, string(score))
	score = acceptanceResponse(t, "/apis/web/v1/album/1/score", first, "", http.StatusOK)
	require.JSONEq(t, `null`, string(score))
	acceptanceResponse(t, acceptanceAPI+"album/99/score", first, "", http.StatusNotFound)
}
