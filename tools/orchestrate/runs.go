package orchestrate

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/adarsh-kishore786/kintsugi/sim"
	"github.com/adarsh-kishore786/kintsugi/tools/attack"
	"github.com/adarsh-kishore786/kintsugi/tools/verify"
)

// StoredVerdict is the immutable verdict artifact written next to a trace.
type StoredVerdict struct {
	Pass      bool   `json:"pass"`
	Invariant string `json:"invariant,omitempty"`
	Op        int    `json:"op,omitempty"`
	TraceLine int    `json:"trace_line,omitempty"`
	Detail    string `json:"detail,omitempty"`
	Truncated bool   `json:"truncated"`
}

// StoredMeta is telemetry only; it is never identity-bearing.
type StoredMeta struct {
	WallTime string `json:"wall_time"`
	WallMs   int64  `json:"wall_ms"`
}

// RunRecord is one stored schedule run.
type RunRecord struct {
	ScheduleHash string
	StoreHash    string
	Trace        verify.Trace
	Verdict      verify.Verdict
	Truncated    bool
	WallTime     string
	WallMs       int64
}

// StoreHash is the deterministic content hash of the store/ Go sources.
// It keys runs/ so the same schedule against an evolved store gets a
// distinct, non-colliding artifact path.
func StoreHash(root string) (string, error) {
	storeDir := filepath.Join(root, "store")
	var files []string
	err := filepath.WalkDir(storeDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if d.IsDir() {
			return nil
		}
		if strings.HasSuffix(d.Name(), ".go") {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	sort.Strings(files)
	h := sha256.New()
	if len(files) == 0 {
		// Running from a directory without store/ sources (for example a
		// compiled-in test binary): use a stable marker.
		h.Write([]byte("compiled-in"))
	} else {
		for _, path := range files {
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return "", err
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				return "", err
			}
			h.Write([]byte(filepath.ToSlash(rel)))
			h.Write([]byte{0})
			h.Write(raw)
			h.Write([]byte{0})
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// RunDir returns the runs/<schedule-hash>/<store-hash> directory.
func RunDir(root, scheduleHash, storeHash string) string {
	return filepath.Join(root, "runs", scheduleHash, storeHash)
}

// RecordRun persists one run's trace + verdict create-only and telemetry
// meta. Identical repeated writes are idempotent; a differing trace or
// verdict is refused rather than silently replaced.
func RecordRun(root string, s sim.Schedule, res verify.RunResult, wallTime time.Time, wallMs int64) (string, error) {
	scheduleHash, err := attack.ContentHash(s)
	if err != nil {
		return "", err
	}
	storeHash, err := StoreHash(root)
	if err != nil {
		return "", err
	}
	dir := RunDir(root, scheduleHash, storeHash)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}

	traceData, err := res.Trace.JSONL()
	if err != nil {
		return "", err
	}
	if err := writeImmutable(filepath.Join(dir, "trace.jsonl"), traceData, false); err != nil {
		return "", err
	}

	verdictData, err := json.MarshalIndent(StoredVerdict{
		Pass:      res.Verdict.Pass,
		Invariant: res.Verdict.Invariant,
		Op:        res.Verdict.Op,
		TraceLine: res.Verdict.TraceLine,
		Detail:    res.Verdict.Detail,
		Truncated: res.Truncated,
	}, "", "  ")
	if err != nil {
		return "", err
	}
	verdictData = append(verdictData, '\n')
	if err := writeImmutable(filepath.Join(dir, "verdict.json"), verdictData, false); err != nil {
		return "", err
	}

	metaData, err := json.MarshalIndent(StoredMeta{
		WallTime: wallTime.UTC().Format(time.RFC3339),
		WallMs:   wallMs,
	}, "", "  ")
	if err != nil {
		return "", err
	}
	metaData = append(metaData, '\n')
	// Telemetry may differ between identical runs; keep the first record.
	if err := writeImmutable(filepath.Join(dir, "meta.json"), metaData, true); err != nil {
		return "", err
	}
	return dir, nil
}

// LoadRun reads the stored run for schedule s under the current store
// hash. The bool is false when no stored trace exists.
func LoadRun(root string, s sim.Schedule) (RunRecord, bool, error) {
	scheduleHash, err := attack.ContentHash(s)
	if err != nil {
		return RunRecord{}, false, err
	}
	storeHash, err := StoreHash(root)
	if err != nil {
		return RunRecord{}, false, err
	}
	dir := RunDir(root, scheduleHash, storeHash)
	tracePath := filepath.Join(dir, "trace.jsonl")
	if _, err := os.Stat(tracePath); err != nil {
		if os.IsNotExist(err) {
			return RunRecord{}, false, nil
		}
		return RunRecord{}, false, err
	}
	trace, err := verify.LoadTrace(tracePath)
	if err != nil {
		return RunRecord{}, false, err
	}

	rec := RunRecord{
		ScheduleHash: scheduleHash,
		StoreHash:    storeHash,
		Trace:        trace,
	}
	verdictPath := filepath.Join(dir, "verdict.json")
	if raw, err := os.ReadFile(verdictPath); err == nil {
		var sv StoredVerdict
		if err := json.Unmarshal(raw, &sv); err != nil {
			return RunRecord{}, false, fmt.Errorf("%s: %w", verdictPath, err)
		}
		rec.Verdict = verify.Verdict{
			Pass:      sv.Pass,
			Invariant: sv.Invariant,
			Op:        sv.Op,
			TraceLine: sv.TraceLine,
			Detail:    sv.Detail,
		}
		rec.Truncated = sv.Truncated
	} else if os.IsNotExist(err) {
		rec.Verdict = verify.Check(s, trace)
	} else {
		return RunRecord{}, false, err
	}

	if raw, err := os.ReadFile(filepath.Join(dir, "meta.json")); err == nil {
		var meta StoredMeta
		if err := json.Unmarshal(raw, &meta); err == nil {
			rec.WallTime = meta.WallTime
			rec.WallMs = meta.WallMs
		}
	}
	return rec, true, nil
}

func writeImmutable(path string, data []byte, allowExisting bool) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err == nil {
		if _, werr := f.Write(data); werr != nil {
			_ = f.Close()
			return werr
		}
		return f.Close()
	}
	if !os.IsExist(err) {
		return err
	}
	if allowExisting {
		return nil
	}
	existing, readErr := os.ReadFile(path)
	if readErr != nil {
		return readErr
	}
	if string(existing) == string(data) {
		return nil
	}
	return fmt.Errorf("refusing to overwrite existing file %s", path)
}
