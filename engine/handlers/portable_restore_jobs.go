package handlers

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/portable"
	"github.com/gabehf/koito/internal/utils"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

const portableJobRetention = 24 * time.Hour
const portableReviewLifetime = 10 * time.Minute
const portableWorkerLimit = 90 * time.Minute

type portableJob struct {
	ID       string           `json:"id"`
	Owner    int32            `json:"owner"`
	Digest   string           `json:"sha256"`
	Bytes    int64            `json:"bytes"`
	State    string           `json:"state"`
	Stage    string           `json:"stage,omitempty"`
	Events   int64            `json:"events"`
	Revision string           `json:"revision,omitempty"`
	Expires  time.Time        `json:"expires_at"`
	Result   *portable.Result `json:"result,omitempty"`
	Message  string           `json:"message,omitempty"`
}

type PortableRestoreJobs struct {
	mu          sync.Mutex
	store       db.PortableHistoryStore
	dir         string
	slot        chan struct{}
	job         *portableJob
	session     db.PortableRestoreSession
	destination int64
	cancel      context.CancelFunc
	active      chan struct{}
	uploading   bool
	lifetime    context.Context
	stop        context.CancelFunc
	lock        *sql.DB
	lease       *sql.Conn
}

// The private SQLite file holds a process-lifetime writer reservation. It
// protects the single on-disk spool even if two servers share a config folder.
func OpenPortableRestoreJobs(store db.PortableHistoryStore, dir string, slot chan struct{}) (*PortableRestoreJobs, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	lock, err := sql.Open("sqlite", filepath.Join(dir, "lock.sqlite"))
	if err != nil {
		return nil, err
	}
	conn, err := lock.Conn(context.Background())
	if err != nil {
		lock.Close()
		return nil, err
	}
	if _, err := conn.ExecContext(context.Background(), "BEGIN EXCLUSIVE"); err != nil {
		conn.Close()
		lock.Close()
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	j := &PortableRestoreJobs{store: store, dir: dir, slot: slot, lifetime: ctx, stop: cancel, lock: lock, lease: conn}
	if err := j.load(); err != nil {
		j.Close()
		return nil, err
	}
	go j.expiry()
	return j, nil
}

func (j *PortableRestoreJobs) Close() {
	j.stop()
	j.mu.Lock()
	active := j.active
	j.mu.Unlock()
	if active != nil {
		<-active
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	j.closeSession()
	_, _ = j.lease.ExecContext(context.Background(), "ROLLBACK")
	j.lease.Close()
	j.lock.Close()
}

func (j *PortableRestoreJobs) archive() string  { return filepath.Join(j.dir, "history.ndjson") }
func (j *PortableRestoreJobs) manifest() string { return filepath.Join(j.dir, "job.json") }

func (j *PortableRestoreJobs) save(job *portableJob) error {
	raw, err := json.Marshal(job)
	if err != nil {
		return err
	}
	path := j.manifest() + ".tmp"
	f, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer os.Remove(path)
	_, err = f.Write(raw)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err := os.Rename(path, j.manifest()); err != nil {
		return err
	}
	dir, err := os.Open(j.dir)
	if err != nil {
		return err
	}
	defer dir.Close()
	if err := dir.Sync(); err != nil {
		return err
	}
	j.job = job
	return nil
}

func (j *PortableRestoreJobs) load() error {
	_ = os.Remove(j.manifest() + ".tmp")
	_ = os.Remove(j.archive() + ".tmp")
	data, err := os.ReadFile(j.manifest())
	if errors.Is(err, os.ErrNotExist) {
		_ = os.Remove(j.archive())
		return nil
	}
	if err != nil {
		return err
	}
	var job portableJob
	if err := json.Unmarshal(data, &job); err != nil {
		return err
	}
	j.job = &job
	if job.State == "restoring" {
		// Keep the routes and janitor available if the receipt or spool
		// cannot be read or updated at startup.
		_ = j.maintain()
		return nil
	}
	switch job.State {
	case "analyzing", "review":
		if !time.Now().Before(job.Expires) {
			j.expire()
			return nil
		}
		job = *j.job
		job.State, job.Stage, job.Revision, job.Events, job.Result = "staged", "", "", 0, nil
		job.Message = "The server restarted. Analyze the staged file again."
		job.Expires = time.Now().Add(portableJobRetention)
		if err := j.save(&job); err != nil {
			return err
		}
	case "completed", "cancelled":
		_ = os.Remove(j.archive())
	}
	j.expire()
	return nil
}

func (j *PortableRestoreJobs) reconcile() error {
	if j.job == nil || j.job.State != "restoring" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	result, found, err := j.store.PortableRestoreReceipt(ctx, j.job.Owner, j.job.ID)
	if err != nil || !found {
		return err
	}
	job := *j.job
	job.State, job.Stage, job.Revision, job.Result = "completed", "", "", &result
	job.Message = ""
	job.Expires = time.Now().Add(portableJobRetention)
	if err := j.save(&job); err != nil {
		return err
	}
	_ = os.Remove(j.archive())
	return nil
}

func (j *PortableRestoreJobs) closeSession() {
	if j.session != nil {
		j.session.Close()
		j.session = nil
	}
}

// maintain runs under mu, or during startup before the jobs are exposed.
// An inactive restore remains recoverable until a receipt lookup succeeds.
func (j *PortableRestoreJobs) maintain() error {
	if j.job == nil || j.active != nil || j.uploading {
		return nil
	}
	if j.job.State == "restoring" {
		if err := j.reconcile(); err != nil {
			return err
		}
		if j.job.State == "restoring" && time.Now().Before(j.job.Expires) {
			job := *j.job
			job.State, job.Stage = "staged", ""
			job.Message = "No committed receipt was found. Analyze the staged file again."
			return j.save(&job)
		}
	}
	j.expire()
	return nil
}

func (j *PortableRestoreJobs) expire() {
	if j.job == nil || j.active != nil || j.uploading || time.Now().Before(j.job.Expires) {
		return
	}
	if j.job.State == "review" {
		j.closeSession()
		job := *j.job
		job.State, job.Revision, job.Result = "staged", "", nil
		job.Message = "Review expired. Analyze the staged file again."
		job.Expires = time.Now().Add(portableJobRetention)
		_ = j.save(&job)
		return
	}
	// Remove the payload first. A crash cannot leave an untracked private file.
	if err := os.Remove(j.archive()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return
	}
	if err := os.Remove(j.manifest()); err == nil || errors.Is(err, os.ErrNotExist) {
		j.job = nil
	}
}

func (j *PortableRestoreJobs) expiry() {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-j.lifetime.Done():
			return
		case <-ticker.C:
			j.mu.Lock()
			if j.lifetime.Err() == nil {
				_ = j.maintain()
			}
			j.mu.Unlock()
		}
	}
}

func (j *PortableRestoreJobs) Routes(r chi.Router) {
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "private, no-store")
			w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
			if middleware.GetUserFromContext(r.Context()) == nil {
				utils.WriteError(w, "session required", http.StatusUnauthorized)
				return
			}
			if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Header.Get("X-Koito-Portable-Restore") != "1" {
				utils.WriteError(w, "explicit restore request required", http.StatusForbidden)
				return
			}
			next.ServeHTTP(w, r)
		})
	})
	r.Get("/", j.status)
	r.Post("/", j.upload)
	r.Post("/{id}/{action}", j.action)
	r.Delete("/{id}", j.discard)
}

func (j *PortableRestoreJobs) status(w http.ResponseWriter, r *http.Request) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.job == nil || j.job.Owner != middleware.GetUserFromContext(r.Context()).ID {
		utils.WriteJSON(w, http.StatusOK, nil)
		return
	}
	if err := j.maintain(); err != nil {
		utils.WriteError(w, "restore result temporarily unavailable", http.StatusServiceUnavailable)
		return
	}
	utils.WriteJSON(w, http.StatusOK, j.job)
}

func (j *PortableRestoreJobs) upload(w http.ResponseWriter, r *http.Request) {
	owner := middleware.GetUserFromContext(r.Context()).ID
	if r.Header.Get("X-Koito-History-Destination") != strconv.FormatInt(int64(owner), 10) {
		utils.WriteError(w, "restore destination must be the signed-in account", http.StatusForbidden)
		return
	}
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != portableMediaType {
		utils.WriteError(w, "expected a portable NDJSON history file", http.StatusUnsupportedMediaType)
		return
	}
	if r.ContentLength == 0 || r.ContentLength > portable.MaxFile {
		utils.WriteError(w, "expected a file up to 1 GiB", http.StatusRequestEntityTooLarge)
		return
	}

	j.mu.Lock()
	if err := j.maintain(); err != nil {
		j.mu.Unlock()
		utils.WriteError(w, "restore result temporarily unavailable", http.StatusServiceUnavailable)
		return
	}
	if j.uploading || j.active != nil || j.job != nil && j.job.State != "completed" && j.job.State != "cancelled" {
		j.mu.Unlock()
		utils.WriteError(w, "a portable restore job already occupies the staging slot", http.StatusConflict)
		return
	}
	j.uploading = true
	j.mu.Unlock()
	defer func() {
		j.mu.Lock()
		j.uploading = false
		j.mu.Unlock()
	}()

	control := http.NewResponseController(w)
	deadline := time.Now().Add(30 * time.Minute)
	for _, err := range []error{control.SetReadDeadline(deadline), control.SetWriteDeadline(deadline)} {
		if err != nil && !errors.Is(err, http.ErrNotSupported) {
			utils.WriteError(w, "could not set upload deadline", http.StatusInternalServerError)
			return
		}
	}
	path := j.archive() + ".tmp"
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		utils.WriteError(w, "could not stage file", http.StatusInternalServerError)
		return
	}
	defer os.Remove(path)
	hash := sha256.New()
	r.Body = http.MaxBytesReader(w, r.Body, portable.MaxFile)
	count, err := io.Copy(io.MultiWriter(f, hash), r.Body)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil || count == 0 || r.Context().Err() != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			utils.WriteError(w, "file exceeds the 1 GiB staging quota", http.StatusRequestEntityTooLarge)
		} else {
			utils.WriteError(w, "file upload did not complete", http.StatusBadRequest)
		}
		return
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	if err := os.Rename(path, j.archive()); err != nil {
		utils.WriteError(w, "could not stage file", http.StatusInternalServerError)
		return
	}
	job := &portableJob{ID: uuid.NewString(), Owner: owner, Digest: hex.EncodeToString(hash.Sum(nil)),
		Bytes: count, State: "staged", Expires: time.Now().Add(portableJobRetention)}
	if err := j.save(job); err != nil {
		_ = os.Remove(j.archive())
		utils.WriteError(w, "could not save restore job", http.StatusInternalServerError)
		return
	}
	utils.WriteJSON(w, http.StatusCreated, job)
}

func (j *PortableRestoreJobs) owns(r *http.Request) bool {
	return j.job != nil && j.job.Owner == middleware.GetUserFromContext(r.Context()).ID &&
		j.job.ID == chi.URLParam(r, "id")
}

func (j *PortableRestoreJobs) discard(w http.ResponseWriter, r *http.Request) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if !j.owns(r) {
		utils.WriteError(w, "restore job unavailable", http.StatusNotFound)
		return
	}
	if j.active != nil || j.uploading || j.job.State == "restoring" {
		utils.WriteError(w, "wait for the restore job to settle before discarding it", http.StatusConflict)
		return
	}
	j.closeSession()
	for _, path := range []string{j.archive(), j.manifest()} {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			utils.WriteError(w, "could not remove restore job", http.StatusInternalServerError)
			return
		}
	}
	j.job = nil
	w.WriteHeader(http.StatusNoContent)
}

func (j *PortableRestoreJobs) action(w http.ResponseWriter, r *http.Request) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.owns(r) {
		if err := j.maintain(); err != nil {
			utils.WriteError(w, "restore result temporarily unavailable", http.StatusServiceUnavailable)
			return
		}
	}
	if !j.owns(r) {
		utils.WriteError(w, "restore job unavailable", http.StatusNotFound)
		return
	}
	action := chi.URLParam(r, "action")
	if action == "cancel" {
		if j.cancel == nil || j.job.Stage == "committing" {
			utils.WriteError(w, "job is not cancellable", http.StatusConflict)
			return
		}
		j.cancel()
		w.WriteHeader(http.StatusAccepted)
		return
	}
	if j.active != nil || j.uploading || j.lifetime.Err() != nil {
		utils.WriteError(w, "another restore operation is active", http.StatusConflict)
		return
	}
	job := *j.job
	preview := action == "analyze"
	switch {
	case preview && (job.State == "staged" || job.State == "review" || job.State == "failed"):
		j.closeSession()
		job.State = "analyzing"
	case action == "apply" && job.State == "review" && j.session != nil &&
		r.Header.Get("X-Koito-History-Preview") == job.Revision &&
		r.Header.Get("X-Koito-History-Digest") == job.Digest && time.Now().Before(job.Expires):
		job.State = "restoring"
		job.Expires = time.Now().Add(portableJobRetention)
	default:
		utils.WriteError(w, "job or confirmation is stale. Analyze the file again", http.StatusConflict)
		return
	}
	select {
	case j.slot <- struct{}{}:
	default:
		utils.WriteError(w, "another portable operation is running", http.StatusTooManyRequests)
		return
	}
	job.Revision, job.Stage, job.Events, job.Result, job.Message = "", "validating", 0, nil, ""
	if err := j.save(&job); err != nil {
		<-j.slot
		utils.WriteError(w, "could not save restore job", http.StatusInternalServerError)
		return
	}
	ctx, cancel := context.WithTimeout(j.lifetime, portableWorkerLimit)
	j.active, j.cancel = make(chan struct{}), cancel
	go j.run(ctx, preview, job, j.session, j.destination)
	utils.WriteJSON(w, http.StatusAccepted, &job)
}

var errPortableJobStale = errors.New("portable restore destination changed")
var errPortableJobDigest = errors.New("staged portable file changed")

func (j *PortableRestoreJobs) run(ctx context.Context, preview bool, job portableJob, session db.PortableRestoreSession, destination int64) {
	var err error
	var result portable.Result
	if session == nil {
		session, err = j.store.OpenPortableRestore(ctx)
	}
	if err == nil {
		var f *os.File
		f, err = os.Open(j.archive())
		if err == nil {
			lastFlush := time.Now()
			opts := portable.RestoreOptions{Preview: preview, MaxVersion: portable.Version4, JobID: job.ID,
				Verify: func(sum [32]byte) error {
					if hex.EncodeToString(sum[:]) != job.Digest {
						return errPortableJobDigest
					}
					return nil
				},
				CheckDestination: func(revision int64) error {
					if !preview && destination != revision {
						return errPortableJobStale
					}
					destination = revision
					return nil
				},
				Progress: func(stage string, events int64) {
					j.mu.Lock()
					defer j.mu.Unlock()
					if stage == j.job.Stage && time.Since(lastFlush) < 2*time.Second {
						return
					}
					lastFlush = time.Now()
					update := *j.job
					update.Stage, update.Events = stage, events
					_ = j.save(&update)
				},
			}
			result, err = session.RestorePortableHistory(ctx, job.Owner, f, opts)
			f.Close()
		}
	}

	j.mu.Lock()
	defer j.mu.Unlock()
	defer func() {
		j.cancel()
		j.cancel = nil
		<-j.slot
		close(j.active)
		j.active = nil
	}()
	// Check cancellation under the same lock used to accept it, before
	// publishing a successful preview or retaining its confirmation session.
	if preview && err == nil {
		err = ctx.Err()
	}
	if err != nil || !preview {
		if session != nil {
			session.Close()
		}
		j.session = nil
	}
	if !preview {
		// Resolve even a failed commit response against the atomic receipt.
		if reconcileErr := j.reconcile(); reconcileErr != nil {
			return
		}
		if j.job.State == "completed" {
			return
		}
	}
	job = *j.job
	job.Stage = ""
	job.Expires = time.Now().Add(portableJobRetention)
	switch {
	case err == nil && preview:
		j.session, j.destination = session, destination
		job.State, job.Revision, job.Result = "review", uuid.NewString(), &result
		job.Expires = time.Now().Add(portableReviewLifetime)
	case errors.Is(err, errPortableJobStale):
		job.State, job.Message = "staged", "Destination changed after analysis. Analyze the file again."
	case errors.Is(ctx.Err(), context.Canceled) && j.lifetime.Err() == nil:
		job.State, job.Message = "cancelled", "Cancelled before any history was committed."
	case errors.Is(err, errPortableJobDigest):
		job.State, job.Message = "failed", "The staged file no longer matches its upload. Discard it and upload again."
	case errors.Is(err, portable.ErrConflict):
		job.State, job.Message, job.Result = "failed", "Portable history conflicts with the destination.", &result
	case errors.Is(err, portable.ErrInvalid):
		job.State, job.Message, job.Result = "failed", "The file did not pass portable history validation.", &result
	default:
		job.State, job.Message = "failed", "Restore did not commit. Analyze again or discard the file."
	}
	if err := j.save(&job); err == nil && job.State == "cancelled" {
		_ = os.Remove(j.archive())
	}
}
