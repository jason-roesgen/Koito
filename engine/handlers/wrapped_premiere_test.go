package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/internal/cfg"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/db/sqlite"
	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/require"
)

func TestWrappedPremiereCivilTime(t *testing.T) {
	for _, test := range []struct{ zone, wall, utc string }{
		{"Europe/Berlin", "12-31T00:00", "2026-12-30T23:00:00Z"},
		{"America/New_York", "12-31T00:00", "2026-12-31T05:00:00Z"},
		{"Pacific/Kiritimati", "12-31T00:00", "2026-12-30T10:00:00Z"},
		{"Europe/Berlin", "03-29T02:30", "2026-03-29T01:00:00Z"},
		{"Europe/Berlin", "10-25T02:30", "2026-10-25T01:30:00Z"},
	} {
		t.Run(test.zone+"/"+test.wall, func(t *testing.T) {
			zone, err := time.LoadLocation(test.zone)
			require.NoError(t, err)
			wall, err := time.Parse("01-02T15:04", test.wall)
			require.NoError(t, err)
			settings := cfg.WrappedPremiereConfig{Zone: zone, WallTime: wall}
			require.Equal(t, test.utc, premiereInstant(2026, settings).UTC().Format(time.RFC3339))
		})
	}
}

func TestWrappedPremiereSyntheticHTTP(t *testing.T) {
	require.NoError(t, cfg.Load(func(string) string { return "" }, "test"))
	store, err := sqlite.NewInMemory()
	require.NoError(t, err)
	t.Cleanup(func() { store.Close(t.Context()) })
	require.NoError(t, store.Exec(`
   INSERT INTO users(id,username,password,role) VALUES (1,'admin-fixture','fixture','admin'),(2,'user-fixture','fixture','user');
   INSERT INTO releases(id) VALUES(1);
   INSERT INTO tracks(id,release_id,duration) VALUES (1,1,240),(2,1,180);
   INSERT INTO track_aliases VALUES (1,'Earlier fixture','test',1),(2,'Hidden fixture','test',1);
   INSERT INTO listens(user_id,track_id,listened_at,source,provenance,measured_ms) VALUES
      (1,1,unixepoch('2025-06-01'),'navidrome','connection',NULL),
      (1,2,unixepoch('2026-06-01'),'spotify','import_format',120000);
 `))
	ctx := t.Context()
	zone, err := time.LoadLocation("Europe/Berlin")
	require.NoError(t, err)
	unlock := time.Date(2026, 12, 31, 0, 0, 0, 0, zone)
	now := unlock.Add(-time.Nanosecond)
	owner, err := store.SaveSession(ctx, 1, time.Now().Add(time.Hour), false)
	require.NoError(t, err)
	other, err := store.SaveSession(ctx, 2, time.Now().Add(time.Hour), false)
	require.NoError(t, err)
	legacyNow, err := store.CreateWrappedEdition(ctx, 1, "Hidden legacy", "test", db.NewWrappedPeriod(2026, zone, now), "plays")
	require.NoError(t, err)
	legacyOld, err := store.CreateWrappedEdition(ctx, 1, "Earlier legacy", "test", db.NewWrappedPeriod(2025, zone, now), "plays")
	require.NoError(t, err)
	scope, err := db.NewAnalyticsScope(1, []string{"navidrome", "spotify"})
	require.NoError(t, err)
	opts, err := db.NewWrappedGeneration(scope, 2026, zone, now, "", "plays", db.DurationHybrid)
	require.NoError(t, err)
	staged, err := store.StageWrappedEdition(ctx, opts, "test")
	require.NoError(t, err)
	personal, err := store.StageWrappedEdition(ctx, opts, "test")
	require.NoError(t, err)
	_, _, err = store.SaveWrappedPersonalEdition(ctx, 1, personal.Reference, "Hidden personal")
	require.NoError(t, err)
	frozen, err := store.GetWrappedEdition(ctx, 1, legacyOld.ID)
	require.NoError(t, err)

	premiere := NewWrappedPremiere(cfg.WrappedPremiereConfig{Zone: zone, WallTime: time.Date(2001, 12, 31, 0, 0, 0, 0, time.UTC)}, store, func() time.Time { return now })
	legacy, scoped, slots := WrappedHandlers(store, store, premiere)
	router := chi.NewRouter()
	router.Use(http.NewCrossOriginProtection().Handler)
	router.Get("/wrapped", legacy)
	router.Get("/wrapped/premiere", premiere.Status)
	router.Group(func(r chi.Router) {
		r.Use(middleware.Authenticate(store, middleware.AuthModeSessionCookie))
		r.Get("/analytics/wrapped", scoped)
		r.Post("/wrapped/premiere/override", premiere.Override)
		r.Get("/wrapped/soundtrack/1", premiere.GuardSoundtrack(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
		WrappedArchiveRoutes(r, store, "test", premiere)
		WrappedPersonalEditionRoutes(r, store, "test", slots, premiere)
	})
	request := func(method, path, session, body string, code int) string {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		if session != "" {
			req.AddCookie(&http.Cookie{Name: "koito_session", Value: session})
		}
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)
		require.Equal(t, code, res.Code, "%s %s: %s", method, path, res.Body.String())
		if code == 423 {
			require.Equal(t, "private, no-store", res.Header().Get("Cache-Control"))
			require.NotContains(t, res.Body.String(), "fixture")
		}
		return res.Body.String()
	}
	adminID, userID := owner.ID.String(), other.ID.String()
	const archives = "/wrapped/editions"
	const items = "/wrapped/personal-editions"
	const approval = `{"year":2026,"confirm_spoilers":true}`
	const generate = `{"year":2026,"sources":["navidrome","spotify"],"duration_mode":"hybrid"}`
	const create = `{"year":2026,"rank_by":"plays","name":"test"}`
	request("GET", "/wrapped?year=2026&tz=Pacific%2FKiritimati", "", "", 423)
	for _, selection := range []string{"", "&source=navidrome", "&source=spotify", "&source=navidrome&source=spotify"} {
		request("GET", "/analytics/wrapped?year=2026"+selection, adminID, "", 423)
	}
	request("POST", archives, adminID, create, 423)
	request("POST", items+"/preview", adminID, generate, 423)
	request("GET", archives+"/"+legacyNow.ID, adminID, "", 423)
	request("GET", archives+"/"+legacyNow.ID, userID, "", 404)
	request("GET", items+"/"+personal.Reference, adminID, "", 423)
	request("GET", items+"/"+personal.Reference+"?view=report", adminID, "", 423)
	request("GET", items+"/"+personal.Reference, userID, "", 404)
	request("GET", items+"/preview/"+staged.Reference, adminID, "", 423)
	request("POST", items, adminID, `{"name":"test","reference":"`+staged.Reference+`"}`, 423)
	request("POST", items, adminID, `{"name":"test","reference":"`+personal.Reference+`"}`, 423)
	require.NotContains(t, request("GET", archives, adminID, "", 200), "Hidden legacy")
	require.JSONEq(t, `[]`, request("GET", items, adminID, "", 200))
	request("GET", "/wrapped/soundtrack/1", adminID, "", 423)
	var past db.WrappedYear
	require.NoError(t, json.Unmarshal([]byte(request("GET", "/wrapped?year=2025", adminID, "", 200)), &past))
	require.Len(t, past.Memories.Years, 1)
	require.NotContains(t, past.Memories.TrackCatalog, int32(2))
	require.Contains(t, string(frozen.Snapshot), "Hidden fixture")
	served := request("GET", archives+"/"+legacyOld.ID, adminID, "", 200)
	require.NotContains(t, served, "Hidden fixture")
	untouched, err := store.GetWrappedEdition(ctx, 1, legacyOld.ID)
	require.NoError(t, err)
	require.Equal(t, frozen, untouched)

	request("POST", "/wrapped/premiere/override", "", "{}", 401)
	request("POST", "/wrapped/premiere/override", userID, approval, 403)
	request("POST", "/wrapped/premiere/override", adminID, `{"year":2026}`, 400)
	request("POST", "/wrapped/premiere/override", adminID, approval, 204)
	request("GET", "/wrapped?year=2026", adminID, "", 200)
	request("GET", "/wrapped?year=2026", userID, "", 423)

	now = unlock
	var report db.WrappedYear
	require.NoError(t, json.Unmarshal([]byte(request("GET", "/analytics/wrapped?year=2026&tz=Europe%2FBerlin&source=navidrome&source=spotify", adminID, "", 200)), &report))
	require.False(t, report.Period.Complete)
	require.True(t, unlock.Add(time.Second).Equal(report.Generation.CutoffExclusive))
	now = unlock.Add(time.Nanosecond)
	request("GET", items+"/"+personal.Reference, adminID, "", 200)
	now = time.Date(2027, 1, 1, 0, 0, 0, 0, zone)
	require.NoError(t, json.Unmarshal([]byte(request("GET", "/analytics/wrapped?year=2026&tz=Europe%2FBerlin", userID, "", 200)), &report))
	require.True(t, report.Period.Complete)
	require.True(t, now.Equal(report.Generation.CutoffExclusive))
	request("GET", "/wrapped?year=2027&tz=Europe%2FBerlin", adminID, "", 423)
}
