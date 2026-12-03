package controllers

import (
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"ehang.io/nps/lib/file"
)

func TestParseTunnelFileAuthRequest(t *testing.T) {
	current := &file.Tunnel{Mode: "file", FileAuth: "legacy:password"}
	tests := []struct {
		name      string
		values    url.Values
		wantValue string
		wantErr   bool
	}{
		{name: "omitted keeps value", values: url.Values{}, wantValue: "legacy:password"},
		{name: "blank keeps value", values: url.Values{"file_auth": {""}}, wantValue: "legacy:password"},
		{name: "new value replaces value", values: url.Values{"file_auth": {"next:secret"}}, wantValue: "next:secret"},
		{name: "multiple accounts", values: url.Values{"file_auth": {"a:1\r\nb:2"}}, wantValue: "a:1\nb:2"},
		{name: "clear removes value", values: url.Values{"clear_file_auth": {"1"}, "file_auth": {"next:secret"}}, wantValue: ""},
		{name: "invalid value rejected", values: url.Values{"file_auth": {"missing-password"}}, wantErr: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest("POST", "/index/edit", strings.NewReader(test.values.Encode()))
			request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			value, err := parseTunnelFileAuthRequest(request, current)
			if (err != nil) != test.wantErr {
				t.Fatalf("error = %v, wantErr %v", err, test.wantErr)
			}
			if err != nil {
				return
			}
			if value != test.wantValue {
				t.Fatalf("value = %q, want %q", value, test.wantValue)
			}
		})
	}
}

func TestFileTunnelTargetUsesClientKey(t *testing.T) {
	client := &file.Client{Id: 7, VerifyKey: "vkey-abc"}
	target, err := fileTunnelTarget(client, "/srv/share", "/files/")
	if err != nil {
		t.Fatalf("fileTunnelTarget returned error: %v", err)
	}
	key, valid := file.ParseFileAccessTarget(target)
	if !valid {
		t.Fatalf("target %q is not a valid file channel URI", target)
	}
	if key != file.FileAccessKey("vkey-abc", "/srv/share", "/files/") {
		t.Fatalf("target key does not match the client directory key")
	}

	// A different directory or client must produce a different key so two
	// published directories never share one channel.
	other, err := fileTunnelTarget(client, "/srv/other", "/files/")
	if err != nil {
		t.Fatalf("fileTunnelTarget returned error: %v", err)
	}
	if other == target {
		t.Fatal("different directories produced the same file channel key")
	}
	if _, err := fileTunnelTarget(nil, "/srv/share", "/files/"); err == nil {
		t.Fatal("fileTunnelTarget accepted a nil client")
	}
}

func TestParseTunnelFilePermissions(t *testing.T) {
	current := &file.Tunnel{
		Mode:           "file",
		FilePermRead:   true,
		FilePermUpload: true,
	}
	tests := []struct {
		name          string
		values        url.Values
		useCurrent    bool
		wantSubmitted bool
		want          file.FilePermissions
		wantErr       bool
	}{
		{
			name:       "omitted keeps current",
			values:     url.Values{},
			useCurrent: true,
			want:       file.FilePermissions{Read: true, Upload: true},
		},
		{
			name:   "omitted defaults to read",
			values: url.Values{},
			want:   file.FilePermissions{Read: true},
		},
		{
			name:          "checked boxes",
			values:        url.Values{"file_perms_submitted": {"1"}, "file_perm_delete": {"1"}, "file_perm_modify": {"1"}},
			wantSubmitted: true,
			want:          file.FilePermissions{Delete: true, Modify: true},
		},
		{
			name:          "all unchecked rejected",
			values:        url.Values{"file_perms_submitted": {"1"}},
			wantSubmitted: true,
			wantErr:       true,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var currentTunnel *file.Tunnel
			if test.useCurrent {
				currentTunnel = current
			}
			request := httptest.NewRequest("POST", "/index/edit", strings.NewReader(test.values.Encode()))
			request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			perm, submitted, err := parseTunnelFilePermissions(request, currentTunnel)
			if (err != nil) != test.wantErr {
				t.Fatalf("error = %v, wantErr %v", err, test.wantErr)
			}
			if err != nil {
				return
			}
			if submitted != test.wantSubmitted {
				t.Fatalf("submitted = %v, want %v", submitted, test.wantSubmitted)
			}
			if perm != test.want {
				t.Fatalf("permissions = %+v, want %+v", perm, test.want)
			}
		})
	}
}

func TestFileTunnelTemplatesExposeAuthField(t *testing.T) {
	for _, path := range []string{"../views/index/add.html", "../views/index/edit.html"} {
		content := readTemplateForTest(t, path)
		for _, marker := range []string{
			`name="file_auth"`,
			`data-tunnel-field="file_auth"`,
			`data-tunnel-field="file_perms"`,
			`name="file_perms_submitted"`,
			`name="file_perm_read"`,
			`name="file_perm_upload"`,
			`name="file_perm_delete"`,
			`name="file_perm_modify"`,
		} {
			if !strings.Contains(content, marker) {
				t.Fatalf("%s misses %q", path, marker)
			}
		}
		if strings.Contains(content, `{{.t.FileAuth}}`) {
			t.Fatalf("%s must never render the stored file access password", path)
		}
	}
}
