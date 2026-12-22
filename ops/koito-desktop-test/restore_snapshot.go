//go:build ignore

// Offline harness for the pinned SQLite restore session. Only the fresh
// disposable working directory has a writable database. stdin is the v4 file.
package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/gabehf/koito/internal/portable"
	_ "modernc.org/sqlite"
)

type Sqlite struct{ db *sql.DB }

type expectation struct {
	Digest, Control string
	Total, Replays  int64
	Reconcile       bool
}

func unchanged(expected string) bool {
	f, err := os.Open("koito.db")
	if err != nil {
		return false
	}
	defer f.Close()
	h := sha256.New()
	_, err = io.Copy(h, f)
	return err == nil && hex.EncodeToString(h.Sum(nil)) == expected
}

func run() int {
	var want expectation
	raw, err := os.ReadFile("expected.json")
	if err != nil || json.Unmarshal(raw, &want) != nil || want.Total <= 0 || !unchanged(want.Control) {
		return 1
	}
	db, err := sql.Open("sqlite", "file:koito.db?mode=rw&_pragma=foreign_keys(ON)")
	if err != nil {
		return 1
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	var owner int32
	if db.QueryRow("SELECT id FROM users WHERE (SELECT count(*) FROM users)=1").Scan(&owner) != nil {
		return 1
	}
	ctx := context.Background()
	var before int64
	if db.QueryRow("SELECT count(*) FROM listens").Scan(&before) != nil {
		return 1
	}
	conn, err := db.Conn(ctx)
	if err != nil {
		return 1
	}
	defer conn.Close()
	session := portableRestoreSession{conn}
	var revision int64
	for pass, label := range []string{"Preview", "Restore", "Replay"} {
		if _, err := os.Stdin.Seek(0, io.SeekStart); err != nil {
			return 1
		}
		// Never set JobID. A receipt shortcut would skip a true replay.
		opts := portable.RestoreOptions{Preview: pass == 0, MaxVersion: portable.Version4, ReconcileSpotify: want.Reconcile}
		opts.Verify = func(sum [32]byte) error {
			if hex.EncodeToString(sum[:]) != want.Digest {
				return portable.ErrInvalid
			}
			return nil
		}
		opts.CheckDestination = func(v int64) error {
			if pass == 0 {
				revision = v
			}
			if v != revision {
				return portable.ErrConflict
			}
			return nil
		}
		fmt.Println(label + " · validating canonical stream…")
		last := int64(0)
		started := time.Now()
		opts.Progress = func(stage string, n int64) {
			if stage != "checking" {
				return
			}
			if n == 0 {
				started = time.Now()
				fmt.Println(label + " · checking destination…")
				return
			}
			bucket := n * 10 / want.Total
			if bucket > last && bucket < 10 {
				last = bucket
				remaining := time.Since(started).Seconds() * float64(want.Total-n) / float64(n)
				fmt.Printf("%s · %d%% · estimated checking time left under %d min\n", label, 10*bucket, int(remaining/60)+1)
			}
		}
		result, err := session.RestorePortableHistory(ctx, owner, os.Stdin, opts)
		if err != nil {
			if errors.Is(err, portable.ErrConflict) {
				switch {
				case strings.Contains(err.Error(), "insufficient track identity"):
					return 28
				case strings.Contains(err.Error(), "matching track has different catalog details"):
					return 27
				case strings.Contains(err.Error(), "different catalog details"):
					return 20
				case strings.Contains(err.Error(), "multiple exact"):
					return 21
				case strings.Contains(err.Error(), "MusicBrainz"):
					return 22
				default:
					return 23
				}
			}
			if errors.Is(err, portable.ErrInvalid) {
				return 24
			}
			return 1
		}
		replays := want.Replays
		if pass == 2 {
			replays = want.Total
		}
		if result.Preview != opts.Preview || result.Replays != replays || result.Inserted != want.Total-replays ||
			result.Rejected != 0 || result.Conflicts != 0 {
			return 25
		}
		if pass == 0 && !unchanged(want.Control) {
			return 26
		}
		// Preview reports prospective inserts and then rolls back.
		expected := before
		if !opts.Preview {
			expected += result.Inserted
		}
		var after int64
		if conn.QueryRowContext(ctx, "SELECT count(*) FROM listens").Scan(&after) != nil || after != expected {
			return 25
		}
		before = after
		fmt.Println(label + " · verified")
	}
	return 0
}

func main() { os.Exit(run()) }
