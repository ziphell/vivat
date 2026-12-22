package gen

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/vivat-ai/vivat/internal/config"
	"github.com/vivat-ai/vivat/internal/jobs"
)

// idempotencyTTL is how long a local idempotency key stays bound to the job
// it created. Mirrors the 7-day window of the platform task idempotency table.
const idempotencyTTL = 7 * 24 * time.Hour

// ErrIdempotencyConflict is returned when an idempotency key is reused for a
// request whose semantic content differs from the one the key was bound to.
var ErrIdempotencyConflict = errors.New("idempotency key was already used for a different request")

// IdempotencyReservation is the outcome of ReserveIdempotency.
//
// When Replayed is false the caller owns a fresh reservation and must run a
// job under JobID (the key is now bound to it). When Replayed is true a live
// or finished job already exists for the same key and request: Job is that
// record and the caller should return it instead of submitting again.
type IdempotencyReservation struct {
	Key      string
	Digest   string
	JobID    string
	Replayed bool
	Job      *jobs.Job
}

type idempotencyRecord struct {
	Key       string    `json:"key"`
	Digest    string    `json:"digest"`
	JobID     string    `json:"jobId"`
	CreatedAt time.Time `json:"createdAt"`
	ExpiresAt time.Time `json:"expiresAt"`
}

func idempotencyDir() string {
	return filepath.Join(config.Home(), "idempotency")
}

func idempotencyPath(key string) string {
	sum := sha256.Sum256([]byte(key))
	return filepath.Join(idempotencyDir(), hex.EncodeToString(sum[:])+".json")
}

// ReserveIdempotency resolves req's idempotency key ("auto" derives a stable
// content key), checks the local ledger under $VIVAT_HOME/idempotency and
// either replays an existing job or reserves a new job id for the request.
//
// Rules:
//   - no key: returns (nil, nil) — nothing to reserve.
//   - same key + same request digest + existing job running or succeeded:
//     replay that job (Replayed=true).
//   - same key + different request digest: ErrIdempotencyConflict.
//   - same key + existing job failed/canceled/interrupted: a new attempt is
//     allowed under the same key (the provider-side idempotency key is still
//     the same, so upstream dedupe windows remain effective).
//   - expired or stale records (job file gone) are discarded and replaced.
func ReserveIdempotency(req *Request) (*IdempotencyReservation, error) {
	if req == nil {
		return nil, nil
	}
	key := resolveIdempotencyKey(req)
	if key == "" {
		return nil, nil
	}
	req.IdempotencyKey = key
	digest := requestContentKey(*req)
	dir := idempotencyDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	pruneExpiredIdempotency(dir, now)
	path := idempotencyPath(key)
	store := jobs.NewStore(config.Home())

	for attempt := 0; attempt < 80; attempt++ {
		data, err := os.ReadFile(path)
		if os.IsNotExist(err) {
			jobID := strings.TrimSpace(req.JobID)
			if jobID == "" {
				jobID = jobs.NewID()
			}
			rec := idempotencyRecord{
				Key: key, Digest: digest, JobID: jobID,
				CreatedAt: now, ExpiresAt: now.Add(idempotencyTTL),
			}
			if serr := saveReservationPlaceholder(store, *req, jobID, key, now); serr != nil {
				return nil, serr
			}
			if werr := createIdempotencyRecord(path, rec); werr != nil {
				_ = store.Delete(jobID)
				if errors.Is(werr, os.ErrExist) {
					time.Sleep(25 * time.Millisecond)
					continue
				}
				return nil, werr
			}
			req.JobID = jobID
			return &IdempotencyReservation{Key: key, Digest: digest, JobID: jobID}, nil
		}
		if err != nil {
			return nil, err
		}
		if len(bytes.TrimSpace(data)) == 0 {
			time.Sleep(25 * time.Millisecond)
			continue
		}
		var rec idempotencyRecord
		if err := json.Unmarshal(data, &rec); err != nil || rec.JobID == "" || rec.Digest == "" {
			// Another process may be mid-write; give it a moment before
			// treating the file as corrupt.
			time.Sleep(25 * time.Millisecond)
			continue
		}
		if !now.Before(rec.ExpiresAt) {
			_ = os.Remove(path)
			continue
		}
		if rec.Digest != digest {
			return nil, fmt.Errorf("%w — key %q is bound to job %s; reuse the original request or choose a new key", ErrIdempotencyConflict, key, rec.JobID)
		}
		job, jerr := store.Load(rec.JobID)
		if jerr != nil {
			// Reservations write their job record before the ledger entry, so
			// a missing job means the record is stale.
			_ = os.Remove(path)
			continue
		}
		if job.Status == jobs.StatusFailed || job.Status == jobs.StatusCanceled || job.Status == jobs.StatusInterrupted {
			jobID := strings.TrimSpace(req.JobID)
			if jobID == "" {
				jobID = jobs.NewID()
			}
			fresh := idempotencyRecord{
				Key: key, Digest: digest, JobID: jobID,
				CreatedAt: now, ExpiresAt: now.Add(idempotencyTTL),
			}
			if serr := saveReservationPlaceholder(store, *req, jobID, key, now); serr != nil {
				return nil, serr
			}
			if werr := replaceIdempotencyRecord(path, fresh); werr != nil {
				_ = store.Delete(jobID)
				return nil, werr
			}
			req.JobID = jobID
			return &IdempotencyReservation{Key: key, Digest: digest, JobID: jobID}, nil
		}
		return &IdempotencyReservation{
			Key: key, Digest: digest, JobID: rec.JobID, Replayed: true, Job: &job,
		}, nil
	}
	return nil, fmt.Errorf("idempotency key %q is being recorded concurrently; retry the request", key)
}

// saveReservationPlaceholder writes the running placeholder job before the
// ledger entry becomes visible, so a concurrent caller that sees the ledger
// entry always finds a job record to replay or wait on.
func saveReservationPlaceholder(store *jobs.Store, req Request, jobID, key string, now time.Time) error {
	job := jobs.Job{
		ID: jobID, Kind: "generate", Capability: string(req.Capability), Status: jobs.StatusRunning,
		Provider: req.ProviderID, Model: req.Model, PromptChars: len([]rune(req.Prompt)),
		CreatedAt: now, UpdatedAt: now, Stage: "starting", IdempotencyKey: key,
	}
	return store.Save(job)
}

func createIdempotencyRecord(path string, rec idempotencyRecord) error {
	payload, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, werr := f.Write(payload)
	cerr := f.Close()
	if werr != nil {
		_ = os.Remove(path)
		return werr
	}
	if cerr != nil {
		_ = os.Remove(path)
		return cerr
	}
	return nil
}

func replaceIdempotencyRecord(path string, rec idempotencyRecord) error {
	payload, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".idem-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	_, werr := tmp.Write(payload)
	cerr := tmp.Close()
	if werr != nil {
		_ = os.Remove(tmpName)
		return werr
	}
	if cerr != nil {
		_ = os.Remove(tmpName)
		return cerr
	}
	if err := os.Rename(tmpName, path); err != nil {
		// Windows rename over an existing file can fail transiently; fall
		// back to remove+rename.
		_ = os.Remove(path)
		if err2 := os.Rename(tmpName, path); err2 != nil {
			_ = os.Remove(tmpName)
			return err2
		}
	}
	return nil
}

// pruneExpiredIdempotency removes ledger files whose expiry has passed. It is
// best-effort: failures never block a reservation.
func pruneExpiredIdempotency(dir string, now time.Time) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		full := filepath.Join(dir, e.Name())
		data, rerr := os.ReadFile(full)
		if rerr != nil {
			continue
		}
		var rec idempotencyRecord
		if uerr := json.Unmarshal(data, &rec); uerr != nil || rec.ExpiresAt.IsZero() {
			// Only drop corrupt files that are clearly not mid-write.
			if info, ierr := e.Info(); ierr == nil && now.Sub(info.ModTime()) > time.Minute {
				_ = os.Remove(full)
			}
			continue
		}
		if !now.Before(rec.ExpiresAt) {
			_ = os.Remove(full)
		}
	}
}
