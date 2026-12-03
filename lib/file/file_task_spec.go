package file

import "strings"

// FileTaskSpec is the minimal, server-authoritative description of one
// file-access listener that an NPC must run. It is carried by the FILE_TASKS
// control message and is deliberately narrower than Tunnel: no traffic
// counters, ownership or quota data is pushed to the client.
type FileTaskSpec struct {
	Id        int    `json:"id"`
	Port      int    `json:"port"`
	LocalPath string `json:"local_path"`
	StripPre  string `json:"strip_pre"`
	// Auth is an optional newline-separated username:password list. It is only
	// present on the control channel, which is the same transport that already
	// carries proxy and host credentials.
	Auth string `json:"auth,omitempty"`
	// Perms gates browsing and directory mutations. Older control messages omit
	// them, which Normalize turns into read-only access.
	Read   bool   `json:"read,omitempty"`
	Upload bool   `json:"upload,omitempty"`
	Delete bool   `json:"delete,omitempty"`
	Modify bool   `json:"modify,omitempty"`
	Remark string `json:"remark,omitempty"`
}

// Normalize trims user-supplied whitespace and validates the credential list.
func (s *FileTaskSpec) Normalize() error {
	if s == nil {
		return nil
	}
	s.LocalPath = strings.TrimSpace(s.LocalPath)
	s.StripPre = strings.TrimSpace(s.StripPre)
	auth, err := NormalizeFileAuth(s.Auth)
	if err != nil {
		return err
	}
	s.Auth = auth
	perm := NormalizeFilePermissions(FilePermissions{
		Read:   s.Read,
		Upload: s.Upload,
		Delete: s.Delete,
		Modify: s.Modify,
	})
	s.Read, s.Upload, s.Delete, s.Modify = perm.Read, perm.Upload, perm.Delete, perm.Modify
	return nil
}

// Permissions returns the normalized permission set for this task.
func (s *FileTaskSpec) Permissions() FilePermissions {
	if s == nil {
		return FilePermissions{Read: true}
	}
	return NormalizeFilePermissions(FilePermissions{
		Read:   s.Read,
		Upload: s.Upload,
		Delete: s.Delete,
		Modify: s.Modify,
	})
}

// SameRuntime reports whether two specs describe the same running listener.
// A changed port, directory, prefix or credential list requires a restart.
func (s *FileTaskSpec) SameRuntime(other *FileTaskSpec) bool {
	if s == nil || other == nil {
		return s == other
	}
	return s.Port == other.Port &&
		s.LocalPath == other.LocalPath &&
		s.StripPre == other.StripPre &&
		s.Auth == other.Auth &&
		s.Read == other.Read &&
		s.Upload == other.Upload &&
		s.Delete == other.Delete &&
		s.Modify == other.Modify
}
