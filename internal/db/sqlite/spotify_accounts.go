package sqlite

import (
	"context"
	"encoding/hex"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/gabehf/koito/internal/spotifyhistory"
	"github.com/google/uuid"
)

func (s *Sqlite) CreateSpotifyAccount(ctx context.Context, owner int32, label string) (spotifyhistory.Account, error) {
	label = strings.TrimSpace(label)
	if label == "" || !utf8.ValidString(label) || utf8.RuneCountInString(label) > 80 || strings.ContainsFunc(label, unicode.IsControl) {
		return spotifyhistory.Account{}, spotifyhistory.ErrAccountLabel
	}
	id, err := uuid.NewRandom()
	if err != nil {
		return spotifyhistory.Account{}, err
	}
	account := spotifyhistory.Account{ID: hex.EncodeToString(id[:]), Label: label}
	result, err := s.db.ExecContext(ctx, `INSERT INTO spotify_import_accounts(owner,id,label)
        SELECT ?,?,? WHERE (SELECT COUNT(*) FROM spotify_import_accounts WHERE owner=?)<32`, owner, account.ID, label, owner)
	if err != nil {
		return spotifyhistory.Account{}, err
	}
	n, err := result.RowsAffected()
	if err == nil && n == 0 {
		return spotifyhistory.Account{}, spotifyhistory.ErrAccountLimit
	}
	return account, err
}

const restoredSpotifyScopes = `SELECT DISTINCT replay_namespace FROM listens
    WHERE user_id=? AND replay_namespace>=? AND replay_namespace<?
      AND ingestion='spotify_import' AND external_key IS NOT NULL`

func (s *Sqlite) ListSpotifyAccounts(ctx context.Context, owner int32) ([]spotifyhistory.Account, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,label FROM spotify_import_accounts WHERE owner=? UNION ALL
        SELECT substr(replay_namespace,?), 'Restored Spotify account (' || substr(replay_namespace,?,8) || ')'
        FROM (`+restoredSpotifyScopes+`) restored
        WHERE NOT EXISTS (SELECT 1 FROM spotify_import_accounts WHERE owner=? AND id=substr(restored.replay_namespace,?))
        ORDER BY label,id`, owner, len(spotifyhistory.AccountPrefix)+1, len(spotifyhistory.AccountPrefix)+1,
		owner, spotifyhistory.AccountPrefix, spotifyhistory.AccountPrefixEnd, owner, len(spotifyhistory.AccountPrefix)+1)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	accounts := []spotifyhistory.Account{}
	for rows.Next() {
		var account spotifyhistory.Account
		if err = rows.Scan(&account.ID, &account.Label); err != nil {
			return nil, err
		}
		if spotifyhistory.ValidAccount(account.ID) {
			accounts = append(accounts, account)
		}
	}
	return accounts, rows.Err()
}

func (s *Sqlite) HasSpotifyAccount(ctx context.Context, owner int32, account string) (bool, error) {
	if !spotifyhistory.ValidAccount(account) {
		return false, nil
	}
	var owned bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM spotify_import_accounts WHERE owner=? AND id=?
		UNION ALL SELECT 1 FROM listens WHERE user_id=? AND replay_namespace=? AND ingestion='spotify_import' AND external_key IS NOT NULL)`,
		owner, account, owner, spotifyhistory.AccountPrefix+account).Scan(&owned)
	return owned, err
}
