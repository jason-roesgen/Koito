package sqlite

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/export"
	"github.com/gabehf/koito/internal/models"
	"github.com/stretchr/testify/require"
)

func TestListeningExportV1Contract(t *testing.T) {
	store := repeatFixture(t)
	// Match production's multiple connections for the exporter's catalog lookups
	// while its listen cursor is open.
	store.db.SetMaxOpenConns(4)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	require.NoError(t, store.Exec(`INSERT INTO release_aliases VALUES(1,'Album','test',1);
		UPDATE tracks SET duration=241 WHERE id=1;`))
	// The private second user's listen belongs to the same catalog but must not be exported.
	first := time.Date(2024, 3, 31, 0, 59, 59, 0, time.UTC)
	recordRepeats(t, store, 1, 1, first.Unix())
	recordRepeats(t, store, 3, 2, first.Unix()+1)
	var output bytes.Buffer
	require.NoError(t, export.ExportData(ctx, &models.User{ID: 1, Username: "test user"}, store, &output))

	var envelope struct {
		Version    string            `json:"version"`
		ExportedAt time.Time         `json:"exported_at"`
		User       string            `json:"user"`
		Listens    []json.RawMessage `json:"listens"`
	}
	require.NoError(t, json.Unmarshal(output.Bytes(), &envelope))
	require.Equal(t, "1", envelope.Version)
	require.Equal(t, "test user", envelope.User)
	require.Equal(t, time.UTC, envelope.ExportedAt.Location())
	require.False(t, envelope.ExportedAt.IsZero())
	require.Len(t, envelope.Listens, 1)
	var listen map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(envelope.Listens[0], &listen))
	require.JSONEq(t, `"2024-03-31T00:59:59Z"`, string(listen["listened_at"]))
	require.JSONEq(t, `"import"`, string(listen["client"]))
	assertJSONFields(t, listen["track"], map[string]string{
		"mbid": `null`, "duration": `241`,
	})
	assertJSONFields(t, listen["album"], map[string]string{
		"mbid": `null`, "image_url": `""`, "various_artists": `false`,
	})
	for entity, name := range map[string]string{"track": `"Long track"`, "album": `"Album"`} {
		var item struct{ Aliases []json.RawMessage }
		require.NoError(t, json.Unmarshal(listen[entity], &item))
		require.Len(t, item.Aliases, 1)
		assertJSONFields(t, item.Aliases[0], map[string]string{"alias": name, "source": `"test"`, "is_primary": `true`})
	}
	var artists []json.RawMessage
	require.NoError(t, json.Unmarshal(listen["artists"], &artists))
	require.Len(t, artists, 2)
	for _, artist := range artists {
		assertJSONFields(t, artist, map[string]string{"mbid": `null`, "image_url": `""`})
		var credit map[string]json.RawMessage
		require.NoError(t, json.Unmarshal(artist, &credit))
		require.Contains(t, []string{"true", "false"}, string(credit["is_primary"]))
	}
}

// Assert known fields while allowing additions, as required of a v1 reader.
func assertJSONFields(t *testing.T, raw []byte, fields map[string]string) {
	t.Helper()
	var actual map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(raw, &actual))
	for key, value := range fields {
		require.Contains(t, actual, key)
		require.JSONEq(t, value, string(actual[key]), key)
	}
}

func TestAnnualAndArchiveJSONV1Contracts(t *testing.T) {
	store := repeatFixture(t)
	// Whole-minute display and image formatting must leave both JSON formats in exact seconds.
	require.NoError(t, store.Exec("UPDATE tracks SET duration=241 WHERE id=1"))
	ctx := context.Background()
	loc, err := time.LoadLocation("Europe/Berlin")
	require.NoError(t, err)
	start := time.Date(2024, 1, 1, 0, 0, 0, 0, loc)
	end := start.AddDate(1, 0, 0)
	period := db.NewWrappedPeriod(2024, loc, end)
	recordRepeats(t, store, 1, 1, start.Unix()-1, start.Unix(), end.Unix()-1, end.Unix())
	recordRepeats(t, store, 3, 1, start.Unix()+3600) // Unknown duration still counts as a play.

	assertAnnual := func(raw []byte) map[string]json.RawMessage {
		t.Helper()
		// Required fields and units from the initial v1 consumer in 035d6dc.
		assertJSONFields(t, raw, map[string]string{
			"schema_version": `1`, "dataset": `"recorded"`, "history_coverage": `"unknown"`,
			"duration_basis": `"catalog_duration_estimate"`, "rank_by": `"plays"`,
			"totals": `{"plays":3,"estimated_seconds":482,"plays_with_known_duration":2,
				"active_days":2,"unique_tracks":2,"unique_artists":3,"unique_albums":1}`,
		})
		var report map[string]json.RawMessage
		require.NoError(t, json.Unmarshal(raw, &report))
		assertJSONFields(t, report["period"], map[string]string{
			"year": `2024`, "current_year": `2025`, "timezone": `"Europe/Berlin"`,
			"start": `"2024-01-01T00:00:00+01:00"`, "end_exclusive": `"2025-01-01T00:00:00+01:00"`,
			"as_of": `"2025-01-01T00:00:00+01:00"`, "calendar_year_complete": `true`,
		})
		for _, field := range []string{"top_tracks", "top_artists", "top_albums"} {
			var rows []struct {
				ID    int    `json:"id"`
				Name  string `json:"name"`
				Image string `json:"image"`
				Plays int    `json:"plays"`
				Time  int    `json:"estimated_seconds"`
			}
			require.NoError(t, json.Unmarshal(report[field], &rows), field)
			require.NotEmpty(t, rows, field)
			require.Positive(t, rows[0].ID)
			require.NotEmpty(t, rows[0].Name)
			require.Equal(t, 482, rows[0].Time)
			var first []json.RawMessage
			require.NoError(t, json.Unmarshal(report[field], &first))
			var row map[string]json.RawMessage
			require.NoError(t, json.Unmarshal(first[0], &row))
			require.Contains(t, row, "image")
			require.Positive(t, rows[0].Plays)
		}
		return report
	}

	report, err := store.GetWrappedYear(ctx, period, "plays")
	require.NoError(t, err)
	encoded, err := json.Marshal(report)
	require.NoError(t, err)
	legacy := assertAnnual(encoded)
	require.NotContains(t, legacy, "musical_profile")
	require.NotContains(t, legacy, "album_scores")

	require.NoError(t, store.Exec(`INSERT INTO navidrome_metadata_sync VALUES ('active',100,'{}');
		INSERT INTO navidrome_album_metadata VALUES ('active','edition','{"release_date":"1990"}',100);
		INSERT INTO navidrome_track_metadata VALUES ('active',1,'recording','edition','matched','{"genres":["Jazz"]}',100);`))
	period.MetadataSource = "active"
	edition, err := store.CreateWrappedEdition(ctx, 1, "Historical", "v0.5.0-rc.1", period, "plays")
	require.NoError(t, err)
	detail, err := store.GetWrappedEdition(ctx, 1, edition.ID)
	require.NoError(t, err)
	manifest, err := json.Marshal(detail.Edition)
	require.NoError(t, err)
	assertJSONFields(t, manifest, map[string]string{
		"archive_version": `1`, "annual_schema_version": `1`, "application_version": `"v0.5.0-rc.1"`,
		"source_scope": `"legacy_instance_all_recorded"`, "cutoff_exclusive": `"2024-12-31T23:00:00Z"`,
	})
	var snapshot map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(detail.Snapshot, &snapshot))
	withProfile := assertAnnual(snapshot["report"])
	require.Contains(t, withProfile, "musical_profile")
	assertJSONFields(t, snapshot["methodologies"], map[string]string{
		"wrapped_annual": `1`, "estimated_catalog_listening_time": `1`, "musical_profile": `1`,
		"certification_plays": `1`, "certification_time": `1`,
	})
	assertJSONFields(t, snapshot["thresholds"], map[string]string{
		"play_step": `200`, "gold_time_seconds": `30000`, "repeat_minimum_plays": `3`, "daily_minimum_plays": `50`,
	})
}
