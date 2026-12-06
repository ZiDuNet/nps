package jsonlog

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func journalArchives(t *testing.T, dir, base string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	archives := make([]string, 0)
	for _, entry := range entries {
		match := rotatedJSONLName.FindStringSubmatch(entry.Name())
		if match != nil && match[1] == base {
			archives = append(archives, filepath.Join(dir, entry.Name()))
		}
	}
	return archives
}

func TestRotatorRotatesBySizeAndPrunesBackups(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "journal.log")
	now := time.Date(2026, 1, 1, 10, 0, 0, 0, time.Local)
	payload := bytes.Repeat([]byte("a"), 60)
	r := NewRotator(RotateConfig{MaxSizeBytes: 100, MaxBackups: 1})

	if err := r.appendAt(path, payload, 0600, now); err != nil {
		t.Fatal(err)
	}
	if err := r.appendAt(path, payload, 0600, now); err != nil {
		t.Fatal(err)
	}
	if got := len(journalArchives(t, dir, "journal.log")); got != 1 {
		t.Fatalf("archives after first rotation = %d, want 1", got)
	}
	if err := r.appendAt(path, payload, 0600, now); err != nil {
		t.Fatal(err)
	}
	r.Wait()
	archives := journalArchives(t, dir, "journal.log")
	if len(archives) != 1 {
		t.Fatalf("archives after pruning = %d, want 1", len(archives))
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() > 100 {
		t.Fatalf("active journal size = %d, want <= 100", info.Size())
	}
}

func TestRotatorRotatesDaily(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "journal.log")
	dayOne := time.Date(2026, 2, 1, 23, 0, 0, 0, time.Local)
	dayTwo := dayOne.Add(2 * time.Hour)
	r := NewRotator(RotateConfig{RotateDaily: true})

	if err := r.appendAt(path, []byte("one\n"), 0600, dayOne); err != nil {
		t.Fatal(err)
	}
	if err := r.appendAt(path, []byte("two\n"), 0600, dayTwo); err != nil {
		t.Fatal(err)
	}
	if got := len(journalArchives(t, dir, "journal.log")); got != 1 {
		t.Fatalf("archives after day change = %d, want 1", got)
	}
}

func TestRotatorCompressesAndPrunesArchives(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "journal.log")
	now := time.Date(2026, 3, 1, 10, 0, 0, 0, time.Local)
	payload := bytes.Repeat([]byte("b"), 60)
	r := NewRotator(RotateConfig{MaxSizeBytes: 100, MaxAgeDays: 1, Compress: true})

	if err := r.appendAt(path, payload, 0600, now); err != nil {
		t.Fatal(err)
	}
	if err := r.appendAt(path, payload, 0600, now); err != nil {
		t.Fatal(err)
	}
	r.Wait()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	gzipped := 0
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".gz") {
			gzipped++
		}
	}
	if gzipped != 1 {
		t.Fatalf("gzipped archives = %d, want 1", gzipped)
	}
}

func TestRotatorDisabledKeepsAppending(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "journal.log")
	now := time.Date(2026, 4, 1, 10, 0, 0, 0, time.Local)
	r := NewRotator(RotateConfig{})
	payload := bytes.Repeat([]byte("c"), 128)
	for i := 0; i < 5; i++ {
		if err := r.appendAt(path, payload, 0600, now); err != nil {
			t.Fatal(err)
		}
	}
	if got := len(journalArchives(t, dir, "journal.log")); got != 0 {
		t.Fatalf("archives with rotation disabled = %d, want 0", got)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() != int64(len(payload)*5) {
		t.Fatalf("active journal size = %d, want %d", info.Size(), len(payload)*5)
	}
}
