package file

import (
	"testing"
	"time"
)

func newDeployCodeTestDb(t *testing.T) *DbUtils {
	t.Helper()
	return &DbUtils{JsonDb: NewJsonDb(t.TempDir())}
}

func newTestDeployCode(t *testing.T, db *DbUtils, userID int, maxUses int, expiresAt string) (*DeployCode, string) {
	t.Helper()
	plain, err := GenerateDeployCode()
	if err != nil {
		t.Fatal(err)
	}
	code := &DeployCode{
		UserId:         userID,
		Remark:         "lab",
		CodeHash:       HashDeployCode(plain),
		CodeCiphertext: "ciphertext",
		ExpiresAt:      expiresAt,
		MaxUses:        maxUses,
		CreatedAt:      time.Now().Format("2006-01-02 15:04:05"),
	}
	if err := db.NewDeployCode(code); err != nil {
		t.Fatal(err)
	}
	return code, plain
}

func TestDeployCodeLifecycle(t *testing.T) {
	db := newDeployCodeTestDb(t)
	code, plain := newTestDeployCode(t, db, 7, 0, "")

	if code.Id <= 0 {
		t.Fatalf("expected a positive id, got %d", code.Id)
	}
	if found, err := db.GetDeployCodeByCode(plain); err != nil || found.Id != code.Id {
		t.Fatalf("code lookup failed: %v", err)
	}
	if _, err := db.GetDeployCodeByCode("npsd_bogus"); err == nil {
		t.Fatal("unknown code must not resolve")
	}
	if active, reason := DeployCodeStatus(code, time.Now()); !active {
		t.Fatalf("new code must be active: %s", reason)
	}
	if got := db.CountDeployCodes(7); got != 1 {
		t.Fatalf("expected one code for user, got %d", got)
	}
	if got := db.CountDeployCodes(8); got != 0 {
		t.Fatalf("codes must be owner scoped, got %d for another user", got)
	}

	if _, err := db.ConsumeDeployCode(code.Id, time.Now()); err != nil {
		t.Fatal(err)
	}
	code.RLock()
	used := code.UsedCount
	code.RUnlock()
	if used != 1 {
		t.Fatalf("expected used count 1, got %d", used)
	}

	if err := db.RevokeDeployCode(code.Id, 8, false); err == nil {
		t.Fatal("another user must not revoke the code")
	}
	if err := db.RevokeDeployCode(code.Id, 7, false); err != nil {
		t.Fatal(err)
	}
	if active, _ := DeployCodeStatus(code, time.Now()); active {
		t.Fatal("revoked code must be inactive")
	}
	if _, err := db.ConsumeDeployCode(code.Id, time.Now()); err == nil {
		t.Fatal("revoked code must not be consumable")
	}
}

func TestDeployCodeMaxUsesAndRelease(t *testing.T) {
	db := newDeployCodeTestDb(t)
	code, _ := newTestDeployCode(t, db, 7, 1, "")

	if _, err := db.ConsumeDeployCode(code.Id, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ConsumeDeployCode(code.Id, time.Now()); err == nil {
		t.Fatal("second use must be rejected when max uses is 1")
	}
	db.ReleaseDeployCode(code.Id)
	if _, err := db.ConsumeDeployCode(code.Id, time.Now()); err != nil {
		t.Fatalf("released reservation must be reusable: %v", err)
	}
}

func TestDeployCodeExpiry(t *testing.T) {
	db := newDeployCodeTestDb(t)
	past := time.Now().Add(-time.Hour).Format("2006-01-02 15:04:05")
	code, _ := newTestDeployCode(t, db, 7, 0, past)
	if active, reason := DeployCodeStatus(code, time.Now()); active {
		t.Fatalf("expired code must be inactive: %s", reason)
	}
	if _, err := db.ConsumeDeployCode(code.Id, time.Now()); err == nil {
		t.Fatal("expired code must not be consumable")
	}
}

func TestDeployCodeJSONRoundTrip(t *testing.T) {
	dir := t.TempDir()
	db := NewJsonDb(dir)
	utils := &DbUtils{JsonDb: db}
	code, plain := newTestDeployCode(t, utils, 7, 3, "")

	reloaded := NewJsonDb(dir)
	reloaded.LoadDeployCodesFromJsonFile()
	value, ok := reloaded.DeployCodes.Load(code.Id)
	if !ok {
		t.Fatal("deploy code was not persisted")
	}
	restored, ok := value.(*DeployCode)
	if !ok || restored == nil {
		t.Fatalf("restored record has unexpected type %T", value)
	}
	restored.RLock()
	hash, maxUses := restored.CodeHash, restored.MaxUses
	restored.RUnlock()
	if hash != HashDeployCode(plain) || maxUses != 3 {
		t.Fatalf("restored record does not match: hash=%s max=%d", hash, maxUses)
	}
	if reloaded.DeployCodeIncreaseId < int32(code.Id) {
		t.Fatalf("id high-water was not restored: %d", reloaded.DeployCodeIncreaseId)
	}
}
