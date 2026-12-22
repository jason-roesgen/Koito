package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	migrations "github.com/gabehf/koito/db/migrations_sqlite"
	"github.com/gabehf/koito/internal/db"
	"github.com/google/uuid"
	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"
)

func TestWrappedArchiveUpgradePersistenceAndIsolation(t *testing.T) {
	ctx := context.Background()
	dsn := filepath.Join(t.TempDir(), "archive.db") + "?_pragma=journal_mode(WAL)&_pragma=foreign_keys(ON)"
	open := func() *Sqlite {
		raw, err := sql.Open("sqlite", dsn)
		require.NoError(t, err)
		t.Cleanup(func() { raw.Close() })
		return &Sqlite{db: raw}
	}
	store := open()
	goose.SetBaseFS(migrations.Files)
	require.NoError(t, goose.SetDialect("sqlite3"))
	require.NoError(t, goose.UpTo(store.db, ".", 3))
	require.NoError(t, store.Exec(`
		INSERT INTO users(id,username,password) VALUES (1,'first','test'),(2,'second','test');
		INSERT INTO releases(id) VALUES (1);
		INSERT INTO tracks(id,release_id,duration) VALUES (1,1,200);
		INSERT INTO track_aliases VALUES (1,'Original name','test',1);
		INSERT INTO navidrome_metadata_sync VALUES ('active',100,'{}');
		INSERT INTO navidrome_album_metadata VALUES ('active','edition','{"release_date":"1990"}',100);
		INSERT INTO navidrome_track_metadata VALUES ('active',1,'recording','edition','matched','{"genres":["Jazz"]}',100);`))
	loc, err := time.LoadLocation("Europe/Berlin")
	require.NoError(t, err)
	jan := time.Date(2024, 1, 1, 0, 0, 0, 0, loc)
	march := jan.AddDate(0, 2, 0)
	listen := "INSERT INTO listens(track_id,listened_at,user_id,client) VALUES (1,?,1,?)"
	require.NoError(t, store.Exec(listen, jan.Unix(), "navidrome"))
	require.NoError(t, store.Exec(listen, march.Unix(), "third-party"))
	require.NoError(t, store.Exec(listen, march.Unix()+1, "already-recorded-after-cutoff"))
	require.NoError(t, goose.UpTo(store.db, ".", 4))
	period := db.NewWrappedPeriod(2024, loc, march)
	period.MetadataSource = "active"
	edition := seedLegacyWrappedEdition(t, store, period)
	require.EqualValues(t, 2, edition.Totals.Plays)
	require.Equal(t, db.WrappedLegacySourceScope, edition.SourceScope)
	require.EqualValues(t, march.Unix()+1, edition.CutoffExclusive.Unix())
	require.False(t, edition.Complete)
	require.Positive(t, edition.StorageBytes)
	frozen, err := store.GetWrappedEdition(ctx, 1, edition.ID)
	require.NoError(t, err)
	var snapshot db.WrappedArchiveSnapshot
	require.NoError(t, json.Unmarshal(frozen.Snapshot, &snapshot))
	require.Equal(t, "v0.5.0-test", frozen.Edition.ApplicationVersion)
	require.EqualValues(t, 1, snapshot.Report.SchemaVersion)
	require.Equal(t, eraSourceCounts(), snapshot.Sources.Breakdown)
	require.Equal(t, "raw_recorded_client", snapshot.Sources.BreakdownBasis)
	require.EqualValues(t, 200, snapshot.Metadata.Tracks[1].DurationSeconds)
	require.JSONEq(t, `{"genres":["Jazz"]}`, string(snapshot.Metadata.Tracks[1].Tags))
	require.JSONEq(t, `{"release_date":"1990"}`, string(snapshot.Metadata.Editions["edition"]))
	require.EqualValues(t, 100, snapshot.Metadata.ObservedAt.Unix())
	require.Equal(t, 1, snapshot.Methodologies["wrapped_annual"])
	require.Equal(t, db.RepeatSessionMinimumPlays, snapshot.Thresholds.RepeatMinimumPlays)

	// All existing records, including the archived catalog snapshot, survive restart.
	require.NoError(t, store.db.Close())
	store = open()
	require.NoError(t, store.Exec(listen, march.Unix()+2, "navidrome"))
	require.NoError(t, store.Exec(listen, jan.Unix()+10, "spotify"))
	require.NoError(t, store.Exec(`
		UPDATE tracks SET duration=180;
		UPDATE track_aliases SET alias='Corrected name';
		UPDATE navidrome_track_metadata SET metadata='{"genres":["Soul"]}';
		UPDATE navidrome_metadata_sync SET observed_at=200;`))
	livePeriod := db.NewWrappedPeriod(2024, loc, jan.AddDate(2, 0, 0))
	livePeriod.MetadataSource = "active"
	regenerated := seedLegacyWrappedEdition(t, store, livePeriod)
	require.NotEqual(t, edition.ID, regenerated.ID)
	require.True(t, regenerated.Complete)
	require.EqualValues(t, 5, regenerated.Totals.Plays)
	require.EqualValues(t, jan.AddDate(1, 0, 0).Unix(), regenerated.CutoffExclusive.Unix())
	require.NoError(t, store.RenameWrappedEdition(ctx, 1, edition.ID, "Renamed"))
	replay, err := store.GetWrappedEdition(ctx, 1, edition.ID)
	require.NoError(t, err)
	require.Equal(t, "Renamed", replay.Edition.Name)
	require.Equal(t, frozen.Snapshot, replay.Snapshot)
	require.Equal(t, "Original name", snapshot.Report.Tracks[0].Name)
	// A reader still returns the encoded methodology and thresholds. The
	// current report can adopt different values without rewriting the edition.
	liveReport, err := store.GetWrappedYear(ctx, livePeriod, "plays")
	require.NoError(t, err)
	nextMethod := db.NewWrappedArchiveSnapshot(liveReport)
	nextMethod.Methodologies["wrapped_annual"] = 2
	nextMethod.Thresholds.RepeatMinimumPlays = 10
	nextPayload, err := compressWrappedSnapshot(nextMethod)
	require.NoError(t, err)
	// Simulate an edition written by a newer producer in a separate row.
	require.NoError(t, store.Exec("UPDATE wrapped_editions SET payload=? WHERE id=?", nextPayload, regenerated.ID))
	nextEdition, err := store.GetWrappedEdition(ctx, 1, regenerated.ID)
	require.NoError(t, err)
	var nextSnapshot db.WrappedArchiveSnapshot
	require.NoError(t, json.Unmarshal(nextEdition.Snapshot, &nextSnapshot))
	require.Equal(t, 2, nextSnapshot.Methodologies["wrapped_annual"])
	require.Equal(t, 10, nextSnapshot.Thresholds.RepeatMinimumPlays)
	replay, err = store.GetWrappedEdition(ctx, 1, edition.ID)
	require.NoError(t, err)
	require.Equal(t, frozen.Snapshot, replay.Snapshot)

	other, err := store.ListWrappedEditions(ctx, 2)
	require.NoError(t, err)
	require.Empty(t, other)
	_, err = store.GetWrappedEdition(ctx, 2, edition.ID)
	require.ErrorIs(t, err, sql.ErrNoRows)
	require.ErrorIs(t, store.RenameWrappedEdition(ctx, 2, edition.ID, "Other"), sql.ErrNoRows)
	require.ErrorIs(t, store.DeleteWrappedEdition(ctx, 2, edition.ID), sql.ErrNoRows)
	require.NoError(t, store.DeleteWrappedEdition(ctx, 1, edition.ID))
	_, err = store.GetWrappedEdition(ctx, 1, edition.ID)
	require.ErrorIs(t, err, sql.ErrNoRows)
	items, err := store.ListWrappedEditions(ctx, 1)
	require.NoError(t, err)
	require.Equal(t, []db.WrappedEdition{regenerated}, items)
	require.NoError(t, goose.DownTo(store.db, ".", 3))
	count, err := store.Count("SELECT COUNT(*) FROM listens")
	require.NoError(t, err)
	require.Equal(t, 5, count)
	_, err = store.Count("SELECT COUNT(*) FROM wrapped_editions")
	require.Error(t, err)
}

func eraSourceCounts() []db.WrappedSourceCount {
	return []db.WrappedSourceCount{
		{Client: "navidrome", Plays: 1, EstimatedSeconds: 200},
		{Client: "third-party", Plays: 1, EstimatedSeconds: 200},
	}
}

// Use the original v1 row shape when seeding archives before migration 020.
func seedLegacyWrappedEdition(t *testing.T, store *Sqlite, period db.WrappedPeriod) db.WrappedEdition {
	t.Helper()
	snapshot, err := store.readWrappedSnapshot(t.Context(), period, "plays")
	require.NoError(t, err)
	payload, err := compressWrappedSnapshot(snapshot)
	require.NoError(t, err)
	edition := db.WrappedEdition{
		ID: uuid.NewString(), GeneratedAt: time.Now().UTC(), ArchiveVersion: 1, AnnualSchema: snapshot.Report.SchemaVersion,
		ApplicationVersion: "v0.5.0-test", Year: period.Year, Timezone: period.Timezone, RankBy: "plays",
		CutoffExclusive: period.CutoffExclusive().UTC(), ObservedThrough: period.AsOf.UTC(), Complete: period.Complete,
		SourceScope: db.WrappedLegacySourceScope, Totals: snapshot.Report.Totals, StorageBytes: int64(len(payload)),
	}
	info, err := json.Marshal(edition)
	require.NoError(t, err)
	require.NoError(t, store.Exec(`INSERT INTO wrapped_editions(id,user_id,name,created_at,info,payload)
		VALUES (?,1,'Legacy fixture',?,?,?)`, edition.ID, edition.GeneratedAt.UnixNano(), string(info), payload))
	edition.Name = "Legacy fixture"
	return edition
}
