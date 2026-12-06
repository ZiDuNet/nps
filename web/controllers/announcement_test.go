package controllers

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"ehang.io/nps/lib/file"
)

func TestRenderAnnouncementMarkdown(t *testing.T) {
	rendered := string(renderAnnouncementMarkdown("# 标题\n\n- 一\n- 二"))
	for _, want := range []string{"<h1>标题</h1>", "<li>一</li>", "<li>二</li>"} {
		if !strings.Contains(rendered, want) {
			t.Fatalf("markdown output missing %q: %s", want, rendered)
		}
	}
	if got := string(renderAnnouncementMarkdown("   ")); got != "" {
		t.Fatalf("empty source must render empty, got %q", got)
	}
}

func TestRenderAnnouncementMarkdownStripsUnsafeContent(t *testing.T) {
	sources := []string{
		`<script>alert(1)</script>`,
		`<img src=x onerror="alert(1)">`,
		`[click](javascript:alert(1))`,
		`[click](JaVaScRiPt:alert(1))`,
		`[click](java	script:alert(1))`,
		"[click](java\nscript:alert(1))",
		`<javascript:alert(1)>`,
		`<VBScript:msgbox(1)>`,
		`![x](data:text/html;base64,PHNjcmlwdD4=)`,
	}
	for _, source := range sources {
		rendered := strings.ToLower(string(renderAnnouncementMarkdown(source)))
		for _, banned := range []string{
			"<script", "onerror",
			`href="javascript:`, `href='javascript:'`,
			`href="vbscript:`, `src="javascript:`, `src="data:`,
		} {
			if strings.Contains(rendered, banned) {
				t.Fatalf("unsafe content %q survived rendering %q: %s", banned, source, rendered)
			}
		}
	}
}

func TestRenderAnnouncementMarkdownKeepsSafeLinks(t *testing.T) {
	rendered := string(renderAnnouncementMarkdown("[文档](https://example.com/a?b=1&c=2)"))
	if !strings.Contains(rendered, `href="https://example.com/a?b=1&amp;c=2"`) {
		t.Fatalf("safe link was not rendered: %s", rendered)
	}
	rendered = string(renderAnnouncementMarkdown("![图](https://example.com/logo.png)"))
	if !strings.Contains(rendered, `<img src="https://example.com/logo.png"`) {
		t.Fatalf("safe image was not rendered: %s", rendered)
	}
}

func TestAnnouncementState(t *testing.T) {
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.Local)
	format := func(d time.Duration) string { return now.Add(d).Format("2006-01-02 15:04:05") }

	cases := []struct {
		name string
		item *file.Announcement
		want string
	}{
		{name: "nil", item: nil, want: "draft"},
		{name: "unpublished", item: &file.Announcement{}, want: "draft"},
		{name: "active", item: &file.Announcement{Published: true}, want: "active"},
		{name: "scheduled", item: &file.Announcement{Published: true, StartAt: format(time.Hour)}, want: "scheduled"},
		{name: "expired", item: &file.Announcement{Published: true, EndAt: format(-time.Hour)}, want: "expired"},
		{
			name: "inside window",
			item: &file.Announcement{Published: true, StartAt: format(-time.Hour), EndAt: format(time.Hour)},
			want: "active",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := announcementState(tc.item, now); got != tc.want {
				t.Fatalf("state = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestAnnouncementViewOfUsesRenderedMarkdown(t *testing.T) {
	view := announcementViewOf(&file.Announcement{
		Id:      3,
		TitleZH: "通知",
		TitleEN: "",
		BodyZH:  "**重要**",
		BodyEN:  "",
		Level:   file.AnnouncementLevelWarning,
		Mode:    file.AnnouncementModeModal,
		Pinned:  true,
	})
	if view.Id != 3 || view.TitleZH != "通知" || view.Level != file.AnnouncementLevelWarning || !view.Pinned {
		t.Fatalf("view fields not copied: %#v", view)
	}
	if !strings.Contains(string(view.BodyZH), "<strong>重要</strong>") {
		t.Fatalf("body not rendered: %q", view.BodyZH)
	}
	if empty := announcementViewOf(nil); empty.Id != 0 {
		t.Fatalf("nil announcement must yield zero view: %#v", empty)
	}
}

func TestAnnouncementFormPayload(t *testing.T) {
	empty := announcementFormPayload(nil)
	// The edit modal clears its target select from this field, so an absent
	// record must still marshal to [] rather than null.
	if targets, ok := empty["target_user_ids"].([]int); !ok || targets == nil || len(targets) != 0 {
		t.Fatalf("empty payload targets = %#v, want an empty slice", empty["target_user_ids"])
	}
	if empty["level"] != file.AnnouncementLevelInfo || empty["mode"] != file.AnnouncementModeModal {
		t.Fatalf("empty payload defaults = %#v", empty)
	}
	if empty["published"] != false || empty["include_admin"] != false || empty["pinned"] != false {
		t.Fatalf("empty payload flags = %#v", empty)
	}

	payload := announcementFormPayload(&file.Announcement{
		Id: 7, TitleZH: "维护", TitleEN: "Maintenance", BodyZH: "**今晚**", BodyEN: "Tonight",
		Level: file.AnnouncementLevelWarning, Mode: file.AnnouncementModeBanner,
		Pinned: true, Published: true, IncludeAdmin: true,
		StartAt: "2026-12-06 20:00:00", EndAt: "2026-12-06 22:00:00",
		TargetUserIds: []int{3, 5},
	})
	if payload["id"] != 7 || payload["title_zh"] != "维护" || payload["body_zh"] != "**今晚**" {
		t.Fatalf("payload text fields = %#v", payload)
	}
	if payload["level"] != file.AnnouncementLevelWarning || payload["mode"] != file.AnnouncementModeBanner {
		t.Fatalf("payload enum fields = %#v", payload)
	}
	if payload["pinned"] != true || payload["published"] != true || payload["include_admin"] != true {
		t.Fatalf("payload flags = %#v", payload)
	}
	targets := payload["target_user_ids"].([]int)
	if len(targets) != 2 || targets[0] != 3 || targets[1] != 5 {
		t.Fatalf("payload targets = %#v", payload["target_user_ids"])
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(encoded), `"target_user_ids":[3,5]`) {
		t.Fatalf("payload JSON = %s", encoded)
	}
}
