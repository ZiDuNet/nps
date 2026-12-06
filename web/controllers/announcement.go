package controllers

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"html/template"
	"sort"
	"strconv"
	"strings"
	"time"

	"ehang.io/nps/lib/file"
	"github.com/astaxie/beego"
)

// newAnnouncementEpoch returns the per-login marker that lets the console hide
// a closed-but-unread notice for the rest of this sign-in. It is written into
// the session at login time, where the cookie provider can still serialize it.
func newAnnouncementEpoch() string {
	buf := make([]byte, 9)
	if _, err := rand.Read(buf); err == nil {
		return base64.RawURLEncoding.EncodeToString(buf)
	}
	return strconv.FormatInt(time.Now().UnixNano(), 36)
}

// AnnouncementController manages administrator notices and serves the read
// receipts of signed-in users. The list, editor and mutations are
// administrator-only; Pending and Ack are available to every authenticated
// principal (administrator, dashboard user, or legacy client login).
type AnnouncementController struct {
	BaseController
}

// announcementView is the immutable payload handed to templates. Bodies are
// pre-rendered markdown; both languages are shipped and the client picks one
// with the same preference the rest of the console uses.
type announcementView struct {
	Id        int
	TitleZH   string
	TitleEN   string
	BodyZH    template.HTML
	BodyEN    template.HTML
	Level     string
	Mode      string
	Pinned    bool
	Published bool
	StartAt   string
	EndAt     string
	CreatedAt string
	UpdatedAt string
	CreatedBy string
}

func announcementViewOf(item *file.Announcement) announcementView {
	if item == nil {
		return announcementView{}
	}
	return announcementView{
		Id: item.Id, TitleZH: item.TitleZH, TitleEN: item.TitleEN,
		BodyZH: renderAnnouncementMarkdown(item.BodyZH), BodyEN: renderAnnouncementMarkdown(item.BodyEN),
		Level: item.Level, Mode: item.Mode, Pinned: item.Pinned, Published: item.Published,
		StartAt: item.StartAt, EndAt: item.EndAt,
		CreatedAt: item.CreatedAt, UpdatedAt: item.UpdatedAt, CreatedBy: item.CreatedBy,
	}
}

// announcementPrincipal resolves the reader identity and the user scope used
// for targeting. A legacy client login belongs to its owning user for target
// matching, but its read receipt is recorded against the client id.
func (s *BaseController) announcementPrincipal() (isAdmin bool, userID, clientID int) {
	isAdmin = s.IsAdmin()
	if s.userAPIAuthorized {
		return false, s.apiUserID, 0
	}
	userID, _ = sessionInt(s.GetSession("userId"))
	clientID, _ = sessionInt(s.GetSession("clientId"))
	if !isAdmin && userID == 0 && clientID > 0 {
		if client, err := file.GetDb().GetClient(clientID); err == nil && client != nil {
			client.RLock()
			userID = client.UserId
			client.RUnlock()
		}
	}
	return isAdmin, userID, clientID
}

func (s *BaseController) pendingAnnouncementViews() ([]announcementView, string) {
	isAdmin, userID, clientID := s.announcementPrincipal()
	principal := file.AnnouncementPrincipalKey(isAdmin, userID, clientID)
	if principal == "" {
		return nil, ""
	}
	items := file.GetDb().PendingAnnouncements(isAdmin, userID, clientID, time.Now())
	views := make([]announcementView, 0, len(items))
	for _, item := range items {
		views = append(views, announcementViewOf(item))
	}
	return views, principal
}

// announcementInboxView is the message-center payload. It deliberately omits
// the bodies: the panel lists titles only, and the body is fetched when the
// reader opens one notice.
type announcementInboxView struct {
	Id        int
	TitleZH   string
	TitleEN   string
	Level     string
	Mode      string
	Pinned    bool
	Acked     bool
	StartAt   string
	CreatedAt string
}

// announcementInboxViews returns the notices the bell should list for the
// current principal plus the unread count rendered in the badge.
func (s *BaseController) announcementInboxViews() ([]announcementInboxView, int) {
	isAdmin, userID, clientID := s.announcementPrincipal()
	principal := file.AnnouncementPrincipalKey(isAdmin, userID, clientID)
	if principal == "" {
		return nil, 0
	}
	items := file.GetDb().InboxAnnouncements(isAdmin, userID, clientID, time.Now())
	views := make([]announcementInboxView, 0, len(items))
	unread := 0
	for _, item := range items {
		if item.Announcement == nil {
			continue
		}
		if !item.Acked {
			unread++
		}
		views = append(views, announcementInboxView{
			Id: item.Announcement.Id, TitleZH: item.Announcement.TitleZH, TitleEN: item.Announcement.TitleEN,
			Level: item.Announcement.Level, Mode: item.Announcement.Mode, Pinned: item.Announcement.Pinned,
			Acked: item.Acked, StartAt: item.Announcement.StartAt, CreatedAt: item.Announcement.CreatedAt,
		})
	}
	return views, unread
}

// announcementEpoch identifies the current login so "closed but not read"
// notices can reappear after the next sign-in without relying on a cookie.
func (s *BaseController) announcementEpoch() string {
	if value, ok := s.GetSession("announcementEpoch").(string); ok && value != "" {
		return value
	}
	value := strconv.FormatInt(time.Now().UnixNano(), 36)
	s.SetSession("announcementEpoch", value)
	return value
}

func (s *AnnouncementController) List() {
	if !s.RequireAdmin() {
		return
	}
	s.prepareFormData(0, false)
	s.display("announcement/list")
}

// prepareFormData supplies what the list page needs to render its create/edit
// modal: the selectable users and, for the compatibility edit URL, the record
// the modal should open with.
func (s *AnnouncementController) prepareFormData(id int, openNew bool) {
	s.Data["menu"] = "announcement"
	s.SetInfo("announcement")
	s.Data["announcement_users"] = announcementTargetUsers()
	s.Data["announcement_edit_id"] = id
	s.Data["announcement_open_new"] = openNew
}

// Rows is the server-side data source for the announcement table.
func (s *AnnouncementController) Rows() {
	if !s.RequireAdmin() || !s.RequirePost() {
		return
	}
	search := strings.ToLower(strings.TrimSpace(s.GetString("search")))
	state := strings.TrimSpace(s.GetString("state"))
	items := file.GetDb().ListAnnouncements(false)
	now := time.Now()
	rows := make([]map[string]interface{}, 0, len(items))
	for _, item := range items {
		itemState := announcementState(item, now)
		if state != "" && state != itemState {
			continue
		}
		titleZH := strings.TrimSpace(item.TitleZH)
		if titleZH == "" {
			titleZH = item.TitleEN
		}
		if search != "" && !strings.Contains(strings.ToLower(titleZH), search) &&
			!strings.Contains(strings.ToLower(item.TitleEN), search) {
			continue
		}
		rows = append(rows, map[string]interface{}{
			"id": item.Id, "title_zh": item.TitleZH, "title_en": item.TitleEN,
			"level": item.Level, "mode": item.Mode, "pinned": item.Pinned,
			"state": itemState, "published": item.Published,
			"start_at": item.StartAt, "end_at": item.EndAt,
			"ack_count":    file.AnnouncementAckCount(item),
			"target_count": len(item.TargetUserIds),
			"created_at":   item.CreatedAt, "updated_at": item.UpdatedAt, "created_by": item.CreatedBy,
		})
	}
	start, limit := s.GetAjaxParams()
	if start < 0 {
		start = 0
	}
	if limit <= 0 {
		limit = 20
	}
	total := len(rows)
	if start >= total {
		rows = []map[string]interface{}{}
	} else {
		end := start + limit
		if end > total {
			end = total
		}
		rows = rows[start:end]
	}
	s.Data["json"] = map[string]interface{}{"status": 1, "rows": rows, "total": total}
	s.ServeJSON()
	s.StopRun()
}

func announcementState(item *file.Announcement, now time.Time) string {
	if item == nil || !item.Published {
		return "draft"
	}
	if item.StartAt != "" {
		if start, err := time.ParseInLocation("2006-01-02 15:04:05", item.StartAt, time.Local); err == nil && now.Before(start) {
			return "scheduled"
		}
	}
	if item.EndAt != "" {
		if end, err := time.ParseInLocation("2006-01-02 15:04:05", item.EndAt, time.Local); err == nil && now.After(end) {
			return "expired"
		}
	}
	return "active"
}

func (s *AnnouncementController) Edit() {
	if !s.RequireAdmin() {
		return
	}
	// The form now lives in a modal on the list page. Keeping this path
	// renders the same page with the modal already open, so bookmarks from the
	// previous standalone editor keep working.
	id := s.GetIntNoErr("id")
	s.prepareFormData(id, id == 0)
	s.display("announcement/list")
}

// Record feeds the edit modal. The list page no longer has a dedicated editor
// route to pre-render, so the form is filled from this snapshot.
func (s *AnnouncementController) Record() {
	if !s.RequireAdmin() {
		return
	}
	id := s.GetIntNoErr("id")
	if id <= 0 {
		s.AjaxErr("公告参数无效")
		return
	}
	stored, err := file.GetDb().GetAnnouncement(id)
	if err != nil {
		s.AjaxErr(err.Error())
		return
	}
	s.Data["json"] = s.withRequestMeta(map[string]interface{}{
		"status": 1,
		"data":   announcementFormPayload(copyAnnouncementForForm(stored)),
	})
	s.ServeJSON()
}

// announcementFormPayload shapes a record for the modal's JavaScript. User ids
// are always an array so the select can be cleared without special cases.
func announcementFormPayload(item *file.Announcement) map[string]interface{} {
	targets := make([]int, 0)
	if item != nil {
		targets = append(targets, item.TargetUserIds...)
	}
	payload := map[string]interface{}{
		"id": 0, "title_zh": "", "title_en": "", "body_zh": "", "body_en": "",
		"level": file.AnnouncementLevelInfo, "mode": file.AnnouncementModeModal,
		"pinned": false, "published": false, "include_admin": false,
		"start_at": "", "end_at": "", "target_user_ids": targets,
	}
	if item == nil {
		return payload
	}
	payload["id"] = item.Id
	payload["title_zh"] = item.TitleZH
	payload["title_en"] = item.TitleEN
	payload["body_zh"] = item.BodyZH
	payload["body_en"] = item.BodyEN
	payload["level"] = item.Level
	payload["mode"] = item.Mode
	payload["pinned"] = item.Pinned
	payload["published"] = item.Published
	payload["include_admin"] = item.IncludeAdmin
	payload["start_at"] = item.StartAt
	payload["end_at"] = item.EndAt
	return payload
}

// copyAnnouncementForForm snapshots an editable record for the template.
func copyAnnouncementForForm(stored *file.Announcement) *file.Announcement {
	if stored == nil {
		return &file.Announcement{}
	}
	stored.RLock()
	defer stored.RUnlock()
	return &file.Announcement{
		Id: stored.Id, TitleZH: stored.TitleZH, TitleEN: stored.TitleEN,
		BodyZH: stored.BodyZH, BodyEN: stored.BodyEN,
		Level: stored.Level, Mode: stored.Mode, Pinned: stored.Pinned, Published: stored.Published,
		StartAt: stored.StartAt, EndAt: stored.EndAt,
		TargetUserIds: append([]int(nil), stored.TargetUserIds...),
		IncludeAdmin:  stored.IncludeAdmin,
		CreatedAt:     stored.CreatedAt, UpdatedAt: stored.UpdatedAt, CreatedBy: stored.CreatedBy,
	}
}

type announcementTargetUser struct {
	Id     int
	Name   string
	Remark string
	Status bool
}

func announcementTargetUsers() []announcementTargetUser {
	// GetUserList treats a zero length as "no rows", so ask for the same
	// generous window the other owner-picker callers use.
	list, _ := file.GetDb().GetUserList(0, 10000, "")
	users := make([]announcementTargetUser, 0, len(list))
	for _, user := range list {
		user.RLock()
		users = append(users, announcementTargetUser{
			Id: user.Id, Name: user.UserName, Remark: user.Remark, Status: user.Status,
		})
		user.RUnlock()
	}
	sort.SliceStable(users, func(i, j int) bool { return users[i].Name < users[j].Name })
	return users
}

func (s *AnnouncementController) formRecord() (*file.Announcement, error) {
	targets := make([]int, 0)
	for _, raw := range strings.Split(s.GetString("target_user_ids"), ",") {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		id, err := strconv.Atoi(raw)
		if err != nil {
			return nil, fmt.Errorf("目标用户参数无效")
		}
		targets = append(targets, id)
	}
	return &file.Announcement{
		TitleZH:       s.GetString("title_zh"),
		TitleEN:       s.GetString("title_en"),
		BodyZH:        s.GetString("body_zh"),
		BodyEN:        s.GetString("body_en"),
		Level:         s.GetString("level"),
		Mode:          s.GetString("mode"),
		Pinned:        s.GetString("pinned") == "1",
		Published:     s.GetString("published") == "1",
		StartAt:       s.GetString("start_at"),
		EndAt:         s.GetString("end_at"),
		TargetUserIds: targets,
		IncludeAdmin:  s.GetString("include_admin") == "1",
	}, nil
}

func (s *AnnouncementController) Save() {
	if !s.RequireAdmin() || !s.RequirePost() {
		return
	}
	record, err := s.formRecord()
	if err != nil {
		s.AjaxErr(err.Error())
		return
	}
	id := s.GetIntNoErr("id")
	var saved *file.Announcement
	action := "announcement.create"
	if id > 0 {
		saved, err = file.GetDb().SaveAnnouncement(id, record)
		action = "announcement.update"
	} else {
		saved, err = file.GetDb().NewAnnouncement(record, s.adminName())
	}
	if err != nil {
		s.AjaxErr(err.Error())
		return
	}
	s.auditMutation(action, "announcement", saved.Id, 0, "", nil, map[string]string{
		"mode": saved.Mode, "level": saved.Level, "published": strconv.FormatBool(saved.Published),
	})
	s.Data["json"] = s.withRequestMeta(map[string]interface{}{
		"status": 1, "msg": "公告已保存", "id": saved.Id,
	})
	s.ServeJSON()
}

// Publish toggles the published flag without touching the notice content.
func (s *AnnouncementController) Publish() {
	if !s.RequireAdmin() || !s.RequirePost() {
		return
	}
	id := s.GetIntNoErr("id")
	stored, err := file.GetDb().GetAnnouncement(id)
	if err != nil {
		s.AjaxErr(err.Error())
		return
	}
	draft := copyAnnouncementForForm(stored)
	published := s.GetString("published") == "1"
	draft.Published = published
	if _, err := file.GetDb().SaveAnnouncement(id, draft); err != nil {
		s.AjaxErr(err.Error())
		return
	}
	action := "announcement.unpublish"
	message := "公告已下线"
	if published {
		action = "announcement.publish"
		message = "公告已发布"
	}
	s.auditMutation(action, "announcement", id, 0, "", nil, nil)
	s.Data["json"] = s.withRequestMeta(map[string]interface{}{"status": 1, "msg": message})
	s.ServeJSON()
}

func (s *AnnouncementController) Delete() {
	if !s.RequireAdmin() || !s.RequirePost() {
		return
	}
	id := s.GetIntNoErr("id")
	if err := file.GetDb().DeleteAnnouncement(id); err != nil {
		s.AjaxErr(err.Error())
		return
	}
	s.auditMutation("announcement.delete", "announcement", id, 0, "", nil, nil)
	s.Data["json"] = s.withRequestMeta(map[string]interface{}{"status": 1, "msg": "公告已删除"})
	s.ServeJSON()
}

// Preview renders the markdown that the notice will show. It is administrator
// only and never persists anything.
func (s *AnnouncementController) Preview() {
	if !s.RequireAdmin() || !s.RequirePost() {
		return
	}
	s.Data["json"] = s.withRequestMeta(map[string]interface{}{
		"status":  1,
		"html_zh": string(renderAnnouncementMarkdown(s.GetString("body_zh"))),
		"html_en": string(renderAnnouncementMarkdown(s.GetString("body_en"))),
	})
	s.ServeJSON()
}

// Pending returns the notices this principal still has to read. The console
// embeds the same data server-side; the JSON form keeps programmatic clients
// and tests on the identical filter.
func (s *AnnouncementController) Pending() {
	views, _ := s.pendingAnnouncementViews()
	s.Data["json"] = s.withRequestMeta(map[string]interface{}{"status": 1, "data": views})
	s.ServeJSON()
}

// Inbox is the JSON form of the message-center list. The console renders the
// same data server-side, so this endpoint mainly serves refresh and tests.
func (s *AnnouncementController) Inbox() {
	views, unread := s.announcementInboxViews()
	s.Data["json"] = s.withRequestMeta(map[string]interface{}{
		"status": 1, "data": views, "unread": unread,
	})
	s.ServeJSON()
}

// View returns one notice's rendered body for the reader. It enforces the same
// targeting and expiry rules as the inbox, so guessing an id cannot leak a
// notice addressed to someone else.
func (s *AnnouncementController) View() {
	if !s.RequirePost() {
		return
	}
	id := s.GetIntNoErr("id")
	if id <= 0 {
		s.AjaxErr("公告参数无效")
		return
	}
	isAdmin, userID, clientID := s.announcementPrincipal()
	item, acked, _ := file.GetDb().AnnouncementVisibleTo(id, isAdmin, userID, clientID, time.Now())
	if item == nil {
		s.AjaxErr("公告不存在或已下线")
		return
	}
	view := announcementViewOf(item)
	s.Data["json"] = s.withRequestMeta(map[string]interface{}{
		"status": 1,
		"data": map[string]interface{}{
			"id": view.Id, "title_zh": view.TitleZH, "title_en": view.TitleEN,
			"body_zh": string(view.BodyZH), "body_en": string(view.BodyEN),
			"level": view.Level, "mode": view.Mode, "pinned": view.Pinned,
			"acked": acked,
		},
	})
	s.ServeJSON()
}

// Ack records the current principal's read receipt for one notice.
func (s *AnnouncementController) Ack() {
	if !s.RequirePost() {
		return
	}
	id := s.GetIntNoErr("id")
	if id <= 0 {
		s.AjaxErr("公告参数无效")
		return
	}
	isAdmin, userID, clientID := s.announcementPrincipal()
	principal := file.AnnouncementPrincipalKey(isAdmin, userID, clientID)
	if principal == "" {
		s.AjaxErr("无法识别当前登录身份")
		return
	}
	if err := file.GetDb().AckAnnouncement(id, principal); err != nil {
		s.AjaxErr(err.Error())
		return
	}
	s.Data["json"] = s.withRequestMeta(map[string]interface{}{"status": 1, "msg": "已标记为已阅读"})
	s.ServeJSON()
}

func (s *BaseController) adminName() string {
	if name := beego.AppConfig.String("web_username"); strings.TrimSpace(name) != "" && s.IsAdmin() {
		return strings.TrimSpace(name)
	}
	if name, ok := s.GetSession("username").(string); ok {
		return strings.TrimSpace(name)
	}
	if s.IsAdmin() {
		return "admin"
	}
	return ""
}
