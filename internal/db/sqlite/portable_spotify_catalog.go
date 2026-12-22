package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/gabehf/koito/internal/portable"
	"github.com/google/uuid"
	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

// The opt-in policy only supplies transaction-local mappings for a fresh,
// single-owner Spotify restore. Do not persist equivalences or edit the stream.
type spotifyCatalogKey struct {
	kind   string
	parent int64 // credited artist for a release, release for a track
	label  string
}

type spotifyCatalogIndex struct {
	artists, albums, tracks map[int64]portable.Catalog
	byArtist, byAlbum       map[int64][]int64
	lookup                  map[spotifyCatalogKey]int64
}

func newSpotifyCatalogIndex() spotifyCatalogIndex {
	return spotifyCatalogIndex{map[int64]portable.Catalog{}, map[int64]portable.Catalog{}, map[int64]portable.Catalog{},
		map[int64][]int64{}, map[int64][]int64{}, map[spotifyCatalogKey]int64{}}
}

// Normalization may veto a collision. It can never authorize a match.
func spotifyCatalogLabel(s string) string {
	return cases.Fold().String(strings.Join(strings.Fields(norm.NFKC.String(s)), " "))
}

func (g spotifyCatalogIndex) add(item portable.Catalog) {
	index := func(parent int64) {
		for _, alias := range item.Aliases {
			key := spotifyCatalogKey{item.Kind, parent, spotifyCatalogLabel(alias.Name)}
			if old, found := g.lookup[key]; found && old != item.Ref {
				g.lookup[key] = 0 // ambiguous, including aliases of other entities
			} else {
				g.lookup[key] = item.Ref
			}
		}
	}
	switch item.Kind {
	case "artist":
		g.artists[item.Ref] = item
		index(0)
	case "album":
		g.albums[item.Ref] = item
		for _, credit := range item.Credits {
			g.byArtist[credit.Artist] = append(g.byArtist[credit.Artist], item.Ref)
			index(credit.Artist)
		}
	case "track":
		g.tracks[item.Ref] = item
		g.byAlbum[item.Album] = append(g.byAlbum[item.Album], item.Ref)
		index(item.Album)
	}
}

func spotifySingleCredit(item portable.Catalog, artist int64) bool {
	return len(item.Credits) == 1 && item.Credits[0].Primary && item.Credits[0].Artist == artist
}

var spotifyVariant = regexp.MustCompile(`(?i)\b(intro|outro|interlude|remix|mix|edit|version|live|remaster(ed)?|acoustic|instrumental|demo|radio|mono|stereo|extended|sped up|slowed|cover|karaoke|re-?recorded|deluxe|edition|bonus|feat|featuring|ft)\b`)

func (g spotifyCatalogIndex) peer(dst spotifyCatalogIndex, item portable.Catalog, parent, target int64) int64 {
	if len(item.Aliases) != 1 || !item.Aliases[0].Primary || item.MBID != nil {
		return 0
	}
	name := item.Aliases[0].Name
	key := spotifyCatalogKey{item.Kind, parent, spotifyCatalogLabel(name)}
	if key.label == "" || g.lookup[key] != item.Ref || item.Kind != "artist" && spotifyVariant.MatchString(name) {
		return 0
	}
	key.parent = target
	id := dst.lookup[key]
	if id == 0 {
		return 0
	}
	var other portable.Catalog
	switch item.Kind {
	case "artist":
		other = dst.artists[id]
	case "album":
		other = dst.albums[id]
	case "track":
		other = dst.tracks[id]
	}
	if len(other.Aliases) != 1 || !other.Aliases[0].Primary || name != other.Aliases[0].Name || other.Various {
		return 0
	}
	if other.MBID != nil {
		parsed, err := uuid.Parse(*other.MBID)
		if err != nil || parsed == uuid.Nil || parsed.String() != *other.MBID {
			return 0
		}
	}
	return id
}

// Stored external evidence can veto a match, never create one. A destination
// Spotify mapping is opaque to portable v4, so it cannot corroborate a URI.
func spotifyCatalogVetoes(ctx context.Context, tx *sql.Tx) (map[int64]bool, error) {
	rows, err := tx.QueryContext(ctx, `
		WITH editions AS (
			SELECT m.source,t.release_id,m.album_id
			FROM navidrome_track_metadata m JOIN tracks t ON t.id=m.track_id
			WHERE nullif(m.album_id,'') IS NOT NULL
		), mixed AS (
			SELECT release_id FROM editions GROUP BY source,release_id HAVING count(DISTINCT album_id)>1
			UNION SELECT e.release_id FROM editions e JOIN (
				SELECT source,album_id FROM editions GROUP BY source,album_id HAVING count(DISTINCT release_id)>1
			) USING(source,album_id)
		)
		SELECT track FROM spotify_execution_recordings
		UNION SELECT track_id FROM listens WHERE ingestion='spotify_import' OR source='spotify'
		UNION SELECT id FROM tracks WHERE release_id IN (SELECT release_id FROM mixed)
		UNION SELECT m.track_id FROM navidrome_track_metadata m
		JOIN tracks t ON t.id=m.track_id JOIN releases r ON r.id=t.release_id
		JOIN artist_tracks c ON c.track_id=t.id JOIN artists a ON a.id=c.artist_id
		LEFT JOIN navidrome_album_metadata b ON b.source=m.source AND b.external_id=m.album_id
		WHERE coalesce(m.metadata->>'version','')<>'' OR coalesce(b.metadata->>'version','')<>''
		   OR (nullif(m.metadata->>'title','') IS NOT NULL AND m.metadata->>'title' NOT IN
		           (SELECT alias FROM track_aliases WHERE track_id=t.id AND is_primary))
		   OR (nullif(m.metadata->>'album','') IS NOT NULL AND m.metadata->>'album' NOT IN
		           (SELECT alias FROM release_aliases WHERE release_id=r.id AND is_primary))
		   OR (nullif(b.metadata->>'name','') IS NOT NULL AND b.metadata->>'name' NOT IN
		           (SELECT alias FROM release_aliases WHERE release_id=r.id AND is_primary))
		   OR (nullif(m.metadata->>'artist','') IS NOT NULL AND m.metadata->>'artist' NOT IN
		           (SELECT alias FROM artist_aliases WHERE artist_id=a.id AND is_primary))
		   OR (t.musicbrainz_id IS NOT NULL AND nullif(m.metadata->>'recording_mbid','')<>t.musicbrainz_id)
		   OR (r.musicbrainz_id IS NOT NULL AND nullif(b.metadata->>'release_mbid','')<>r.musicbrainz_id)
		   OR EXISTS(SELECT 1 FROM json_each(m.metadata,'$.artists') j
		            WHERE nullif(j.value->>'musicBrainzId','')<>a.musicbrainz_id)
		   OR EXISTS(SELECT 1 FROM json_each(b.metadata,'$.artists') j
		            WHERE nullif(j.value->>'musicBrainzId','')<>a.musicbrainz_id)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	veto := map[int64]bool{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		veto[id] = true
	}
	return veto, rows.Err()
}

func reconcileSpotifyCatalog(ctx context.Context, tx *sql.Tx, owner int32) error {
	var total, prior int64
	err := tx.QueryRowContext(ctx, `SELECT count(*),count(l.event_id) FROM temp.portable_events e
		LEFT JOIN listens l ON l.user_id=? AND l.portable_origin=e.origin AND l.portable_event=e.event`, owner).Scan(&total, &prior)
	if err != nil {
		return err
	}
	// On identical replay the normal event loop still verifies every immutable fact.
	if total == prior {
		return nil
	}
	if prior != 0 {
		return fmt.Errorf("%w: mixed replay cannot establish fresh catalog assignments", portable.ErrConflict)
	}

	in, dst := newSpotifyCatalogIndex(), newSpotifyCatalogIndex()
	rows, err := tx.QueryContext(ctx, "SELECT body FROM temp.portable_catalog")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var raw string
		var item portable.Catalog
		if err = rows.Scan(&raw); err != nil {
			return err
		}
		if err = json.Unmarshal([]byte(raw), &item); err != nil {
			return err
		}
		in.add(item)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	// Narrow policy for the writer's untagged catalog. Refuse an enriched
	// source instead of accidentally reserving a destination ID it claims.
	for _, group := range []map[int64]portable.Catalog{in.artists, in.albums, in.tracks} {
		for _, item := range group {
			if item.MBID != nil || item.Duration != 0 {
				return fmt.Errorf("%w: expected native untagged Spotify catalog", portable.ErrConflict)
			}
		}
	}
	// Reject a cross-credit edge that could otherwise escape the scoped
	// artist plan through a release owned by someone else.
	for _, track := range in.tracks {
		album := in.albums[track.Album]
		if album.Various || len(album.Credits) != 1 || !album.Credits[0].Primary || !spotifySingleCredit(track, album.Credits[0].Artist) {
			return fmt.Errorf("%w: expected native Spotify credits", portable.ErrConflict)
		}
	}
	for _, entity := range portableEntities {
		rows, err := tx.QueryContext(ctx, entity.projection())
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			item, err := entity.scan(rows)
			if err != nil {
				return err
			}
			dst.add(item)
		}
		if err = rows.Err(); err != nil {
			return err
		}
	}
	played := func(query string, args ...any) (map[int64]bool, error) {
		rows, err := tx.QueryContext(ctx, query, args...)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		result := map[int64]bool{}
		for rows.Next() {
			var track int64
			if err := rows.Scan(&track); err != nil {
				return nil, err
			}
			result[track] = true
		}
		return result, rows.Err()
	}
	source, err := played("SELECT DISTINCT track FROM temp.portable_events")
	if err != nil {
		return err
	}
	local, err := played("SELECT DISTINCT track_id FROM listens WHERE user_id=?", owner)
	if err != nil {
		return err
	}
	veto, err := spotifyCatalogVetoes(ctx, tx)
	if err != nil {
		return err
	}

	bind, err := tx.PrepareContext(ctx, `UPDATE temp.portable_catalog SET local_id=nullif(?1,0), separate=(?1=0)
		WHERE kind=?2 AND ref=?3`)
	if err != nil {
		return err
	}
	defer bind.Close()
artistLoop:
	for id, artist := range in.artists {
		if err := ctx.Err(); err != nil {
			return err
		}
		// In this mode even an untagged artist needs corroboration. An
		// unresolved name must never fall back to alias-only assignment.
		if _, err = bind.ExecContext(ctx, 0, "artist", id); err != nil {
			return err
		}
		other := in.peer(dst, artist, 0, 0)
		if other == 0 {
			continue
		}
		identified := dst.artists[other].MBID != nil
		legacyExact := false
		titles := map[string]bool{}
		albums, tracks := map[int64]int64{}, map[int64]int64{}
		for _, album := range in.byArtist[id] {
			release := in.peer(dst, in.albums[album], id, other)
			if release == 0 || !spotifySingleCredit(dst.albums[release], other) {
				continue
			}
			matches := map[int64]int64{}
			for _, track := range in.byAlbum[album] {
				t := in.tracks[track]
				target := in.peer(dst, t, album, release)
				if veto[target] {
					continue artistLoop
				}
				if target == 0 || !source[track] || !local[target] ||
					!spotifySingleCredit(dst.tracks[target], other) || dst.tracks[target].Duration < 0 {
					continue
				}
				titles[spotifyCatalogLabel(t.Aliases[0].Name)] = true
				matches[track] = target
			}
			// Preserve the previously accepted exact, entirely untagged
			// projection. Bridging any identifier requires two distinct songs.
			plain := false
			if len(matches) == 1 && !identified && dst.albums[release].MBID == nil {
				for _, target := range matches {
					plain = dst.tracks[target].MBID == nil
				}
				legacyExact = legacyExact || plain
			}
			if len(matches) >= 2 || plain {
				albums[album] = release
				for track, target := range matches {
					tracks[track] = target
				}
			}
		}
		if len(titles) < 2 && !legacyExact {
			continue
		}
		if _, err = bind.ExecContext(ctx, other, "artist", id); err != nil {
			return err
		}
		// Once we supply a new artist mapping, do not allow it to cause
		// opportunistic downstream reuse through the normal matcher.
		for _, album := range in.byArtist[id] {
			if _, err = bind.ExecContext(ctx, albums[album], "album", album); err != nil {
				return err
			}
			for _, track := range in.byAlbum[album] {
				if _, err = bind.ExecContext(ctx, tracks[track], "track", track); err != nil {
					return err
				}
			}
		}
	}
	return nil
}
