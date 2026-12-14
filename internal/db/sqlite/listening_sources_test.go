package sqlite

import (
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gabehf/koito/internal/db"
	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"
)

func TestSourceConnectionMigration(t *testing.T) {
	raw := eventDatabase(t, filepath.Join(t.TempDir(), "sources.db"))
	require.NoError(t, goose.UpTo(raw, ".", 7))
	_, err := raw.Exec(`INSERT INTO users(id,username,password) VALUES(1,'owner','fixture'),(2,'other','fixture');
		INSERT INTO api_keys(id,user_id,key,label,created_at) VALUES(12,1,'synthetic-secret','old key',1234)`)
	require.NoError(t, err)
	require.NoError(t, goose.UpTo(raw, ".", 8))
	s := &Sqlite{db: raw}
	ctx := t.Context()
	user, err := s.GetUserByApiKey(ctx, "synthetic-secret")
	require.NoError(t, err)
	require.Equal(t, db.SourceUnknown, user.ListeningSource)
	require.ErrorIs(t, s.SetSourceConnection(ctx, 2, 12, db.SourceNavidrome, sourceConnectionRevision("synthetic-secret", db.SourceUnknown)), db.ErrNotFound)
	require.NoError(t, s.SetSourceConnection(ctx, 1, 12, db.SourceNavidrome, sourceConnectionRevision("synthetic-secret", db.SourceUnknown)))
	user, err = s.GetUserByApiKey(ctx, "synthetic-secret")
	require.NoError(t, err)
	require.Equal(t, db.SourceNavidrome, user.ListeningSource)
	require.NoError(t, goose.UpTo(raw, ".", 8))
	verifyEventIntegrity(t, raw)
	require.NoError(t, goose.DownTo(raw, ".", 7))
	var key string
	require.NoError(t, raw.QueryRow("SELECT key FROM api_keys WHERE id=12 AND user_id=1 AND created_at=1234").Scan(&key))
	require.Equal(t, "synthetic-secret", key)
}

func TestSourceSelectionTransactionAndConcurrentIngestion(t *testing.T) {
	raw := eventDatabase(t, filepath.Join(t.TempDir(), "concurrent.db"))
	raw.SetMaxOpenConns(4)
	_, err := raw.Exec("PRAGMA journal_mode=WAL")
	require.NoError(t, err)
	require.NoError(t, goose.Up(raw, "."))
	_, err = raw.Exec(`INSERT INTO users(id,username,password) VALUES(1,'owner','fixture'),(2,'other','fixture');
		INSERT INTO releases(id) VALUES(1); INSERT INTO tracks(id,release_id) VALUES(1,1)`)
	require.NoError(t, err)
	s := &Sqlite{db: raw}
	ctx := t.Context()
	for _, user := range []int32{1, 2} {
		for _, at := range []int64{10, 20} {
			require.NoError(t, s.SaveListen(ctx, db.SaveListenOpts{UserID: user, TrackID: 1, Time: time.Unix(at, 0)}))
		}
	}
	selection := db.SourceSelection{Mode: "unclassified", Destination: db.SourceNavidrome}
	preview, err := s.PreviewSourceSelection(ctx, 1, selection)
	require.NoError(t, err)
	require.EqualValues(t, 2, preview.Plays)
	_, err = raw.Exec(`CREATE TRIGGER fixture_reject_assignment BEFORE UPDATE OF source ON listens
		WHEN NEW.source='navidrome' AND OLD.listened_at=20 BEGIN SELECT RAISE(FAIL,'fixture assignment failure'); END`)
	require.NoError(t, err)
	_, err = s.ApplySourceSelection(ctx, 1, selection, preview.Fingerprint)
	require.ErrorContains(t, err, "fixture assignment failure")
	remaining, err := s.PreviewSourceSelection(ctx, 1, selection)
	require.NoError(t, err)
	require.Equal(t, preview.Fingerprint, remaining.Fingerprint)
	_, err = raw.Exec("DROP TRIGGER fixture_reject_assignment")
	require.NoError(t, err)

	var update int64
	var applyErr, ingestErr error
	var workers sync.WaitGroup
	workers.Go(func() { update, applyErr = s.ApplySourceSelection(ctx, 1, selection, preview.Fingerprint) })
	workers.Go(func() {
		ingestErr = s.SaveListen(ctx, db.SaveListenOpts{UserID: 1, TrackID: 1, Time: time.Unix(30, 0)})
	})
	workers.Wait()
	require.NoError(t, ingestErr)
	if errors.Is(applyErr, db.ErrStaleSourcePreview) {
		require.Zero(t, update)
	} else {
		require.NoError(t, applyErr)
		require.EqualValues(t, 2, update)
	}
	var source string
	require.NoError(t, raw.QueryRow("SELECT source FROM listens WHERE listened_at=30").Scan(&source))
	require.Equal(t, db.SourceUnknown, source)
	var unaffected int
	require.NoError(t, raw.QueryRow("SELECT COUNT(*) FROM listens WHERE user_id=2 AND source='unknown'").Scan(&unaffected))
	require.Equal(t, 2, unaffected)
}

func TestSourceGroupsUseExactLabelsAndCurrentSource(t *testing.T) {
	s := repeatFixture(t)
	ctx := t.Context()
	for _, listen := range []db.SaveListenOpts{
		{TrackID: 1, UserID: 1, Time: time.Unix(20, 0), Client: " raw "},
		{TrackID: 1, UserID: 1, Time: time.Unix(20, 0), Client: " raw ", Source: db.SourceSpotify, Provenance: "import_format", ReplayNamespace: "fixture-spotify"},
		{TrackID: 1, UserID: 1, Time: time.Unix(21, 0), Client: "raw"},
		{TrackID: 1, UserID: 1, Time: time.Unix(22, 0)},
		{TrackID: 1, UserID: 2, Time: time.Unix(22, 0)},
	} {
		require.NoError(t, s.SaveListen(ctx, listen))
	}
	initial, err := s.GetSourceOverview(ctx, 1, 1)
	require.NoError(t, err)
	sel := db.SourceSelection{Mode: "groups", Destination: db.SourceNavidrome}
	for _, group := range initial.Groups {
		if group.Source == db.SourceUnknown && (group.Client == " raw " || group.Client == "") {
			sel.Groups = append(sel.Groups, group.ID)
		}
	}
	before, err := s.PreviewSourceSelection(ctx, 1, sel)
	require.NoError(t, err)
	require.EqualValues(t, 2, before.Plays)
	require.Len(t, before.Groups, 2)
	updated, err := s.ApplySourceSelection(ctx, 1, sel, before.Fingerprint)
	require.NoError(t, err)
	require.EqualValues(t, 2, updated)
	overview, err := s.GetSourceOverview(ctx, 1, 1)
	require.NoError(t, err)
	require.EqualValues(t, 4, overview.Total)
	require.Len(t, overview.Groups, 4)
	require.EqualValues(t, 2, overview.Sources[0].Plays)
	require.EqualValues(t, 1, overview.Sources[1].Plays)
	require.EqualValues(t, 1, overview.Sources[2].Plays)
	other, err := s.GetSourceOverview(ctx, 2, 1)
	require.NoError(t, err)
	require.EqualValues(t, 1, other.Sources[2].Plays)
}

func TestSourceGroupsCorrectLongLabelsAfterBulkAssignment(t *testing.T) {
	s := repeatFixture(t)
	ctx := t.Context()
	prefix := strings.Repeat("界", 1500)
	for i, label := range []string{prefix + "A", prefix + "B", ""} {
		require.NoError(t, s.SaveListen(ctx, db.SaveListenOpts{TrackID: 1, UserID: 1, Time: time.Unix(int64(40+i), 0), Client: label}))
	}
	bulk := db.SourceSelection{Mode: "unclassified", Destination: db.SourceNavidrome}
	p, err := s.PreviewSourceSelection(ctx, 1, bulk)
	require.NoError(t, err)
	_, err = s.ApplySourceSelection(ctx, 1, bulk, p.Fingerprint)
	require.NoError(t, err)
	overview, err := s.GetSourceOverview(ctx, 1, 1)
	require.NoError(t, err)
	var ids []string
	for _, g := range overview.Groups {
		if g.ClientTruncated {
			require.LessOrEqual(t, len(g.Client), db.MaxSourceLabelBytes)
			ids = append(ids, g.ID)
		}
	}
	require.Len(t, ids, 2)
	require.NotEqual(t, ids[0], ids[1])
	correction := db.SourceSelection{Mode: "groups", Destination: db.SourceUnknown, Groups: ids}
	_, err = s.PreviewSourceSelection(ctx, 2, correction)
	require.ErrorIs(t, err, db.ErrStaleSourcePreview)
	p, err = s.PreviewSourceSelection(ctx, 1, correction)
	require.NoError(t, err)
	require.EqualValues(t, 2, p.Plays)
	n, err := s.ApplySourceSelection(ctx, 1, correction, p.Fingerprint)
	require.NoError(t, err)
	require.EqualValues(t, 2, n)
	for i, label := range []string{prefix + "A", prefix + "B", ""} {
		var actual, source string
		require.NoError(t, s.db.QueryRow("SELECT client,source FROM listens WHERE user_id=1 AND listened_at=?", 40+i).Scan(&actual, &source))
		require.Equal(t, label, actual)
		if label == "" {
			require.Equal(t, db.SourceNavidrome, source)
		} else {
			require.Equal(t, db.SourceUnknown, source)
		}
	}
	_, err = s.PreviewSourceSelection(ctx, 1, correction)
	require.ErrorIs(t, err, db.ErrStaleSourcePreview)
}
