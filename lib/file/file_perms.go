package file

// FilePermissions describes what operations a published file-access directory
// allows. Read covers listing, downloading and inline preview; the other three
// gate mutating requests handled entirely by the NPC that serves the channel.
type FilePermissions struct {
	Read   bool `json:"read"`
	Upload bool `json:"upload"`
	Delete bool `json:"delete"`
	Modify bool `json:"modify"`
}

// Any reports whether at least one operation is enabled.
func (p FilePermissions) Any() bool {
	return p.Read || p.Upload || p.Delete || p.Modify
}

// NormalizeFilePermissions preserves the historical read-only behaviour for
// records created before the permission fields existed. Callers that accept
// operator input must reject an all-false selection before persisting it, so
// this fallback only applies to legacy data and older control messages.
func NormalizeFilePermissions(p FilePermissions) FilePermissions {
	if !p.Any() {
		p.Read = true
	}
	return p
}
