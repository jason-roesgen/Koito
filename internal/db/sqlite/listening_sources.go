package sqlite

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gabehf/koito/internal/db"
)

const groupProjection = `SELECT MIN(event_id),client,source,COUNT(*),COUNT(measured_ms),MIN(listened_at),MAX(listened_at) FROM listens WHERE `

func (s *Sqlite) GetSourceOverview(ctx context.Context, owner int32, page int) (db.SourceOverview, error) {
	result := db.SourceOverview{Sources: make([]db.SourceSummary, 0, 3), Connections: []db.SourceConnection{}}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return result, err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, `SELECT source,COUNT(*),COUNT(measured_ms),MIN(listened_at),MAX(listened_at)
		FROM listens WHERE user_id=? GROUP BY source`, owner)
	if err != nil {
		return result, err
	}
	defer rows.Close()
	bySource := map[string]db.SourceSummary{}
	for rows.Next() {
		var item db.SourceSummary
		if err := rows.Scan(&item.Source, &item.Plays, &item.Measured, &item.First, &item.Latest); err != nil {
			return result, err
		}
		result.Total += item.Plays
		bySource[item.Source] = item
	}
	if err := rows.Err(); err != nil {
		return result, err
	}
	result.Groups, result.GroupsMore, err = getSourceGroups(ctx, tx, "user_id=?", []any{owner}, db.SourceGroupPageSize, (page-1)*db.SourceGroupPageSize)
	if err != nil {
		return result, err
	}
	rows, err = tx.QueryContext(ctx, `SELECT id,label,listening_source,key FROM api_keys WHERE user_id=? ORDER BY id`, owner)
	if err != nil {
		return result, err
	}
	defer rows.Close()
	for rows.Next() {
		var c db.SourceConnection
		var key string
		if err := rows.Scan(&c.ID, &c.Label, &c.Source, &key); err != nil {
			return result, err
		}
		c.Revision = sourceConnectionRevision(key, c.Source)
		result.Connections = append(result.Connections, c)
		if c.Source != db.SourceUnknown {
			summary := bySource[c.Source]
			summary.ConfiguredKeys++
			bySource[c.Source] = summary
		}
	}
	if err := rows.Err(); err != nil {
		return result, err
	}
	for _, source := range []string{db.SourceNavidrome, db.SourceSpotify, db.SourceUnknown} {
		item := bySource[source]
		item.Source = source
		result.Sources = append(result.Sources, item)
	}
	return result, tx.Commit()
}

func getSourceGroups(ctx context.Context, tx *sql.Tx, filter string, args []any, limit, offset int) ([]db.SourceGroup, bool, error) {
	rows, err := tx.QueryContext(ctx, groupProjection+filter+
		` GROUP BY client,source ORDER BY COUNT(*) DESC,client,source LIMIT ? OFFSET ?`, append(args, limit+1, offset)...)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	groups := make([]db.SourceGroup, 0)
	for rows.Next() {
		var group db.SourceGroup
		var representative int64
		if err := rows.Scan(&representative, &group.Client, &group.Source, &group.Plays, &group.Measured, &group.First, &group.Latest); err != nil {
			return nil, false, err
		}
		group.ID = strconv.FormatInt(representative, 10) + ":" + group.Source
		if len(group.Client) > db.MaxSourceLabelBytes {
			end := db.MaxSourceLabelBytes
			for end > 0 && !utf8.RuneStart(group.Client[end]) {
				end--
			}
			group.Client = group.Client[:end]
			group.ClientTruncated = true
		}
		groups = append(groups, group)
	}
	if len(groups) > limit {
		return groups[:limit], true, rows.Err()
	}
	return groups, false, rows.Err()
}

func sourceSelectionFilter(ctx context.Context, tx *sql.Tx, owner int32, selection db.SourceSelection) (string, []any, error) {
	if selection.Mode == "unclassified" {
		return "user_id=? AND source='unknown'", []any{owner}, nil
	}
	args := []any{owner}
	groups := make([]string, 0, len(selection.Groups))
	for _, group := range selection.Groups {
		event, source, _ := db.ParseSourceGroupID(group)
		var client string
		err := tx.QueryRowContext(ctx, `SELECT client FROM listens WHERE event_id=? AND user_id=? AND source=?`, event, owner, source).Scan(&client)
		if errors.Is(err, sql.ErrNoRows) {
			return "", nil, db.ErrStaleSourcePreview
		}
		if err != nil {
			return "", nil, err
		}
		groups = append(groups, "(client=? AND source=?)")
		args = append(args, client, source)
	}
	return "user_id=? AND (" + strings.Join(groups, " OR ") + ")", args, nil
}

// Fingerprint the selected rows in ID order without retaining an unbounded preview.
func sourceSnapshot(ctx context.Context, tx *sql.Tx, filter string, args []any) (db.SourcePreview, error) {
	result := db.SourcePreview{}
	rows, err := tx.QueryContext(ctx, `SELECT event_id,track_id,listened_at,client,source,provenance,measured_ms
		FROM listens WHERE `+filter+` ORDER BY event_id`, args...)
	if err != nil {
		return result, err
	}
	defer rows.Close()
	hash := sha256.New()
	encoder := json.NewEncoder(hash)
	for rows.Next() {
		var id, track, second int64
		var client, source, provenance string
		var measured *int64
		if err := rows.Scan(&id, &track, &second, &client, &source, &provenance, &measured); err != nil {
			return result, err
		}
		if err := encoder.Encode([]any{id, track, second, client, source, provenance, measured}); err != nil {
			return result, err
		}
		result.Plays++
		if measured != nil {
			result.Measured++
		}
		if result.First == nil || second < *result.First {
			result.First = &second
		}
		if result.Latest == nil || second > *result.Latest {
			result.Latest = &second
		}
	}
	copy(result.Fingerprint[:], hash.Sum(nil))
	return result, rows.Err()
}

func (s *Sqlite) PreviewSourceSelection(ctx context.Context, owner int32, selection db.SourceSelection) (db.SourcePreview, error) {
	if !selection.Valid() {
		return db.SourcePreview{}, errors.New("invalid source selection")
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return db.SourcePreview{}, err
	}
	defer tx.Rollback()
	filter, args, err := sourceSelectionFilter(ctx, tx, owner, selection)
	if err != nil {
		return db.SourcePreview{}, err
	}
	result, err := sourceSnapshot(ctx, tx, filter, args)
	if err != nil {
		return result, err
	}
	result.Destination = selection.Destination
	result.Groups, result.GroupsMore, err = getSourceGroups(ctx, tx, filter, args, db.MaxSourceSelectionGroups, 0)
	if err != nil {
		return result, err
	}
	return result, tx.Commit()
}

func (s *Sqlite) ApplySourceSelection(ctx context.Context, owner int32, selection db.SourceSelection, fingerprint [32]byte) (int64, error) {
	if !selection.Valid() {
		return 0, errors.New("invalid source selection")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	// Acquire SQLite's writer reservation before re-reading the preview. The
	// statement affects zero rows. Incoming writes wait or finish before review.
	if _, err := tx.ExecContext(ctx, `UPDATE listens SET source=source WHERE 0`); err != nil {
		return 0, err
	}
	filter, args, err := sourceSelectionFilter(ctx, tx, owner, selection)
	if err != nil {
		return 0, err
	}
	current, err := sourceSnapshot(ctx, tx, filter, args)
	if err != nil {
		return 0, err
	}
	if current.Plays == 0 || current.Fingerprint != fingerprint {
		return 0, db.ErrStaleSourcePreview
	}
	provenance := "user_confirmed"
	if selection.Destination == db.SourceUnknown {
		provenance = "unclassified"
	}
	res, err := tx.ExecContext(ctx, `UPDATE listens SET source=?,provenance=? WHERE `+filter,
		append([]any{selection.Destination, provenance}, args...)...)
	if err != nil {
		return 0, err
	}
	count, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}
	if count != current.Plays {
		return 0, db.ErrStaleSourcePreview
	}
	return count, tx.Commit()
}

func sourceConnectionRevision(key, source string) string {
	digest := sha256.Sum256([]byte("koito-source-attribution:" + source + ":" + key))
	return hex.EncodeToString(digest[:])
}

func (s *Sqlite) SetSourceConnection(ctx context.Context, owner, keyID int32, source, revision string) error {
	if source != db.SourceUnknown && source != db.SourceNavidrome {
		return errors.New("invalid listening connection source")
	}
	var key, previous string
	err := s.db.QueryRowContext(ctx, `SELECT key,listening_source FROM api_keys WHERE id=? AND user_id=?`, keyID, owner).Scan(&key, &previous)
	if errors.Is(err, sql.ErrNoRows) {
		return db.ErrNotFound
	}
	if err != nil {
		return err
	}
	if sourceConnectionRevision(key, previous) != revision {
		return db.ErrStaleSourceConnection
	}
	res, err := s.db.ExecContext(ctx, `UPDATE api_keys SET listening_source=? WHERE id=? AND user_id=? AND key=? AND listening_source=?`, source, keyID, owner, key, previous)
	if err != nil {
		return err
	}
	count, err := res.RowsAffected()
	if err == nil && count == 0 {
		return db.ErrStaleSourceConnection
	}
	return err
}
