package importer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"slices"
	"strings"

	"github.com/gabehf/koito/internal/cfg"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/export"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/models"
	"github.com/gabehf/koito/internal/utils"
	"github.com/google/uuid"
)

func ImportKoitoFile(ctx context.Context, store importStore, filename string) (result error) {
	l := logger.FromContext(ctx)
	l.Info().Msgf("Beginning Koito import on file: %s", filename)
	var inserted, replays, rejected, filtered int
	var ambiguous int64
	defer func() {
		event := l.Info()
		if result != nil {
			event = l.Warn().Err(result)
		}
		event.Str("file", filename).Int("inserted", inserted).Int("replays", replays).
			Int("rejected", rejected).Int64("ambiguous", ambiguous).Int("filtered", filtered).
			Msg("Koito v1 import result")
	}()
	data := new(export.KoitoExport)
	f, err := os.Open(path.Join(cfg.ConfigDir(), "import", filename))
	if err != nil {
		return fmt.Errorf("ImportKoitoFile: os.Open: %w", err)
	}
	defer f.Close()
	err = json.NewDecoder(f).Decode(data)
	if err != nil {
		return fmt.Errorf("ImportKoitoFile: Decode: %w", err)
	}

	if data.Version != "1" {
		return fmt.Errorf("ImportKoitoFile: unsupported version: %s", data.Version)
	}

	l.Info().Msgf("Beginning data import for user: %s", data.User)

	if warning := data.RestoreWarnings; warning != nil {
		if warning.SameSecondConflicts > 0 {
			ambiguous = warning.SameSecondConflicts
			return fmt.Errorf("Koito v1 restore rejected: %d same-track, same-second conflicts. Restore a consistent SQLite backup instead", warning.SameSecondConflicts)
		}
		if warning.EventsWithOmittedMetadata > 0 {
			l.Warn().Int64("events", warning.EventsWithOmittedMetadata).
				Msg("Koito v1 restores listening history without the omitted event metadata")
		}
	}
	rejected, ambiguous = preflightKoitoListens(data.Listens)
	if rejected != 0 || ambiguous != 0 {
		return fmt.Errorf("Koito v1 restore rejected before writing: %d invalid and %d ambiguous rows", rejected, ambiguous)
	}
	type localKey struct {
		track  int32
		second int64
	}
	resolved := make(map[localKey]struct{})

	for i := range data.Listens {
		if !inImportTimeWindow(data.Listens[i].ListenedAt) {
			filtered++
			continue
		}
		// Count this row as rejected unless it is inserted, replayed or found ambiguous.
		rejected++
		// use this for save/get mbid for all artist/album/track
		var mbid uuid.UUID

		artistIds := make([]int32, 0)
		for _, ia := range data.Listens[i].Artists {
			mbid = uuid.Nil
			if ia.MBID != nil {
				mbid = *ia.MBID
			}
			artist, err := store.GetArtist(ctx, db.GetArtistOpts{
				MusicBrainzID: mbid,
				Name:          getPrimaryAliasFromAliasSlice(ia.Aliases),
			})
			if errors.Is(err, db.ErrNotFound) {
				var imgid = uuid.Nil
				// not a perfect way to check if the image url is an actual source vs manual upload but
				// im like 99% sure it will work perfectly
				if strings.HasPrefix(ia.ImageUrl, "http") || strings.HasPrefix(ia.ImageUrl, "subsonic:") {
					imgid = uuid.New()
				}
				// save artist
				artist, err := store.SaveArtist(ctx, db.SaveArtistOpts{
					Name:          getPrimaryAliasFromAliasSlice(ia.Aliases),
					Image:         imgid,
					ImageSrc:      ia.ImageUrl,
					MusicBrainzID: mbid,
					Aliases:       utils.FlattenAliases(ia.Aliases),
				})
				if err != nil {
					return fmt.Errorf("ImportKoitoFile: %w", err)
				}
				artistIds = append(artistIds, artist.ID)
			} else if err != nil {
				return fmt.Errorf("ImportKoitoFile: %w", err)
			} else {
				artistIds = append(artistIds, artist.ID)
			}
		}
		// call associate album
		albumId := int32(0)
		mbid = uuid.Nil
		if data.Listens[i].Album.MBID != nil {
			mbid = *data.Listens[i].Album.MBID
		}
		album, err := store.GetAlbum(ctx, db.GetAlbumOpts{
			MusicBrainzID: mbid,
			Title:         getPrimaryAliasFromAliasSlice(data.Listens[i].Album.Aliases),
			ArtistID:      artistIds[0],
		})
		if errors.Is(err, db.ErrNotFound) {
			var imgid = uuid.Nil
			// not a perfect way to check if the image url is an actual source vs manual upload but
			// im like 99% sure it will work perfectly
			if strings.HasPrefix(data.Listens[i].Album.ImageUrl, "http") || strings.HasPrefix(data.Listens[i].Album.ImageUrl, "subsonic:") {
				imgid = uuid.New()
			}
			// save album
			album, err = store.SaveAlbum(ctx, db.SaveAlbumOpts{
				Title:          getPrimaryAliasFromAliasSlice(data.Listens[i].Album.Aliases),
				Image:          imgid,
				ImageSrc:       data.Listens[i].Album.ImageUrl,
				MusicBrainzID:  mbid,
				Aliases:        utils.FlattenAliases(data.Listens[i].Album.Aliases),
				ArtistIDs:      artistIds,
				VariousArtists: data.Listens[i].Album.VariousArtists,
			})
			if err != nil {
				return fmt.Errorf("ImportKoitoFile: %w", err)
			}
			albumId = album.ID
		} else if err != nil {
			return fmt.Errorf("ImportKoitoFile: %w", err)
		} else {
			albumId = album.ID
		}

		// call associate track
		mbid = uuid.Nil
		if data.Listens[i].Track.MBID != nil {
			mbid = *data.Listens[i].Track.MBID
		}
		track, err := store.GetTrack(ctx, db.GetTrackOpts{
			MusicBrainzID: mbid,
			Title:         getPrimaryAliasFromAliasSlice(data.Listens[i].Track.Aliases),
			ReleaseID:     albumId,
			ArtistIDs:     artistIds,
		})
		if errors.Is(err, db.ErrNotFound) {
			// save track
			track, err = store.SaveTrack(ctx, db.SaveTrackOpts{
				Title:          getPrimaryAliasFromAliasSlice(data.Listens[i].Track.Aliases),
				RecordingMbzID: mbid,
				Duration:       int32(data.Listens[i].Track.Duration),
				ArtistIDs:      artistIds,
				AlbumID:        albumId,
			})
			if err != nil {
				return fmt.Errorf("ImportKoitoFile: %w", err)
			}
			// save track aliases
			err = store.SaveTrackAliases(ctx, track.ID, utils.FlattenAliases(data.Listens[i].Track.Aliases), "Import")
			if err != nil {
				return fmt.Errorf("ImportKoitoFile: %w", err)
			}
		} else if err != nil {
			return fmt.Errorf("ImportKoitoFile: %w", err)
		}

		key := localKey{track.ID, data.Listens[i].ListenedAt.Unix()}
		if _, seen := resolved[key]; seen {
			rejected--
			ambiguous++
			return fmt.Errorf("Koito v1 restore stopped at row %d: different entries resolve to the same track and second", i+1)
		}
		resolved[key] = struct{}{}

		added, err := store.InsertListen(ctx, db.SaveListenOpts{
			Ingestion: "koito_import",
			TrackID:   track.ID,
			Time:      data.Listens[i].ListenedAt,
			Client:    data.Listens[i].Client,
			UserID:    1,
		})
		if err != nil {
			if errors.Is(err, db.ErrAmbiguousListen) {
				rejected--
				ambiguous++
			}
			return fmt.Errorf("ImportKoitoFile row %d: %w", i+1, err)
		}
		rejected--
		if added {
			inserted++
		} else {
			replays++
		}
	}

	return finishImport(ctx, filename, inserted)
}

// Match the portable identifiers v1 uses for its catalog lookup. The actual
// resolved IDs are checked during restore too, because local aliases may converge.
func preflightKoitoListens(listens []export.KoitoListen) (rejected int, ambiguous int64) {
	type key struct {
		recording string
		second    int64
	}
	seen := make(map[key]struct{})
	for _, listen := range listens {
		if listen.ListenedAt.IsZero() {
			rejected++
			continue
		}
		if !inImportTimeWindow(listen.ListenedAt) {
			continue
		}
		if len(listen.Artists) == 0 {
			rejected++
			continue
		}
		var identity string
		if listen.Track.MBID != nil && *listen.Track.MBID != uuid.Nil {
			identity = listen.Track.MBID.String()
		} else {
			artistKeys := make([]string, len(listen.Artists))
			for i, artist := range listen.Artists {
				artistKeys[i] = portableEntityKey(artist.MBID, artist.Aliases)
			}
			albumKey := portableEntityKey(listen.Album.MBID, listen.Album.Aliases)
			var albumArtistKey string
			if listen.Album.MBID == nil || *listen.Album.MBID == uuid.Nil {
				albumArtistKey = artistKeys[0]
			}
			slices.Sort(artistKeys)
			raw, _ := json.Marshal([]any{getPrimaryAliasFromAliasSlice(listen.Track.Aliases), albumKey, albumArtistKey, slices.Compact(artistKeys)})
			identity = string(raw)
		}
		k := key{identity, listen.ListenedAt.Unix()}
		if _, exists := seen[k]; exists {
			ambiguous++
		}
		seen[k] = struct{}{}
	}
	return rejected, ambiguous
}

func portableEntityKey(mbid *uuid.UUID, aliases []models.Alias) string {
	if mbid != nil && *mbid != uuid.Nil {
		return "mbid:" + mbid.String()
	}
	return "title:" + getPrimaryAliasFromAliasSlice(aliases)
}

func getPrimaryAliasFromAliasSlice(aliases []models.Alias) string {
	for _, a := range aliases {
		if a.Primary {
			return a.Alias
		}
	}
	return ""
}
