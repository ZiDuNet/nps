package jsonlog

import (
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"sync"
	"time"
)

// RotateConfig bounds one append-only JSONL journal. MaxSizeBytes overrides
// MaxSizeMB and exists mainly so tests can exercise rotation without writing
// megabytes. A zero-sized limit disables that dimension.
type RotateConfig struct {
	MaxSizeMB    int64
	MaxSizeBytes int64
	MaxBackups   int
	MaxAgeDays   int
	Compress     bool
	RotateDaily  bool
}

func (c RotateConfig) maxBytes() int64 {
	if c.MaxSizeBytes > 0 {
		return c.MaxSizeBytes
	}
	if c.MaxSizeMB > 0 {
		return c.MaxSizeMB * 1024 * 1024
	}
	return 0
}

func (c RotateConfig) enabled() bool {
	return c.maxBytes() > 0 || c.MaxBackups > 0 || c.MaxAgeDays > 0 || c.RotateDaily
}

// rotatedJSONLName matches "connection.log.20260102-150405.000000123.000001"
// with or without the optional gzip suffix.
var rotatedJSONLName = regexp.MustCompile(`^(.+)\.[0-9]{8}-[0-9]{6}\.[0-9]{9}\.[0-9]{6}(\.gz)?$`)

// Rotator rotates and prunes one active JSONL file. Callers already serialize
// appends with their own writer lock; Rotator adds its own lock so a
// configuration change cannot race an in-flight rotation. Archive compression
// and pruning happen in the background so a large journal never blocks the
// forwarding path.
type Rotator struct {
	mu        sync.Mutex
	cfg       RotateConfig
	size      int64
	openedDay string
	lastPath  string
	sequence  uint64
	ready     bool

	archiveMu sync.Mutex
	archiveWG sync.WaitGroup
}

// NewRotator returns a rotator with the given limits. A zero configuration
// keeps the journal append-only, matching the historical behavior.
func NewRotator(cfg RotateConfig) *Rotator {
	return &Rotator{cfg: cfg}
}

// Configure replaces the limits. Switching to a different configuration makes
// the next append re-read the active file size.
func (r *Rotator) Configure(cfg RotateConfig) {
	r.mu.Lock()
	if r.cfg != cfg {
		r.cfg = cfg
		r.ready = false
	}
	r.mu.Unlock()
}

// Config returns the active limits.
func (r *Rotator) Config() RotateConfig {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.cfg
}

// Reset drops the cached size after an external rewrite such as a manual
// journal cleanup.
func (r *Rotator) Reset() {
	r.mu.Lock()
	r.ready = false
	r.mu.Unlock()
}

// Wait blocks until background archive compression and pruning finish. It is
// used by tests and orderly shutdown paths.
func (r *Rotator) Wait() {
	r.archiveWG.Wait()
}

// Append writes payload to path, rotating the active file first when the size
// or day limit is exceeded.
func (r *Rotator) Append(path string, payload []byte, perm os.FileMode) error {
	return r.appendAt(path, payload, perm, time.Now())
}

func (r *Rotator) appendAt(path string, payload []byte, perm os.FileMode, now time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	cfg := r.cfg
	if path == "" || len(payload) == 0 {
		return nil
	}
	if r.lastPath != path {
		r.ready = false
		r.lastPath = path
	}
	if !cfg.enabled() {
		_, err := appendJournalBytes(path, payload, perm)
		return err
	}
	if err := r.refreshLocked(path, now); err != nil {
		return err
	}
	day := now.Local().Format("2006-01-02")
	maxSize := cfg.maxBytes()
	rotate := maxSize > 0 && r.size > 0 && r.size+int64(len(payload)) > maxSize
	if cfg.RotateDaily && r.size > 0 && r.openedDay != "" && day != r.openedDay {
		rotate = true
	}
	if rotate {
		archive, err := r.rotateLocked(path, now)
		if err != nil {
			return err
		}
		r.size = 0
		rotateCfg := cfg
		r.archiveWG.Add(1)
		go r.maintain(archive, path, rotateCfg)
	}
	n, err := appendJournalBytes(path, payload, perm)
	r.size += int64(n)
	if r.openedDay == "" {
		r.openedDay = day
	}
	return err
}

func (r *Rotator) refreshLocked(path string, now time.Time) error {
	if r.ready {
		return nil
	}
	info, err := os.Stat(path)
	switch {
	case err == nil:
		r.size = info.Size()
		r.openedDay = info.ModTime().Local().Format("2006-01-02")
	case errors.Is(err, os.ErrNotExist):
		r.size = 0
		r.openedDay = now.Local().Format("2006-01-02")
	default:
		return fmt.Errorf("stat journal: %w", err)
	}
	r.ready = true
	return nil
}

func (r *Rotator) rotateLocked(path string, now time.Time) (string, error) {
	if info, err := os.Stat(path); errors.Is(err, os.ErrNotExist) || (err == nil && info.Size() == 0) {
		return "", nil
	}
	directory := filepath.Dir(path)
	for {
		r.sequence++
		archive := fmt.Sprintf("%s.%s.%09d.%06d", path, now.Local().Format("20060102-150405"), now.Nanosecond(), r.sequence)
		_, err := os.Lstat(archive)
		if err == nil {
			continue
		}
		if !errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("check journal archive path: %w", err)
		}
		if err := os.MkdirAll(directory, 0700); err != nil {
			return "", fmt.Errorf("create journal directory: %w", err)
		}
		if err := os.Rename(path, archive); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return "", nil
			}
			return "", fmt.Errorf("rotate journal: %w", err)
		}
		return archive, nil
	}
}

func (r *Rotator) maintain(archive, activePath string, cfg RotateConfig) {
	defer r.archiveWG.Done()
	r.archiveMu.Lock()
	defer r.archiveMu.Unlock()
	if archive != "" && cfg.Compress {
		if err := compressJournal(archive); err != nil {
			fmt.Fprintf(os.Stderr, "NPS journal archive compression failed for %q: %v\n", archive, err)
		}
	}
	if err := pruneJournalArchives(activePath, cfg, time.Now()); err != nil {
		fmt.Fprintf(os.Stderr, "NPS journal archive retention failed: %v\n", err)
	}
}

func appendJournalBytes(path string, payload []byte, perm os.FileMode) (int, error) {
	if perm == 0 {
		perm = 0600
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return 0, fmt.Errorf("create journal directory: %w", err)
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, perm)
	if err != nil {
		return 0, fmt.Errorf("open journal: %w", err)
	}
	defer file.Close()
	n, err := file.Write(payload)
	if err != nil {
		return n, fmt.Errorf("write journal: %w", err)
	}
	return n, nil
}

func compressJournal(path string) error {
	input, err := os.Open(path)
	if err != nil {
		return err
	}
	defer input.Close()
	info, err := input.Stat()
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".nps-journal-*.gz.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer func() { _ = os.Remove(tmpPath) }()
	if err := tmp.Chmod(info.Mode().Perm()); err != nil {
		_ = tmp.Close()
		return err
	}
	zipWriter := gzip.NewWriter(tmp)
	if _, err := io.Copy(zipWriter, input); err != nil {
		_ = zipWriter.Close()
		_ = tmp.Close()
		return err
	}
	if err := zipWriter.Close(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	compressedPath := path + ".gz"
	if err := os.Rename(tmpPath, compressedPath); err != nil {
		return err
	}
	if err := os.Remove(path); err != nil {
		_ = os.Remove(compressedPath)
		return err
	}
	return nil
}

func pruneJournalArchives(activePath string, cfg RotateConfig, now time.Time) error {
	if cfg.MaxAgeDays <= 0 && cfg.MaxBackups <= 0 {
		return nil
	}
	directory := filepath.Dir(activePath)
	baseName := filepath.Base(activePath)
	entries, err := os.ReadDir(directory)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	type archiveInfo struct {
		path    string
		modTime time.Time
	}
	archives := make([]archiveInfo, 0, len(entries))
	var cutoff time.Time
	if cfg.MaxAgeDays > 0 {
		cutoff = now.Add(-time.Duration(cfg.MaxAgeDays) * 24 * time.Hour)
	}
	for _, entry := range entries {
		if entry.IsDir() || entry.Type()&os.ModeSymlink != 0 {
			continue
		}
		match := rotatedJSONLName.FindStringSubmatch(entry.Name())
		if match == nil || match[1] != baseName {
			continue
		}
		path := filepath.Join(directory, entry.Name())
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			continue
		}
		if !cutoff.IsZero() && info.ModTime().Before(cutoff) {
			if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
			continue
		}
		archives = append(archives, archiveInfo{path: path, modTime: info.ModTime()})
	}
	sort.Slice(archives, func(i, j int) bool { return archives[i].modTime.After(archives[j].modTime) })
	if cfg.MaxBackups > 0 && len(archives) > cfg.MaxBackups {
		for _, archive := range archives[cfg.MaxBackups:] {
			if err := os.Remove(archive.path); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
	}
	return nil
}
