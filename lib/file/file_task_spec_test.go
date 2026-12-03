package file

import "testing"

func TestFileTaskSpecSameRuntime(t *testing.T) {
	base := FileTaskSpec{Port: 9100, LocalPath: "/srv/share", StripPre: "/files/", Auth: "a:b"}
	same := base
	if !base.SameRuntime(&same) {
		t.Fatal("identical specs must not trigger a restart")
	}
	for name, mutate := range map[string]func(*FileTaskSpec){
		"port":   func(s *FileTaskSpec) { s.Port = 9101 },
		"path":   func(s *FileTaskSpec) { s.LocalPath = "/srv/other" },
		"strip":  func(s *FileTaskSpec) { s.StripPre = "/x/" },
		"auth":   func(s *FileTaskSpec) { s.Auth = "" },
		"upload": func(s *FileTaskSpec) { s.Upload = true },
		"delete": func(s *FileTaskSpec) { s.Delete = true },
		"modify": func(s *FileTaskSpec) { s.Modify = true },
	} {
		candidate := base
		mutate(&candidate)
		if base.SameRuntime(&candidate) {
			t.Fatalf("%s change must trigger a restart", name)
		}
	}
}

func TestFileTaskSpecNormalize(t *testing.T) {
	spec := FileTaskSpec{Port: 9100, LocalPath: "  /srv/share ", StripPre: " files ", Auth: " a:b "}
	if err := spec.Normalize(); err != nil {
		t.Fatalf("Normalize returned error: %v", err)
	}
	if spec.LocalPath != "/srv/share" || spec.StripPre != "files" || spec.Auth != "a:b" {
		t.Fatalf("unexpected normalized spec: %+v", spec)
	}
	if !spec.Read || spec.Upload || spec.Delete || spec.Modify {
		t.Fatalf("legacy spec must normalize to read-only: %+v", spec)
	}
	broken := FileTaskSpec{Port: 9100, LocalPath: "/srv", Auth: "no-colon"}
	if err := broken.Normalize(); err == nil {
		t.Fatal("Normalize accepted an invalid credential list")
	}
}

func TestFileTaskSpecPermissions(t *testing.T) {
	spec := FileTaskSpec{Read: true, Upload: true}
	perm := spec.Permissions()
	if !perm.Read || !perm.Upload || perm.Delete || perm.Modify {
		t.Fatalf("Permissions() = %+v", perm)
	}
	var empty FileTaskSpec
	if !empty.Permissions().Read {
		t.Fatal("empty spec must fall back to read-only")
	}
}
