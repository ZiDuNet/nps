package file

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"ehang.io/nps/lib/store"
)

// DeployCodePrefix makes a bootstrap code recognizable in logs and support
// requests without revealing the owning account. The random part is 32 bytes
// so guessing a live code is impractical even though the endpoint is public.
const DeployCodePrefix = "npsd_"

// DeployCode is a self-service bootstrap credential. It lets an unattended
// machine claim one client and download NPC without the operator copying a
// VKey by hand. Only the digest is used for lookup; the ciphertext exists so
// the owner can reopen the code in the panel.
type DeployCode struct {
	Id             int
	UserId         int
	Remark         string
	CodeHash       string
	CodeCiphertext string
	// ExpiresAt is an absolute local timestamp. An empty value never expires;
	// expiry is evaluated on every claim, not by a background job.
	ExpiresAt string
	// MaxUses counts successful claims. Zero means unlimited.
	MaxUses    int
	UsedCount  int
	Revoked    bool
	CreatedAt  string
	LastUsedAt string
	sync.RWMutex
}

// GenerateDeployCode returns a new random bootstrap code. The URL-safe
// alphabet keeps it copy-pasteable inside a shell command.
func GenerateDeployCode() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return DeployCodePrefix + base64.RawURLEncoding.EncodeToString(buf), nil
}

// HashDeployCode returns the stable digest stored in SQLite. Claims hash the
// presented code and compare digests so a database dump does not expose live
// bootstrap credentials.
func HashDeployCode(code string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(code)))
	return hex.EncodeToString(sum[:])
}

// NormalizeDeployCodeExpiry validates the panel's absolute expiry value.
// An empty value means the code never expires.
func NormalizeDeployCodeExpiry(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", nil
	}
	parsed, err := time.ParseInLocation("2006-01-02 15:04:05", value, time.Local)
	if err != nil {
		return "", errors.New("有效期格式无效，应为 YYYY-MM-DD HH:MM:SS")
	}
	return parsed.Format("2006-01-02 15:04:05"), nil
}

// DeployCodeStatus describes why a code can or cannot be used. The panel uses
// the same helper so the list and the public endpoint never disagree.
func DeployCodeStatus(code *DeployCode, now time.Time) (active bool, reason string) {
	if code == nil {
		return false, "部署码不存在"
	}
	code.RLock()
	revoked, expiresAt, maxUses, used := code.Revoked, code.ExpiresAt, code.MaxUses, code.UsedCount
	code.RUnlock()
	if revoked {
		return false, "部署码已吊销"
	}
	if strings.TrimSpace(expiresAt) != "" {
		parsed, err := time.ParseInLocation("2006-01-02 15:04:05", expiresAt, time.Local)
		if err != nil {
			return false, "部署码有效期无效"
		}
		if now.After(parsed) {
			return false, "部署码已过期"
		}
	}
	if maxUses > 0 && used >= maxUses {
		return false, "部署码使用次数已达上限"
	}
	return true, ""
}

func (s *DbUtils) NewDeployCode(code *DeployCode) error {
	if code == nil {
		return errors.New("部署码记录无效")
	}
	// UserId 0 is reserved for administrator-owned codes: the claimed client
	// stays unassigned, matching how an administrator creates clients manually.
	if code.UserId < 0 {
		return errors.New("部署码所属用户无效")
	}
	if strings.TrimSpace(code.CodeHash) == "" {
		return errors.New("部署码摘要不能为空")
	}
	if code.MaxUses < 0 {
		return errors.New("部署码使用次数不能为负数")
	}
	expiresAt, err := NormalizeDeployCodeExpiry(code.ExpiresAt)
	if err != nil {
		return err
	}
	code.ExpiresAt = expiresAt

	deployCodeMutationMu.Lock()
	defer deployCodeMutationMu.Unlock()
	if code.Id == 0 {
		code.Id = int(s.JsonDb.GetDeployCodeId())
	}
	if code.Id <= 0 {
		return errors.New("部署码 ID 无效")
	}
	if _, exists := s.JsonDb.DeployCodes.Load(code.Id); exists {
		return fmt.Errorf("部署码 ID %d 已存在", code.Id)
	}
	for current := atomic.LoadInt32(&s.JsonDb.DeployCodeIncreaseId); code.Id > int(current); current = atomic.LoadInt32(&s.JsonDb.DeployCodeIncreaseId) {
		if atomic.CompareAndSwapInt32(&s.JsonDb.DeployCodeIncreaseId, current, int32(code.Id)) {
			break
		}
	}
	if code.CreatedAt == "" {
		code.CreatedAt = time.Now().Format("2006-01-02 15:04:05")
	}
	s.JsonDb.DeployCodes.Store(code.Id, code)
	if err := s.JsonDb.persistKinds(store.KindDeployCode); err != nil {
		s.JsonDb.DeployCodes.Delete(code.Id)
		return fmt.Errorf("保存部署码失败: %w", err)
	}
	return nil
}

func (s *DbUtils) GetDeployCode(id int) (*DeployCode, error) {
	value, ok := s.JsonDb.DeployCodes.Load(id)
	if !ok {
		return nil, errors.New("未找到部署码")
	}
	code, valid := value.(*DeployCode)
	if !valid || code == nil {
		return nil, errors.New("部署码记录无效")
	}
	return code, nil
}

// GetDeployCodeByCode resolves a presented bootstrap code by digest. The
// comparison is constant-time even though the map lookup already filtered by
// hash, so a future storage change cannot introduce an early-exit leak.
func (s *DbUtils) GetDeployCodeByCode(presented string) (*DeployCode, error) {
	presented = strings.TrimSpace(presented)
	if !strings.HasPrefix(presented, DeployCodePrefix) {
		return nil, errors.New("部署码格式无效")
	}
	want := HashDeployCode(presented)
	var found *DeployCode
	s.JsonDb.DeployCodes.Range(func(_, value interface{}) bool {
		code, ok := value.(*DeployCode)
		if !ok || code == nil {
			return true
		}
		code.RLock()
		hash := code.CodeHash
		code.RUnlock()
		if subtle.ConstantTimeCompare([]byte(hash), []byte(want)) == 1 {
			found = code
			return false
		}
		return true
	})
	if found == nil {
		return nil, errors.New("部署码不存在")
	}
	return found, nil
}

// ListDeployCodes returns the caller's codes newest first. Deployment codes are
// personal credentials, so administrators do not get a cross-user view here.
func (s *DbUtils) ListDeployCodes(userID int) []*DeployCode {
	list := make([]*DeployCode, 0)
	s.JsonDb.DeployCodes.Range(func(_, value interface{}) bool {
		code, ok := value.(*DeployCode)
		if !ok || code == nil {
			return true
		}
		code.RLock()
		owner := code.UserId
		code.RUnlock()
		if owner == userID {
			list = append(list, code)
		}
		return true
	})
	sort.SliceStable(list, func(i, j int) bool { return list[i].Id > list[j].Id })
	return list
}

// RevokeDeployCode disables a code immediately. The owner can revoke their own
// code; an administrator can revoke any code.
func (s *DbUtils) RevokeDeployCode(id, requesterID int, isAdmin bool) error {
	deployCodeMutationMu.Lock()
	defer deployCodeMutationMu.Unlock()
	code, err := s.GetDeployCode(id)
	if err != nil {
		return err
	}
	code.RLock()
	owner := code.UserId
	code.RUnlock()
	if !isAdmin && owner != requesterID {
		return errors.New("无权操作该部署码")
	}
	code.Lock()
	code.Revoked = true
	code.Unlock()
	if err := s.JsonDb.persistKinds(store.KindDeployCode); err != nil {
		code.Lock()
		code.Revoked = false
		code.Unlock()
		return fmt.Errorf("保存部署码失败: %w", err)
	}
	return nil
}

// ConsumeDeployCode reserves one use. Validation and increment happen under
// one lock so two concurrent claims cannot both win the last slot. The caller
// provisions the client afterwards and calls ReleaseDeployCode if that fails.
// Provisioning is deliberately outside the lock: client creation takes the
// client mutex, and user cascade deletion takes it before deploy-code cleanup.
func (s *DbUtils) ConsumeDeployCode(id int, now time.Time) (*DeployCode, error) {
	deployCodeMutationMu.Lock()
	defer deployCodeMutationMu.Unlock()
	code, err := s.GetDeployCode(id)
	if err != nil {
		return nil, err
	}
	if active, reason := DeployCodeStatus(code, now); !active {
		return nil, errors.New(reason)
	}
	code.Lock()
	code.UsedCount++
	code.LastUsedAt = now.Format("2006-01-02 15:04:05")
	code.Unlock()
	if err := s.JsonDb.persistKinds(store.KindDeployCode); err != nil {
		code.Lock()
		code.UsedCount--
		code.Unlock()
		return nil, fmt.Errorf("保存部署码使用记录失败: %w", err)
	}
	return code, nil
}

// ReleaseDeployCode rolls back a reservation whose provisioning failed. It is
// best-effort: a persistence error only leaves the counter one higher, which
// is safer than granting an extra use.
func (s *DbUtils) ReleaseDeployCode(id int) {
	deployCodeMutationMu.Lock()
	defer deployCodeMutationMu.Unlock()
	code, err := s.GetDeployCode(id)
	if err != nil {
		return
	}
	code.Lock()
	if code.UsedCount > 0 {
		code.UsedCount--
	}
	code.Unlock()
	_ = s.JsonDb.persistKinds(store.KindDeployCode)
}

// deleteDeployCodesForUserLocked removes every code owned by a deleted user.
// Callers hold deployCodeMutationMu and persist KindDeployCode themselves.
func (s *DbUtils) deleteDeployCodesForUserLocked(userID int) map[int]interface{} {
	removed := make(map[int]interface{})
	s.JsonDb.DeployCodes.Range(func(key, value interface{}) bool {
		code, ok := value.(*DeployCode)
		if !ok || code == nil {
			return true
		}
		code.RLock()
		owner := code.UserId
		code.RUnlock()
		if owner != userID {
			return true
		}
		if id, ok := key.(int); ok {
			if previous, loaded := s.JsonDb.DeployCodes.LoadAndDelete(id); loaded {
				removed[id] = previous
			}
		}
		return true
	})
	return removed
}

// CountDeployCodes reports how many codes the user owns. The panel uses it to
// show a compact summary without loading every record.
func (s *DbUtils) CountDeployCodes(userID int) int {
	count := 0
	s.JsonDb.DeployCodes.Range(func(_, value interface{}) bool {
		code, ok := value.(*DeployCode)
		if !ok || code == nil {
			return true
		}
		code.RLock()
		owner := code.UserId
		code.RUnlock()
		if owner == userID {
			count++
		}
		return true
	})
	return count
}

// loadDeployCodesFromEntities restores bootstrap codes during startup. A
// malformed row is fatal: silently dropping a code would leave an operator's
// script dead with no explanation, while silently keeping a corrupt row could
// resurrect a revoked credential.
func loadDeployCodesFromEntities(jsonDb *JsonDb, rows map[int]json.RawMessage) error {
	for _, id := range sortedEntityIDs(rows) {
		if id <= 0 {
			return fmt.Errorf("SQLite 部署码 ID %d 无效", id)
		}
		code := new(DeployCode)
		if err := json.Unmarshal(rows[id], code); err != nil || code == nil {
			return fmt.Errorf("SQLite 部署码 %d 数据无效: %w", id, err)
		}
		if code.Id != 0 && code.Id != id {
			return fmt.Errorf("SQLite 部署码键 %d 与记录 ID %d 不一致", id, code.Id)
		}
		if code.UserId < 0 {
			return fmt.Errorf("SQLite 部署码 %d 所属用户无效", id)
		}
		if strings.TrimSpace(code.CodeHash) == "" {
			return fmt.Errorf("SQLite 部署码 %d 缺少摘要", id)
		}
		code.Id = id
		jsonDb.DeployCodes.Store(id, code)
		if id > int(jsonDb.DeployCodeIncreaseId) {
			jsonDb.DeployCodeIncreaseId = int32(id)
		}
	}
	return nil
}
