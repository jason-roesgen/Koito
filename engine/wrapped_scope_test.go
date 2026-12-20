package engine_test

import (
	"net/http"
	"testing"

	"github.com/gabehf/koito/internal/db"
	"github.com/stretchr/testify/require"
)

func TestScopedWrappedHTTP(t *testing.T) {
	truncateTestData(t)
	t.Cleanup(func() { truncateTestData(t) })
	owner, cookie := acceptanceSession(t, "wrapped-owner")
	other, outsider := acceptanceSession(t, "wrapped-other")
	require.NoError(t, store.Exec(`
		INSERT INTO releases(id) VALUES(1);
		INSERT INTO tracks(id,release_id,duration) VALUES(1,1,120),(2,1,0);
		INSERT INTO listens(user_id,track_id,listened_at,source,provenance,measured_ms)
		VALUES (?,1,unixepoch('2024-02-29'),'navidrome','connection',NULL),
		       (?,1,unixepoch('2024-02-29'),'spotify','import_format',250123),
		       (?,2,unixepoch('2024-02-29'),'spotify','import_format',0),
		       (?,1,unixepoch('2024-02-29'),'spotify','import_format',1000000)`, owner, owner, owner, other))
	login(t)
	getApiKey(t, session)
	const path = "wrapped?year=2024&tz=UTC"
	acceptanceResponse(t, acceptanceAPI+path, "", "", http.StatusUnauthorized)
	acceptanceResponse(t, acceptanceAPI+path, "", apikey, http.StatusUnauthorized)
	for _, invalid := range []string{"owner_id=1", "year=2024", "source=", "source=bogus", "duration_mode=", "duration_mode=nope", "cutoff=1", "rank_by=bogus"} {
		acceptanceResponse(t, acceptanceAPI+path+"&"+invalid, cookie, "", http.StatusBadRequest)
	}
	acceptanceResponse(t, acceptanceAPI+"wrapped?tz=not-a-zone", cookie, "", http.StatusBadRequest)
	report := acceptanceReport[db.WrappedYear](t, path+"&source=spotify&source=navidrome&source=spotify&rank_by=time&duration_mode=measured", cookie)
	require.Equal(t, []string{"navidrome", "spotify"}, *report.Sources)
	require.EqualValues(t, 3, report.Totals.Plays)
	require.Equal(t, "250123", *report.Duration.SelectedMS)
	require.EqualValues(t, 2, report.Duration.MeasuredEvents)
	require.Equal(t, "0", *report.Tracks[1].Duration.SelectedMS)
	require.Equal(t, "personal", report.Generation.Scope)
	require.Equal(t, "2025-01-01T00:00:00Z", report.Generation.CutoffExclusive.Format("2006-01-02T15:04:05Z07:00"))
	all := acceptanceReport[db.WrappedYear](t, path, cookie)
	require.Equal(t, []string{}, *all.Sources)
	require.Equal(t, db.DurationEstimated, all.Generation.DurationMode)
	require.Equal(t, "240000", *all.Duration.SelectedMS)
	their := acceptanceReport[db.WrappedYear](t, path+"&source=spotify", outsider)
	require.EqualValues(t, 1, their.Totals.Plays)
	legacy := acceptanceResponse(t, "/apis/web/v1/"+path+"&source=unknown", cookie, "", http.StatusOK)
	require.NotContains(t, string(legacy), `"generation"`)
	require.Contains(t, string(legacy), `"plays":4`)
}
