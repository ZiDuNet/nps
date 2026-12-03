package controllers

import (
	"errors"
	"os"

	"ehang.io/nps/web/audit"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/astaxie/beego"
	beecontext "github.com/astaxie/beego/context"
)

func TestRememberLoginTokenRoundTrip(t *testing.T) {
	key := []byte("0123456789abcdef0123456789abcdef")
	now := time.Unix(1_800_000_000, 0)
	claims := rememberLoginClaims{
		Principal: sessionPrincipalUser,
		UserID:    7,
		Username:  "alice",
	}
	claims.Fingerprint = rememberLoginFingerprint(key, claims, "secret")

	token, err := encodeRememberLoginToken(key, claims, now)
	if err != nil {
		t.Fatalf("encode token: %v", err)
	}
	decoded, err := decodeRememberLoginToken(key, token, now.Add(time.Hour))
	if err != nil {
		t.Fatalf("decode token: %v", err)
	}
	if decoded.UserID != claims.UserID || decoded.Username != claims.Username ||
		decoded.ExpiresAt != now.Add(rememberLoginDuration).Unix() {
		t.Fatalf("decoded token = %#v", decoded)
	}
	if _, err := decodeRememberLoginToken(key, token, now.Add(rememberLoginDuration)); err == nil {
		t.Fatal("expired token was accepted")
	}
	if _, err := decodeRememberLoginToken([]byte("another-key-that-is-not-the-same"), token, now); err == nil {
		t.Fatal("token signed with another key was accepted")
	}
	tampered := token[:len(token)-1] + "A"
	if tampered == token {
		tampered = token[:len(token)-1] + "B"
	}
	if _, err := decodeRememberLoginToken(key, tampered, now); err == nil {
		t.Fatal("tampered token was accepted")
	}
}

func TestRememberLoginFingerprintBindsCredential(t *testing.T) {
	key := []byte("0123456789abcdef0123456789abcdef")
	claims := rememberLoginClaims{Principal: "admin", Username: "root"}
	first := rememberLoginFingerprint(key, claims, "password-a")
	second := rememberLoginFingerprint(key, claims, "password-b")
	if first == second {
		t.Fatal("credential fingerprint did not change with the password")
	}
	claims.Fingerprint = first
	if rememberLoginFingerprint(key, claims, "password-a") != first {
		t.Fatal("stable credential fingerprint changed unexpectedly")
	}
}

func TestRememberLoginCookieAttributesAndPath(t *testing.T) {
	previousBase := beego.AppConfig.String("web_base_url")
	previousSSL := beego.AppConfig.String("web_open_ssl")
	t.Cleanup(func() {
		_ = beego.AppConfig.Set("web_base_url", previousBase)
		_ = beego.AppConfig.Set("web_open_ssl", previousSSL)
	})
	_ = beego.AppConfig.Set("web_base_url", "/nps/")
	_ = beego.AppConfig.Set("web_open_ssl", "false")

	request := httptest.NewRequest(http.MethodGet, "http://example.test/nps/login/index", nil)
	request.Header.Set("X-Forwarded-Proto", "https")
	cookie := rememberLoginCookie(request, "token", time.Unix(1_800_000_000, 0))
	if cookie.Path != "/nps" || !cookie.HttpOnly || !cookie.Secure ||
		cookie.SameSite != http.SameSiteLaxMode || cookie.MaxAge != int(rememberLoginDuration.Seconds()) {
		t.Fatalf("remember cookie attributes = %#v", cookie)
	}
}

func TestRememberLoginCookiePathHandlesAbsoluteBaseURL(t *testing.T) {
	previousBase := beego.AppConfig.String("web_base_url")
	t.Cleanup(func() { _ = beego.AppConfig.Set("web_base_url", previousBase) })

	cases := []struct {
		base    string
		request string
		want    string
	}{
		// Absolute URLs used to become "/https://panel.example.com", a path no
		// browser request can ever match, silently disabling remember-me.
		{"https://panel.example.com", "http://panel.example.com/index/index", "/"},
		{"https://panel.example.com/", "http://panel.example.com/index/index", "/"},
		{"https://panel.example.com/nps", "http://panel.example.com/nps/index/index", "/nps"},
		{"", "http://panel.example.com/index/index", "/"},
		{"/nps", "http://panel.example.com/nps/login/index", "/nps"},
		// A prefix that does not cover the current request would make the
		// browser drop the cookie, so fall back to the whole host.
		{"/nps", "http://panel.example.com/index/index", "/"},
	}
	for _, tc := range cases {
		_ = beego.AppConfig.Set("web_base_url", tc.base)
		request := httptest.NewRequest(http.MethodGet, tc.request, nil)
		if got := rememberLoginCookiePath(request); got != tc.want {
			t.Fatalf("web_base_url=%q request=%q path=%q, want %q", tc.base, tc.request, got, tc.want)
		}
	}
}

func TestWebSessionRegistryResolvesConfiguredPathLazily(t *testing.T) {
	resolved := ""
	registry := newWebSessionRegistry(func() string { return resolved })
	if registry.path != "" {
		t.Fatal("registry resolved its path before the configuration was ready")
	}
	resolved = filepath.Join(t.TempDir(), "web_sessions.json")
	now := time.Unix(1_800_000_000, 0)
	if err := registry.Register(webSessionDeviceRecord{
		ID: "device-lazy", Principal: "admin", CreatedAt: now.Unix(), LastSeenAt: now.Unix(),
		ExpiresAt: now.Add(time.Hour).Unix(),
	}); err != nil {
		t.Fatalf("register device: %v", err)
	}
	if _, err := os.Stat(resolved); err != nil {
		t.Fatalf("registry did not use the late-resolved path: %v", err)
	}
}

func TestRememberLoginRegistryFailureKeepsCookie(t *testing.T) {
	previousAudit := beego.AppConfig.String("audit_log_path")
	previousKeyPath := beego.AppConfig.String("instance_key_file")
	t.Cleanup(func() {
		_ = beego.AppConfig.Set("audit_log_path", previousAudit)
		_ = beego.AppConfig.Set("instance_key_file", previousKeyPath)
		audit.Configure("")
	})
	_ = beego.AppConfig.Set("audit_log_path", filepath.Join(t.TempDir(), "audit.log"))
	_ = beego.AppConfig.Set("instance_key_file", filepath.Join(t.TempDir(), "instance.key"))

	previousRegistry := rememberLoginDevices
	// A directory cannot be read as a JSON registry, which simulates a
	// transient or misconfigured store rather than a forged token.
	rememberLoginDevices = newWebSessionRegistry(func() string { return t.TempDir() })
	t.Cleanup(func() { rememberLoginDevices = previousRegistry })

	key, err := rememberLoginKey()
	if err != nil {
		t.Fatalf("load remember login key: %v", err)
	}
	now := time.Unix(1_800_000_000, 0)
	claims := rememberLoginClaims{Principal: sessionPrincipalUser, Username: "root", DeviceID: "device-a"}
	claims.Fingerprint = rememberLoginFingerprint(key, claims, "password\x00")
	token, err := encodeRememberLoginToken(key, claims, now)
	if err != nil {
		t.Fatalf("encode token: %v", err)
	}

	request := httptest.NewRequest(http.MethodGet, "http://example.test/index/index", nil)
	request.AddCookie(&http.Cookie{Name: rememberLoginCookieName, Value: token})
	recorder := httptest.NewRecorder()
	ctx := beecontext.NewContext()
	ctx.Reset(recorder, request)
	controller := &beego.Controller{CruSession: &clientPermissionSession{values: map[interface{}]interface{}{}}}

	restored, err := restoreRememberLogin(controller, ctx, now.Add(time.Minute))
	if restored || !errors.Is(err, errRememberLoginUnavailable) {
		t.Fatalf("restore with unavailable registry = %v, %v", restored, err)
	}
	for _, cookie := range recorder.Result().Cookies() {
		if cookie.Name == rememberLoginCookieName && cookie.MaxAge < 0 {
			t.Fatal("an unavailable registry deleted the remember-me cookie")
		}
	}
}

func TestRestoreRememberLoginCreatesAuthenticatedSession(t *testing.T) {
	previousAudit := beego.AppConfig.String("audit_log_path")
	_ = beego.AppConfig.Set("audit_log_path", filepath.Join(t.TempDir(), "audit.log"))
	t.Cleanup(func() { _ = beego.AppConfig.Set("audit_log_path", previousAudit); audit.Configure("") })
	previousKeyPath := beego.AppConfig.String("instance_key_file")
	previousUsername := beego.AppConfig.String("web_username")
	previousPassword := beego.AppConfig.String("web_password")
	previousTOTP := beego.AppConfig.String("totp_secret")
	t.Cleanup(func() {
		_ = beego.AppConfig.Set("instance_key_file", previousKeyPath)
		_ = beego.AppConfig.Set("web_username", previousUsername)
		_ = beego.AppConfig.Set("web_password", previousPassword)
		_ = beego.AppConfig.Set("totp_secret", previousTOTP)
	})
	_ = beego.AppConfig.Set("instance_key_file", filepath.Join(t.TempDir(), "instance.key"))
	_ = beego.AppConfig.Set("web_username", "root")
	_ = beego.AppConfig.Set("web_password", "password")
	_ = beego.AppConfig.Set("totp_secret", "")

	key, err := rememberLoginKey()
	if err != nil {
		t.Fatalf("load remember login key: %v", err)
	}
	now := time.Unix(1_800_000_000, 0)
	claims := rememberLoginClaims{Principal: sessionPrincipalUser, Username: "root"}
	claims.Fingerprint = rememberLoginFingerprint(key, claims, "password\x00")
	token, err := encodeRememberLoginToken(key, claims, now)
	if err != nil {
		t.Fatalf("encode token: %v", err)
	}

	request := httptest.NewRequest(http.MethodGet, "http://example.test/index/index", nil)
	request.AddCookie(&http.Cookie{Name: rememberLoginCookieName, Value: token})
	recorder := httptest.NewRecorder()
	ctx := beecontext.NewContext()
	ctx.Reset(recorder, request)
	store := &clientPermissionSession{values: map[interface{}]interface{}{"stale": true}}
	controller := &beego.Controller{CruSession: store}

	restored, err := restoreRememberLogin(controller, ctx, now.Add(time.Minute))
	if err != nil || !restored {
		t.Fatalf("restore remember login = %v, %v", restored, err)
	}
	if !sessionBool(store.Get("auth")) || !sessionBool(store.Get("isAdmin")) || store.Get("stale") != nil {
		t.Fatalf("restored session values = %#v", store.values)
	}
	page, err := audit.List(audit.Filter{})
	if err != nil || page.Total != 1 || page.Events[0].Action != "auth.remember.restore" || page.Events[0].ActorName != "root" || page.Events[0].ActorType != "admin" {
		t.Fatalf("remember restore audit: %+v %v", page, err)
	}
	if _, err := restoreRememberLogin(controller, ctx, now.Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	page, _ = audit.List(audit.Filter{})
	if page.Total != 1 {
		t.Fatal("an already authenticated session generated another restore event")
	}
}
