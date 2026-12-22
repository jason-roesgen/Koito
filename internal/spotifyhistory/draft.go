package spotifyhistory

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"sync"
	"time"

	"github.com/google/uuid"
)

const (
	DraftMaxFiles      = 128
	DraftMaxFileBytes  = 16 << 20
	DraftMaxInputBytes = 2 << 30
	DraftMaxSpoolBytes = 512 << 20
	DraftMaxRecords    = 1_200_000
	draftLifetime      = 30 * time.Minute
)

var (
	ErrDraftUnavailable = errors.New("Spotify draft expired or unavailable")
	ErrDraftBusy        = errors.New("another Spotify draft operation is active")
)

// Drafts permits one server-wide draft. It keeps only validated observations
// in private temporary files and releases them on expiry or cancellation.
type Drafts struct {
	mu    sync.Mutex
	draft *draft
}

type draft struct {
	id         string
	owner      int32
	account    string
	policy     Policy
	expires    time.Time
	timer      *time.Timer
	files      []stagedFile
	inputBytes int64
	spoolBytes int64
	records    int64
}

type stagedFile struct {
	spool   *os.File
	path    string
	receipt FileReceipt
}

type FileReceipt struct {
	Digest   string `json:"sha256"`
	Bytes    int64  `json:"bytes"`
	Records  int64  `json:"records"`
	Repeated bool   `json:"repeated"`
}

type draftRecord struct {
	Event
	TimestampValid bool
}

func (m *Drafts) Start(owner int32, account string, policy Policy) (string, error) {
	if !policy.Valid() || !ValidAccount(account) {
		return "", ErrFormat
	}
	if !m.mu.TryLock() {
		return "", ErrDraftBusy
	}
	defer m.mu.Unlock()
	if m.draft != nil && time.Now().Before(m.draft.expires) {
		return "", ErrDraftBusy
	}
	m.close()
	id, err := uuid.NewRandom()
	if err != nil {
		return "", err
	}
	d := &draft{id: id.String(), owner: owner, account: account, policy: policy, expires: time.Now().Add(draftLifetime)}
	d.timer = time.AfterFunc(draftLifetime, func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.draft == d {
			m.close()
		}
	})
	m.draft = d
	return d.id, nil
}

func (m *Drafts) withDraft(owner int32, id string, work func(*draft) error) error {
	if !m.mu.TryLock() {
		return ErrDraftBusy
	}
	defer m.mu.Unlock()
	d := m.draft
	if d == nil || d.owner != owner || d.id != id || !time.Now().Before(d.expires) {
		return ErrDraftUnavailable
	}
	return work(d)
}

func (m *Drafts) close() {
	if m.draft == nil {
		return
	}
	m.draft.timer.Stop()
	for _, file := range m.draft.files {
		closeDraftFile(file.spool, file.path)
	}
	m.draft = nil
}

func closeDraftFile(file *os.File, path string) {
	file.Close()
	if path != "" {
		_ = os.Remove(path)
	}
}

func (m *Drafts) Delete(owner int32, id string) error {
	return m.withDraft(owner, id, func(*draft) error {
		m.close()
		return nil
	})
}

func (m *Drafts) Upload(ctx context.Context, owner int32, id string, input io.Reader) (FileReceipt, error) {
	var receipt FileReceipt
	err := m.withDraft(owner, id, func(d *draft) error {
		ctx, cancel := context.WithDeadline(ctx, d.expires)
		defer cancel()
		limit := int64(DraftMaxFileBytes)
		raw := &io.LimitedReader{R: input, N: limit + 1}
		hash := sha256.New()
		file, err := os.CreateTemp("", "koito-spotify-draft-*")
		if err != nil {
			return err
		}
		// On Unix this unlinks the spool while its descriptor remains open. On
		// platforms that prohibit unlinking an open file, closeDraftFile removes it.
		path := file.Name()
		if os.Remove(path) == nil {
			path = ""
		}
		retain := false
		defer func() {
			if !retain {
				closeDraftFile(file, path)
			}
		}()
		buffer := bufio.NewWriterSize(file, 64<<10)
		spool := &spoolWriter{writer: buffer, remaining: DraftMaxSpoolBytes - d.spoolBytes}
		encoder := json.NewEncoder(spool)
		err = ReadFile(ctx, io.TeeReader(raw, hash), func(event Event) error {
			receipt.Records++
			if receipt.Records > DraftMaxRecords {
				return ErrLimit
			}
			return encoder.Encode(draftRecord{Event: event, TimestampValid: event.timestampValid})
		})
		if raw.N == 0 {
			return ErrLimit
		}
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		receipt.Bytes = limit + 1 - raw.N
		receipt.Digest = hex.EncodeToString(hash.Sum(nil))
		for _, existing := range d.files {
			if existing.receipt.Digest == receipt.Digest {
				receipt.Repeated = true
				return nil
			}
		}
		if len(d.files) >= DraftMaxFiles || d.records+receipt.Records > DraftMaxRecords ||
			d.inputBytes+receipt.Bytes > DraftMaxInputBytes || spool.overflow {
			return ErrLimit
		}
		if err := buffer.Flush(); err != nil {
			return err
		}
		d.records += receipt.Records
		d.inputBytes += receipt.Bytes
		d.spoolBytes += spool.written
		d.files = append(d.files, stagedFile{spool: file, path: path, receipt: receipt})
		retain = true
		return nil
	})
	return receipt, err
}

type spoolWriter struct {
	writer    io.Writer
	remaining int64
	written   int64
	overflow  bool
}

func (w *spoolWriter) Write(p []byte) (int, error) {
	if w.overflow || int64(len(p)) > w.remaining {
		// Continue hashing a bounded input so exact retries can still be
		// recognized at quota. A new file with discarded bytes is rejected.
		w.overflow = true
		return len(p), nil
	}
	n, err := w.writer.Write(p)
	w.remaining -= int64(n)
	w.written += int64(n)
	return n, err
}

func (m *Drafts) Analyze(ctx context.Context, owner int32, id string, analyze func(context.Context, string, Policy, Observations) error) error {
	return m.Review(ctx, owner, id, func(ctx context.Context, account string, policy Policy, _ []FileReceipt, records Observations) error {
		return analyze(ctx, account, policy, records)
	})
}

func (m *Drafts) Review(ctx context.Context, owner int32, id string,
	analyze func(context.Context, string, Policy, []FileReceipt, Observations) error) error {
	return m.withDraft(owner, id, func(d *draft) error {
		if len(d.files) == 0 {
			return ErrFormat
		}
		ctx, cancel := context.WithDeadline(ctx, d.expires)
		defer cancel()
		receipts := make([]FileReceipt, len(d.files))
		for i, file := range d.files {
			receipts[i] = file.receipt
		}
		return analyze(ctx, d.account, d.policy, receipts, func(visit func(ObservationFile) error) error {
			for _, file := range d.files {
				if err := visit(func(consume func(Event) error) error {
					if _, err := file.spool.Seek(0, io.SeekStart); err != nil {
						return err
					}
					reader := json.NewDecoder(file.spool)
					for i := int64(0); i < file.receipt.Records; i++ {
						if err := ctx.Err(); err != nil {
							return err
						}
						var record draftRecord
						if err := reader.Decode(&record); err != nil {
							return err
						}
						record.Event.timestampValid = record.TimestampValid
						if err := consume(record.Event); err != nil {
							return err
						}
					}
					return nil
				}); err != nil {
					return err
				}
			}
			return nil
		})
	})
}
