package file

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ehang.io/nps/lib/store"
)

func newAnnouncementTestDb(t *testing.T) *DbUtils {
	t.Helper()
	return &DbUtils{JsonDb: NewJsonDb(t.TempDir())}
}

func newTestAnnouncement(t *testing.T, db *DbUtils, mutate func(*Announcement)) *Announcement {
	t.Helper()
	input := &Announcement{
		TitleZH:   "维护通知",
		BodyZH:    "今晚 23:00 起维护。",
		Level:     AnnouncementLevelInfo,
		Mode:      AnnouncementModeModal,
		Published: true,
	}
	if mutate != nil {
		mutate(input)
	}
	saved, err := db.NewAnnouncement(input, "admin")
	if err != nil {
		t.Fatal(err)
	}
	return saved
}

func TestNormalizeAnnouncement(t *testing.T) {
	cases := []struct {
		name    string
		input   func() *Announcement
		wantErr bool
	}{
		{
			name:  "defaults level and mode",
			input: func() *Announcement { return &Announcement{TitleZH: "  t  ", BodyZH: " b "} },
		},
		{
			name:    "empty title and body",
			input:   func() *Announcement { return &Announcement{TitleZH: "  ", BodyZH: " "} },
			wantErr: true,
		},
		{
			name:    "bad time format",
			input:   func() *Announcement { return &Announcement{TitleZH: "t", BodyZH: "b", StartAt: "明天"} },
			wantErr: true,
		},
		{
			name: "end before start",
			input: func() *Announcement {
				return &Announcement{TitleZH: "t", BodyZH: "b", StartAt: "2026-01-02 00:00:00", EndAt: "2026-01-01 00:00:00"}
			},
			wantErr: true,
		},
		{
			name:    "invalid target user",
			input:   func() *Announcement { return &Announcement{TitleZH: "t", BodyZH: "b", TargetUserIds: []int{3, 0}} },
			wantErr: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			item := tc.input()
			err := NormalizeAnnouncement(item)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got nil (item=%#v)", item)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if item.Level != AnnouncementLevelInfo || item.Mode != AnnouncementModeModal {
				t.Fatalf("defaults not applied: level=%q mode=%q", item.Level, item.Mode)
			}
			if item.TitleZH != "t" || item.BodyZH != "b" {
				t.Fatalf("fields not trimmed: %#v", item)
			}
			if item.Acked == nil {
				t.Fatal("ack map not initialized")
			}
		})
	}
}

func TestNormalizeAnnouncementDedupesAndSortsTargets(t *testing.T) {
	item := &Announcement{TitleZH: "t", BodyZH: "b", TargetUserIds: []int{9, 2, 9, 5}}
	if err := NormalizeAnnouncement(item); err != nil {
		t.Fatal(err)
	}
	want := []int{2, 5, 9}
	if len(item.TargetUserIds) != len(want) {
		t.Fatalf("targets = %v, want %v", item.TargetUserIds, want)
	}
	for i, id := range want {
		if item.TargetUserIds[i] != id {
			t.Fatalf("targets = %v, want %v", item.TargetUserIds, want)
		}
	}
}

func TestAnnouncementPrincipalKey(t *testing.T) {
	cases := []struct {
		admin  bool
		user   int
		client int
		want   string
	}{
		{admin: true, user: 7, client: 7, want: "a"},
		{user: 7, client: 3, want: "u:7"},
		{client: 3, want: "c:3"},
		{want: ""},
	}
	for _, tc := range cases {
		if got := AnnouncementPrincipalKey(tc.admin, tc.user, tc.client); got != tc.want {
			t.Fatalf("principal(admin=%v,user=%d,client=%d) = %q, want %q", tc.admin, tc.user, tc.client, got, tc.want)
		}
	}
}

func TestPendingAnnouncementsFilters(t *testing.T) {
	db := newAnnouncementTestDb(t)
	now := time.Now()
	past := now.Add(-time.Hour).Format(announcementTimeLayout)
	future := now.Add(time.Hour).Format(announcementTimeLayout)

	draft := newTestAnnouncement(t, db, func(a *Announcement) { a.Published = false })
	expired := newTestAnnouncement(t, db, func(a *Announcement) { a.EndAt = past })
	scheduled := newTestAnnouncement(t, db, func(a *Announcement) { a.StartAt = future })
	// IncludeAdmin means "administrators also receive it"; it does not narrow
	// the audience, so an untargeted notice still reaches every user.
	adminOptIn := newTestAnnouncement(t, db, func(a *Announcement) { a.IncludeAdmin = true })
	forUser := newTestAnnouncement(t, db, func(a *Announcement) { a.TargetUserIds = []int{5} })

	adminPending := db.PendingAnnouncements(true, 0, 0, now)
	ids := map[int]bool{}
	for _, item := range adminPending {
		ids[item.Id] = true
	}
	if ids[draft.Id] || ids[expired.Id] || ids[scheduled.Id] {
		t.Fatalf("inactive notices leaked into admin pending: %v", ids)
	}
	if !ids[adminOptIn.Id] {
		t.Fatal("admin opted-in notice missing from admin pending")
	}
	if ids[forUser.Id] {
		t.Fatal("user-targeted notice must not reach the admin")
	}

	userPending := db.PendingAnnouncements(false, 5, 0, now)
	userIDs := map[int]bool{}
	for _, item := range userPending {
		userIDs[item.Id] = true
	}
	if !userIDs[forUser.Id] || !userIDs[adminOptIn.Id] {
		t.Fatalf("untargeted and targeted notices must both reach user 5: %v", userIDs)
	}

	otherPending := db.PendingAnnouncements(false, 6, 0, now)
	for _, item := range otherPending {
		if item.Id == forUser.Id {
			t.Fatal("notice targeted at user 5 leaked to user 6")
		}
	}
}

func TestAckAnnouncementIsIdempotent(t *testing.T) {
	db := newAnnouncementTestDb(t)
	item := newTestAnnouncement(t, db, nil)
	now := time.Now()

	pending := db.PendingAnnouncements(false, 5, 0, now)
	if len(pending) != 1 || pending[0].Id != item.Id {
		t.Fatalf("expected the notice to be pending, got %#v", pending)
	}
	if err := db.AckAnnouncement(item.Id, "u:5"); err != nil {
		t.Fatal(err)
	}
	if pending := db.PendingAnnouncements(false, 5, 0, now); len(pending) != 0 {
		t.Fatalf("acknowledged notice still pending: %#v", pending)
	}
	// Other principals are unaffected.
	if pending := db.PendingAnnouncements(false, 6, 0, now); len(pending) != 1 {
		t.Fatalf("ack of user 5 hid the notice from user 6: %#v", pending)
	}
	// Re-ack keeps the first timestamp.
	stored, err := db.GetAnnouncement(item.Id)
	if err != nil {
		t.Fatal(err)
	}
	first := stored.Acked["u:5"]
	if first <= 0 {
		t.Fatalf("ack timestamp not recorded: %v", stored.Acked)
	}
	time.Sleep(1100 * time.Millisecond)
	if err := db.AckAnnouncement(item.Id, "u:5"); err != nil {
		t.Fatal(err)
	}
	if second := stored.Acked["u:5"]; second != first {
		t.Fatalf("re-ack changed timestamp: %d -> %d", first, second)
	}
	if got := AnnouncementAckCount(stored); got != 1 {
		t.Fatalf("ack count = %d, want 1", got)
	}
	if err := db.AckAnnouncement(item.Id, " "); err == nil {
		t.Fatal("empty principal must be rejected")
	}
}

func TestInboxAnnouncementsKeepsReadHistory(t *testing.T) {
	db := newAnnouncementTestDb(t)
	now := time.Now()
	past := now.Add(-time.Hour).Format(announcementTimeLayout)

	active := newTestAnnouncement(t, db, nil)
	expired := newTestAnnouncement(t, db, func(a *Announcement) { a.EndAt = past })
	expiredRead := newTestAnnouncement(t, db, func(a *Announcement) { a.EndAt = past })
	withdrawn := newTestAnnouncement(t, db, func(a *Announcement) { a.Published = false })
	pinned := newTestAnnouncement(t, db, func(a *Announcement) { a.Pinned = true })
	forOther := newTestAnnouncement(t, db, func(a *Announcement) { a.TargetUserIds = []int{9} })

	for _, id := range []int{expiredRead.Id, withdrawn.Id} {
		if err := db.AckAnnouncement(id, "u:5"); err != nil {
			t.Fatal(err)
		}
	}

	items := db.InboxAnnouncements(false, 5, 0, now)
	state := map[int]AnnouncementInboxItem{}
	for _, item := range items {
		state[item.Announcement.Id] = item
	}
	if _, ok := state[expired.Id]; ok {
		t.Fatal("unread expired notice must not stay in the inbox")
	}
	if _, ok := state[withdrawn.Id]; ok {
		t.Fatal("withdrawn notice must disappear from history too")
	}
	if _, ok := state[forOther.Id]; ok {
		t.Fatal("notice targeted at another user leaked into the inbox")
	}
	if item, ok := state[expiredRead.Id]; !ok || !item.Acked || item.AckedAt <= 0 {
		t.Fatalf("acknowledged expired notice should remain as history: %#v", item)
	}
	if item, ok := state[active.Id]; !ok || item.Acked {
		t.Fatalf("active unread notice missing: %#v", item)
	}
	if len(items) == 0 || items[0].Announcement.Id != pinned.Id {
		t.Fatalf("pinned notice must sort first, got %#v", items)
	}
}

func TestAnnouncementVisibleToEnforcesTargeting(t *testing.T) {
	db := newAnnouncementTestDb(t)
	now := time.Now()
	past := now.Add(-time.Hour).Format(announcementTimeLayout)

	targeted := newTestAnnouncement(t, db, func(a *Announcement) { a.TargetUserIds = []int{5} })
	expired := newTestAnnouncement(t, db, func(a *Announcement) { a.EndAt = past })
	draft := newTestAnnouncement(t, db, func(a *Announcement) { a.Published = false })

	if item, _, _ := db.AnnouncementVisibleTo(targeted.Id, false, 5, 0, now); item == nil {
		t.Fatal("targeted user should be able to open the notice")
	}
	if item, _, _ := db.AnnouncementVisibleTo(targeted.Id, false, 6, 0, now); item != nil {
		t.Fatal("guessing an id must not bypass targeting")
	}
	if item, _, _ := db.AnnouncementVisibleTo(expired.Id, false, 5, 0, now); item != nil {
		t.Fatal("expired unread notice must not be readable")
	}
	if item, _, _ := db.AnnouncementVisibleTo(draft.Id, true, 0, 0, now); item != nil {
		t.Fatal("draft notice must not be readable")
	}
	if err := db.AckAnnouncement(expired.Id, "u:5"); err != nil {
		t.Fatal(err)
	}
	if item, acked, _ := db.AnnouncementVisibleTo(expired.Id, false, 5, 0, now); item == nil || !acked {
		t.Fatal("acknowledged notice should stay readable as history")
	}
}

func TestSaveAnnouncementKeepsReceiptsAndOwner(t *testing.T) {
	db := newAnnouncementTestDb(t)
	item := newTestAnnouncement(t, db, nil)
	if err := db.AckAnnouncement(item.Id, "u:5"); err != nil {
		t.Fatal(err)
	}
	updated, err := db.SaveAnnouncement(item.Id, &Announcement{
		TitleZH: "改过的标题", BodyZH: "改过的正文",
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.TitleZH != "改过的标题" {
		t.Fatalf("title not updated: %q", updated.TitleZH)
	}
	if updated.CreatedBy != "admin" || updated.CreatedAt != item.CreatedAt {
		t.Fatalf("edit must keep provenance: %#v", updated)
	}
	stored, err := db.GetAnnouncement(item.Id)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := stored.Acked["u:5"]; !ok {
		t.Fatal("edit dropped read receipts")
	}
}

func TestDeleteAnnouncement(t *testing.T) {
	db := newAnnouncementTestDb(t)
	item := newTestAnnouncement(t, db, nil)
	if err := db.DeleteAnnouncement(item.Id); err != nil {
		t.Fatal(err)
	}
	if _, err := db.GetAnnouncement(item.Id); err == nil {
		t.Fatal("deleted announcement still resolves")
	}
	if err := db.DeleteAnnouncement(item.Id); err == nil {
		t.Fatal("deleting twice must report a missing record")
	}
}

func TestAnnouncementSQLiteRoundTrip(t *testing.T) {
	runPath := t.TempDir()
	database, err := store.Open(filepath.Join(runPath, "conf", "nps.db"))
	if err != nil {
		t.Fatal(err)
	}
	db := &DbUtils{JsonDb: NewJsonDb(runPath)}
	db.JsonDb.SetSQLite(database)

	item := newTestAnnouncement(t, db, func(a *Announcement) {
		a.TitleEN = "Maintenance"
		a.BodyEN = "Tonight."
		a.TargetUserIds = []int{5}
	})
	if err := db.AckAnnouncement(item.Id, "u:5"); err != nil {
		t.Fatal(err)
	}
	if err := database.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := store.Open(filepath.Join(runPath, "conf", "nps.db"))
	if err != nil {
		t.Fatal(err)
	}
	reloaded := &DbUtils{JsonDb: NewJsonDb(runPath)}
	if err := loadStorageFromSQLite(reloaded, reopened); err != nil {
		t.Fatal(err)
	}
	got, err := reloaded.GetAnnouncement(item.Id)
	if err != nil {
		t.Fatal(err)
	}
	if got.TitleEN != "Maintenance" || len(got.TargetUserIds) != 1 || got.TargetUserIds[0] != 5 {
		t.Fatalf("record did not survive SQLite reload: %#v", got)
	}
	if _, ok := got.Acked["u:5"]; !ok {
		t.Fatal("read receipt did not survive SQLite reload")
	}
	if reloaded.JsonDb.AnnouncementIncreaseId < int32(item.Id) {
		t.Fatalf("announcement id high water not restored: %d < %d", reloaded.JsonDb.AnnouncementIncreaseId, item.Id)
	}

	// The JSON rollback export must carry notices too, otherwise an operator
	// rolling back to a pre-SQLite build silently loses every published
	// announcement and its read receipts.
	if err := reopened.Close(); err != nil {
		t.Fatal(err)
	}
	exportDir := filepath.Join(runPath, "export")
	if err := ExportSQLiteToJSON(runPath, exportDir); err != nil {
		t.Fatal(err)
	}
	exported, err := os.ReadFile(filepath.Join(exportDir, "conf", "announcements.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(exported), "Maintenance") || !strings.Contains(string(exported), "u:5") {
		t.Fatalf("exported announcements lost content or receipts: %s", exported)
	}
}
