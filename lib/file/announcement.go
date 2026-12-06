package file

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	AnnouncementModeModal  = "modal"
	AnnouncementModeBanner = "banner"

	AnnouncementLevelInfo        = "info"
	AnnouncementLevelWarning     = "warning"
	AnnouncementLevelMaintenance = "maintenance"

	announcementTimeLayout   = "2006-01-02 15:04:05"
	announcementMaxRecords   = 200
	announcementMaxTitleLen  = 200
	announcementMaxBodyBytes = 20000
)

// announcementMutationMu serializes acknowledgement writes with edits and
// deletes. Read receipts live inside the announcement record, so a concurrent
// delete must not resurrect a row from a stale snapshot.
var announcementMutationMu sync.Mutex

// AnnouncementPrincipalKey names the reader in the acknowledgement map. The
// prefixes keep the three login identities apart: an administrator console
// session has no user row, and a legacy client login has a client id rather
// than a user id.
func AnnouncementPrincipalKey(isAdmin bool, userID, clientID int) string {
	if isAdmin {
		return "a"
	}
	if userID > 0 {
		return fmt.Sprintf("u:%d", userID)
	}
	if clientID > 0 {
		return fmt.Sprintf("c:%d", clientID)
	}
	return ""
}

// announcementDraft copies only the editable fields out of a caller-owned
// value. Announcement embeds a mutex, so records are passed and stored by
// pointer and never copied.
func announcementDraft(src *Announcement) *Announcement {
	if src == nil {
		return &Announcement{}
	}
	return &Announcement{
		Id: src.Id, TitleZH: src.TitleZH, TitleEN: src.TitleEN,
		BodyZH: src.BodyZH, BodyEN: src.BodyEN,
		Level: src.Level, Mode: src.Mode, Pinned: src.Pinned, Published: src.Published,
		StartAt: src.StartAt, EndAt: src.EndAt,
		TargetUserIds: append([]int(nil), src.TargetUserIds...),
		IncludeAdmin:  src.IncludeAdmin,
	}
}

// NormalizeAnnouncement validates the editable fields and fills defaults in
// place. Callers work on a draft, so a rejected save never touches stored data.
func NormalizeAnnouncement(a *Announcement) error {
	if a == nil {
		return errors.New("公告记录无效")
	}
	a.TitleZH = strings.TrimSpace(a.TitleZH)
	a.TitleEN = strings.TrimSpace(a.TitleEN)
	a.BodyZH = strings.TrimSpace(a.BodyZH)
	a.BodyEN = strings.TrimSpace(a.BodyEN)
	if a.TitleZH == "" && a.TitleEN == "" {
		return errors.New("公告标题不能为空")
	}
	if a.BodyZH == "" && a.BodyEN == "" {
		return errors.New("公告正文不能为空")
	}
	if len([]rune(a.TitleZH)) > announcementMaxTitleLen || len([]rune(a.TitleEN)) > announcementMaxTitleLen {
		return fmt.Errorf("公告标题不能超过 %d 个字符", announcementMaxTitleLen)
	}
	if len(a.BodyZH) > announcementMaxBodyBytes || len(a.BodyEN) > announcementMaxBodyBytes {
		return fmt.Errorf("公告正文不能超过 %d 字节", announcementMaxBodyBytes)
	}
	switch a.Level {
	case AnnouncementLevelInfo, AnnouncementLevelWarning, AnnouncementLevelMaintenance:
	default:
		a.Level = AnnouncementLevelInfo
	}
	switch a.Mode {
	case AnnouncementModeModal, AnnouncementModeBanner:
	default:
		a.Mode = AnnouncementModeModal
	}
	startAt, err := normalizeAnnouncementTime(a.StartAt)
	if err != nil {
		return errors.New("开始时间无效，应为 YYYY-MM-DD HH:MM:SS")
	}
	endAt, err := normalizeAnnouncementTime(a.EndAt)
	if err != nil {
		return errors.New("结束时间无效，应为 YYYY-MM-DD HH:MM:SS")
	}
	if startAt != "" && endAt != "" && endAt <= startAt {
		return errors.New("结束时间必须晚于开始时间")
	}
	a.StartAt = startAt
	a.EndAt = endAt
	seen := make(map[int]struct{}, len(a.TargetUserIds))
	targets := make([]int, 0, len(a.TargetUserIds))
	for _, id := range a.TargetUserIds {
		if id <= 0 {
			return errors.New("公告目标用户无效")
		}
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		targets = append(targets, id)
	}
	sort.Ints(targets)
	a.TargetUserIds = targets
	if a.Acked == nil {
		a.Acked = make(map[string]int64)
	}
	return nil
}

func normalizeAnnouncementTime(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", nil
	}
	for _, layout := range []string{announcementTimeLayout, "2006-01-02T15:04", "2006-01-02 15:04"} {
		if parsed, err := time.ParseInLocation(layout, value, time.Local); err == nil {
			return parsed.Format(announcementTimeLayout), nil
		}
	}
	return "", errors.New("invalid announcement time")
}

func announcementActive(a *Announcement, now time.Time) bool {
	if a == nil || !a.Published {
		return false
	}
	if a.StartAt != "" {
		start, err := time.ParseInLocation(announcementTimeLayout, a.StartAt, time.Local)
		if err != nil || now.Before(start) {
			return false
		}
	}
	if a.EndAt != "" {
		end, err := time.ParseInLocation(announcementTimeLayout, a.EndAt, time.Local)
		if err != nil || now.After(end) {
			return false
		}
	}
	return true
}

func announcementTargetsUser(a *Announcement, userID int) bool {
	if len(a.TargetUserIds) == 0 {
		return true
	}
	if userID <= 0 {
		return false
	}
	for _, id := range a.TargetUserIds {
		if id == userID {
			return true
		}
	}
	return false
}

// copyAnnouncement returns an immutable snapshot for templates and callers.
// The stored record keeps its mutex and live acknowledgement map.
func copyAnnouncement(a *Announcement) *Announcement {
	if a == nil {
		return nil
	}
	a.RLock()
	defer a.RUnlock()
	clone := &Announcement{
		Id: a.Id, TitleZH: a.TitleZH, TitleEN: a.TitleEN,
		BodyZH: a.BodyZH, BodyEN: a.BodyEN,
		Level: a.Level, Mode: a.Mode, Pinned: a.Pinned, Published: a.Published,
		StartAt: a.StartAt, EndAt: a.EndAt,
		TargetUserIds: append([]int(nil), a.TargetUserIds...),
		IncludeAdmin:  a.IncludeAdmin,
		CreatedAt:     a.CreatedAt, UpdatedAt: a.UpdatedAt, CreatedBy: a.CreatedBy,
	}
	if len(a.Acked) > 0 {
		clone.Acked = make(map[string]int64, len(a.Acked))
		for key, value := range a.Acked {
			clone.Acked[key] = value
		}
	}
	return clone
}

// AnnouncementAckCount reports how many principals acknowledged the notice.
func AnnouncementAckCount(a *Announcement) int {
	if a == nil {
		return 0
	}
	a.RLock()
	defer a.RUnlock()
	return len(a.Acked)
}

func (s *DbUtils) GetAnnouncement(id int) (*Announcement, error) {
	value, ok := s.JsonDb.Announcements.Load(id)
	if !ok {
		return nil, errors.New("未找到公告")
	}
	item, valid := value.(*Announcement)
	if !valid || item == nil {
		return nil, errors.New("公告记录无效")
	}
	return item, nil
}

// ListAnnouncements returns immutable copies, pinned and newest first.
func (s *DbUtils) ListAnnouncements(publishedOnly bool) []*Announcement {
	list := make([]*Announcement, 0)
	s.JsonDb.Announcements.Range(func(_, value interface{}) bool {
		item, ok := value.(*Announcement)
		if !ok || item == nil {
			return true
		}
		clone := copyAnnouncement(item)
		if publishedOnly && !clone.Published {
			return true
		}
		list = append(list, clone)
		return true
	})
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].Pinned != list[j].Pinned {
			return list[i].Pinned
		}
		if list[i].StartAt != list[j].StartAt {
			return list[i].StartAt > list[j].StartAt
		}
		return list[i].Id > list[j].Id
	})
	return list
}

// PendingAnnouncements returns the notices this principal still has to read.
// Administrators only receive notices that opted in; ordinary and legacy
// client logins are filtered by the target user list.
func (s *DbUtils) PendingAnnouncements(isAdmin bool, userID, clientID int, now time.Time) []*Announcement {
	principal := AnnouncementPrincipalKey(isAdmin, userID, clientID)
	pending := make([]*Announcement, 0)
	if principal == "" {
		return pending
	}
	s.JsonDb.Announcements.Range(func(_, value interface{}) bool {
		item, ok := value.(*Announcement)
		if !ok || item == nil {
			return true
		}
		clone := copyAnnouncement(item)
		if _, acknowledged := clone.Acked[principal]; acknowledged {
			return true
		}
		if !announcementActive(clone, now) {
			return true
		}
		if isAdmin && !clone.IncludeAdmin {
			return true
		}
		if !isAdmin && !announcementTargetsUser(clone, userID) {
			return true
		}
		pending = append(pending, clone)
		return true
	})
	sort.SliceStable(pending, func(i, j int) bool {
		if pending[i].Pinned != pending[j].Pinned {
			return pending[i].Pinned
		}
		return pending[i].Id > pending[j].Id
	})
	return pending
}

// AnnouncementInboxItem pairs a notice with this principal's read state. The
// message center lists both unread notices and already-acknowledged history.
type AnnouncementInboxItem struct {
	Announcement *Announcement
	Acked        bool
	AckedAt      int64
}

// InboxAnnouncements returns the notices this principal can open from the
// message center: currently active notices plus everything they already
// acknowledged. Unread notices that expired (or were unpublished) drop out so
// the bell never points at a notice that can no longer be read; acknowledged
// ones stay as history until the administrator withdraws or deletes them.
func (s *DbUtils) InboxAnnouncements(isAdmin bool, userID, clientID int, now time.Time) []AnnouncementInboxItem {
	principal := AnnouncementPrincipalKey(isAdmin, userID, clientID)
	items := make([]AnnouncementInboxItem, 0)
	if principal == "" {
		return items
	}
	s.JsonDb.Announcements.Range(func(_, value interface{}) bool {
		item, ok := value.(*Announcement)
		if !ok || item == nil {
			return true
		}
		clone := copyAnnouncement(item)
		// Drafts and withdrawn notices never reach a reader, including history:
		// unpublishing is the administrator's way of retracting a message.
		if !clone.Published {
			return true
		}
		if isAdmin && !clone.IncludeAdmin {
			return true
		}
		if !isAdmin && !announcementTargetsUser(clone, userID) {
			return true
		}
		ackedAt, acked := clone.Acked[principal]
		if !acked && !announcementActive(clone, now) {
			return true
		}
		items = append(items, AnnouncementInboxItem{Announcement: clone, Acked: acked, AckedAt: ackedAt})
		return true
	})
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Announcement.Pinned != items[j].Announcement.Pinned {
			return items[i].Announcement.Pinned
		}
		return items[i].Announcement.Id > items[j].Announcement.Id
	})
	return items
}

// AnnouncementVisibleTo mirrors the inbox filter for a single record so
// /announcement/view cannot be used to read a targeted notice by guessing its
// id. It returns the snapshot plus this principal's read state.
func (s *DbUtils) AnnouncementVisibleTo(id int, isAdmin bool, userID, clientID int, now time.Time) (*Announcement, bool, int64) {
	principal := AnnouncementPrincipalKey(isAdmin, userID, clientID)
	if principal == "" || id <= 0 {
		return nil, false, 0
	}
	item, err := s.GetAnnouncement(id)
	if err != nil {
		return nil, false, 0
	}
	clone := copyAnnouncement(item)
	if !clone.Published {
		return nil, false, 0
	}
	if isAdmin && !clone.IncludeAdmin {
		return nil, false, 0
	}
	if !isAdmin && !announcementTargetsUser(clone, userID) {
		return nil, false, 0
	}
	ackedAt, acked := clone.Acked[principal]
	if !acked && !announcementActive(clone, now) {
		return nil, false, 0
	}
	return clone, acked, ackedAt
}

func (s *DbUtils) countAnnouncementsLocked() int {
	count := 0
	s.JsonDb.Announcements.Range(func(_, _ interface{}) bool {
		count++
		return true
	})
	return count
}

// NewAnnouncement stores a new notice. The caller-owned input is read once and
// never retained.
func (s *DbUtils) NewAnnouncement(input *Announcement, createdBy string) (*Announcement, error) {
	record := announcementDraft(input)
	if err := NormalizeAnnouncement(record); err != nil {
		return nil, err
	}
	announcementMutationMu.Lock()
	defer announcementMutationMu.Unlock()
	if s.countAnnouncementsLocked() >= announcementMaxRecords {
		return nil, fmt.Errorf("公告数量不能超过 %d 条", announcementMaxRecords)
	}
	record.Id = int(s.JsonDb.GetAnnouncementId())
	if record.Id <= 0 {
		return nil, errors.New("公告 ID 无效")
	}
	now := time.Now().Format(announcementTimeLayout)
	record.CreatedAt = now
	record.UpdatedAt = now
	record.CreatedBy = strings.TrimSpace(createdBy)
	s.JsonDb.Announcements.Store(record.Id, record)
	if err := s.JsonDb.StoreAnnouncementsToJsonFileErr(); err != nil {
		s.JsonDb.Announcements.Delete(record.Id)
		return nil, fmt.Errorf("保存公告失败: %w", err)
	}
	return copyAnnouncement(record), nil
}

func (s *DbUtils) SaveAnnouncement(id int, input *Announcement) (*Announcement, error) {
	record := announcementDraft(input)
	if err := NormalizeAnnouncement(record); err != nil {
		return nil, err
	}
	announcementMutationMu.Lock()
	defer announcementMutationMu.Unlock()
	stored, err := s.GetAnnouncement(id)
	if err != nil {
		return nil, err
	}
	previous := copyAnnouncement(stored)

	record.Id = id
	record.CreatedAt = previous.CreatedAt
	record.UpdatedAt = time.Now().Format(announcementTimeLayout)
	record.CreatedBy = previous.CreatedBy
	record.Acked = previous.Acked
	if record.Acked == nil {
		record.Acked = make(map[string]int64)
	}
	s.JsonDb.Announcements.Store(id, record)
	if err := s.JsonDb.StoreAnnouncementsToJsonFileErr(); err != nil {
		s.JsonDb.Announcements.Store(id, stored)
		return nil, fmt.Errorf("保存公告失败: %w", err)
	}
	return copyAnnouncement(record), nil
}

func (s *DbUtils) DeleteAnnouncement(id int) error {
	announcementMutationMu.Lock()
	defer announcementMutationMu.Unlock()
	value, loaded := s.JsonDb.Announcements.LoadAndDelete(id)
	if !loaded {
		return errors.New("未找到公告")
	}
	if err := s.JsonDb.StoreAnnouncementsToJsonFileErr(); err != nil {
		s.JsonDb.Announcements.Store(id, value)
		return fmt.Errorf("删除公告失败: %w", err)
	}
	return nil
}

// AckAnnouncement records one principal's read receipt. Re-acknowledging is
// idempotent: the stored timestamp is kept.
func (s *DbUtils) AckAnnouncement(id int, principal string) error {
	principal = strings.TrimSpace(principal)
	if principal == "" {
		return errors.New("无法识别当前登录身份")
	}
	announcementMutationMu.Lock()
	defer announcementMutationMu.Unlock()
	stored, err := s.GetAnnouncement(id)
	if err != nil {
		return err
	}
	stored.Lock()
	if stored.Acked == nil {
		stored.Acked = make(map[string]int64)
	}
	_, existed := stored.Acked[principal]
	if !existed {
		stored.Acked[principal] = time.Now().Unix()
	}
	stored.Unlock()
	if existed {
		return nil
	}
	if err := s.JsonDb.StoreAnnouncementsToJsonFileErr(); err != nil {
		stored.Lock()
		delete(stored.Acked, principal)
		stored.Unlock()
		return fmt.Errorf("保存已读状态失败: %w", err)
	}
	return nil
}

func loadAnnouncementsFromEntities(jsonDb *JsonDb, rows map[int]json.RawMessage) error {
	for _, id := range sortedEntityIDs(rows) {
		if id <= 0 {
			return fmt.Errorf("SQLite 公告 ID %d 无效", id)
		}
		item := new(Announcement)
		if err := json.Unmarshal(rows[id], item); err != nil || item == nil {
			return fmt.Errorf("SQLite 公告 %d 数据无效: %w", id, err)
		}
		if item.Id != 0 && item.Id != id {
			return fmt.Errorf("SQLite 公告键 %d 与记录 ID %d 不一致", id, item.Id)
		}
		item.Id = id
		if item.Acked == nil {
			item.Acked = make(map[string]int64)
		}
		jsonDb.Announcements.Store(id, item)
	}
	return nil
}
