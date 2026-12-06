// Package audit provides a small, local operation-audit journal for the
// management plane. It is deliberately independent from the runtime traffic
// logger: audit records describe control-plane actions and never contain
// credentials or proxied request/response bodies.
package audit

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"ehang.io/nps/lib/common"
	"ehang.io/nps/lib/jsonlog"
)

const (
	ResultSuccess = "success"
	ResultFailure = "failure"
	defaultLimit  = 100
	maxLimit      = 500
)

// Event is the persisted, non-sensitive description of one management-plane
// operation. OwnerUserID is used to enforce normal-user visibility; zero means
// the resource is global or currently unassigned.
type Event struct {
	ID           string            `json:"id"`
	Time         time.Time         `json:"time"`
	ActorType    string            `json:"actor_type"`
	ActorID      int               `json:"actor_id,omitempty"`
	ActorName    string            `json:"actor_name,omitempty"`
	SourceIP     string            `json:"source_ip,omitempty"`
	RemoteAddr   string            `json:"remote_addr,omitempty"`
	IPSource     string            `json:"ip_source,omitempty"`
	RequestID    string            `json:"request_id,omitempty"`
	UserAgent    string            `json:"user_agent,omitempty"`
	AuthMethod   string            `json:"auth_method,omitempty"`
	Stage        string            `json:"stage,omitempty"`
	ErrorCode    string            `json:"error_code,omitempty"`
	Method       string            `json:"method,omitempty"`
	Path         string            `json:"path,omitempty"`
	Action       string            `json:"action"`
	ResourceType string            `json:"resource_type,omitempty"`
	ResourceID   int               `json:"resource_id,omitempty"`
	OwnerUserID  int               `json:"owner_user_id,omitempty"`
	Result       string            `json:"result"`
	Error        string            `json:"error,omitempty"`
	Details      map[string]string `json:"details,omitempty"`
}

// Filter controls an audit query. OwnerUserID is enforced by the controller,
// while the package also applies it so callers cannot accidentally widen a
// scoped query after authorization has been decided.
type Filter struct {
	Offset       int
	Limit        int
	Search       string
	Action       string
	ResourceType string
	Result       string
	OwnerUserID  *int
	// RecentLimit bounds the physical read window before any filters. Zero
	// preserves full-history API queries; the Web panel supplies 2000.
	RecentLimit int
}

// Page contains a newest-first page and the total number of matching records.
type Page struct {
	Events []*Event
	Total  int
}

var journal = struct {
	sync.RWMutex
	path string
}{}

var rotator = jsonlog.NewRotator(jsonlog.RotateConfig{})

// Configure changes the journal location. An empty path disables the separate
// audit journal. Relative paths are resolved against the NPS run directory,
// matching the behavior of the other local files.
func Configure(path string) {
	path = strings.TrimSpace(path)
	if path == "" {
		journal.Lock()
		journal.path = ""
		journal.Unlock()
		return
	} else if !filepath.IsAbs(path) {
		path = filepath.Join(common.GetRunPath(), path)
	}
	journal.Lock()
	journal.path = filepath.Clean(path)
	journal.Unlock()
}

// ConfigureRotation applies the shared log rotation limits to the audit
// journal. A zero config keeps the journal append-only.
func ConfigureRotation(cfg jsonlog.RotateConfig) {
	rotator.Configure(cfg)
}

// WaitArchives blocks until background archive compression and pruning finish.
func WaitArchives() {
	rotator.Wait()
}

// Path returns the current journal path. An empty result means the journal is
// disabled. It is mainly useful for diagnostics and tests; callers should not
// write the file directly.
func Path() string {
	journal.RLock()
	defer journal.RUnlock()
	return journal.path
}

// Append appends one record atomically with respect to other audit writers.
// Management operations call this after their state change; a journal error
// should be reported to the runtime log by the caller but must not interrupt
// an already completed tunnel or client operation.
func Append(event Event) error {
	if strings.TrimSpace(event.Action) == "" {
		return errors.New("audit action is required")
	}
	journal.RLock()
	path := journal.path
	journal.RUnlock()
	if path == "" {
		return nil
	}
	if event.Time.IsZero() {
		event.Time = time.Now().UTC()
	} else {
		event.Time = event.Time.UTC()
	}
	if event.ID == "" {
		event.ID = newID(event.Time)
	}
	if event.Result == "" {
		event.Result = ResultSuccess
	}
	// Keep the record compact and avoid accidental line breaks in the table.
	event.Error = strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(event.Error, "\r", " "), "\n", " "))

	payload, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("marshal audit event: %w", err)
	}

	journal.Lock()
	defer journal.Unlock()
	if journal.path == "" {
		return nil
	}
	if err := rotator.Append(journal.path, append(payload, '\n'), 0600); err != nil {
		return fmt.Errorf("write audit journal: %w", err)
	}
	return nil
}

// List reads the append-only journal and returns a bounded newest-first page.
// A malformed line is ignored so one interrupted write cannot hide all later
// audit records.
func List(filter Filter) (Page, error) {
	if filter.Offset < 0 {
		filter.Offset = 0
	}
	if filter.Limit <= 0 {
		filter.Limit = defaultLimit
	}
	if filter.Limit > maxLimit {
		filter.Limit = maxLimit
	}
	search := strings.ToLower(strings.TrimSpace(filter.Search))
	action := strings.TrimSpace(filter.Action)
	resourceType := strings.TrimSpace(filter.ResourceType)
	result := strings.TrimSpace(filter.Result)

	journal.RLock()
	path := journal.path
	journal.RUnlock()
	if path == "" {
		return Page{Events: []*Event{}, Total: 0}, nil
	}
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return Page{Events: []*Event{}, Total: 0}, nil
	}
	if err != nil {
		return Page{}, fmt.Errorf("open audit journal: %w", err)
	}
	defer file.Close()

	matched := make([]*Event, 0)
	scanner := bufio.NewScanner(file)
	if filter.RecentLimit > 0 {
		recent, err := jsonlog.ReadRecent(file, filter.RecentLimit)
		if err != nil {
			return Page{}, fmt.Errorf("read audit journal tail: %w", err)
		}
		scanner = bufio.NewScanner(bytes.NewReader(recent))
	}
	// Details are intentionally small, but permit a generous line size so a
	// future safe metadata field cannot make the entire journal unreadable.
	scanner.Buffer(make([]byte, 4096), 1024*1024)
	for scanner.Scan() {
		var event Event
		if json.Unmarshal(scanner.Bytes(), &event) != nil {
			continue
		}
		if filter.OwnerUserID != nil && event.OwnerUserID != *filter.OwnerUserID {
			continue
		}
		if action != "" && event.Action != action {
			continue
		}
		if resourceType != "" && event.ResourceType != resourceType {
			continue
		}
		if result != "" && event.Result != result {
			continue
		}
		if search != "" {
			details, _ := json.Marshal(event.Details)
			haystack := fmt.Sprintf("%s %s %s %d %d %d %s %s %s %s %s %s %s %s %s %s %s %s %s %s %s %s", event.ID,
				event.Action, ActionName(event.Action, false), event.ActorID, event.OwnerUserID, event.ResourceID,
				event.ResourceType, ResourceName(event.ResourceType, false), event.ActorName, event.ActorType,
				event.SourceIP, event.RemoteAddr, event.RequestID, event.UserAgent, event.Method, event.Path,
				event.AuthMethod, event.Stage, event.ErrorCode, event.Error, string(details), ActionName(event.Action, true))
			if !strings.Contains(strings.ToLower(haystack), search) {
				continue
			}
		}
		matched = append(matched, &event)
	}
	if err := scanner.Err(); err != nil {
		return Page{}, fmt.Errorf("read audit journal: %w", err)
	}
	sort.SliceStable(matched, func(i, j int) bool {
		if matched[i].Time.Equal(matched[j].Time) {
			return matched[i].ID > matched[j].ID
		}
		return matched[i].Time.After(matched[j].Time)
	})
	total := len(matched)
	if filter.Offset >= total {
		return Page{Events: []*Event{}, Total: total}, nil
	}
	end := filter.Offset + filter.Limit
	if end > total {
		end = total
	}
	return Page{Events: matched[filter.Offset:end], Total: total}, nil
}

// CleanupBefore atomically removes old records without blocking audit appends
// for the duration of the full-file scan. Authorization belongs to the caller.
func CleanupBefore(cutoff time.Time) (jsonlog.CleanupResult, error) {
	result, err := jsonlog.PruneBefore(Path(), cutoff, &journal)
	if err == nil && result.Removed > 0 {
		rotator.Reset()
	}
	return result, err
}

func newID(t time.Time) string {
	var random [8]byte
	if _, err := rand.Read(random[:]); err != nil {
		return fmt.Sprintf("%d", t.UnixNano())
	}
	return t.Format("20060102T150405.000000000Z") + "-" + hex.EncodeToString(random[:])
}
