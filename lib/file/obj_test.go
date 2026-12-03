package file

import (
	"encoding/json"
	"math"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestClientRateLimitJSONPreservesInt64Bps(t *testing.T) {
	want := int64(math.MaxInt32) + 1
	var legacy Client
	if err := json.Unmarshal([]byte(`{"RateLimit":2147483648}`), &legacy); err != nil {
		t.Fatal(err)
	}
	if legacy.RateLimit != want {
		t.Fatalf("legacy RateLimit = %d, want %d", legacy.RateLimit, want)
	}

	raw, err := json.Marshal(&Client{RateLimit: want})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"RateLimit":2147483648`) {
		t.Fatalf("RateLimit JSON = %s, want bps number", raw)
	}
	var decoded Client
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.RateLimit != want {
		t.Fatalf("round-trip RateLimit = %d, want %d", decoded.RateLimit, want)
	}
}

func TestClientGetConnReservesSlotsAtomically(t *testing.T) {
	client := NewClient("test-vkey", false, false)
	client.MaxConn = 4
	const workers = 64

	start := make(chan struct{})
	release := make(chan struct{})
	var accepted int32
	var attempted int32
	allAttempted := make(chan struct{})
	var group sync.WaitGroup
	group.Add(workers)
	for i := 0; i < workers; i++ {
		go func() {
			defer group.Done()
			<-start
			reserved := client.GetConn()
			if reserved {
				atomic.AddInt32(&accepted, 1)
			}
			if atomic.AddInt32(&attempted, 1) == workers {
				close(allAttempted)
			}
			if reserved {
				// Accepted callers hold their slot until every worker has tried.
				<-release
				client.AddConn()
			}
		}()
	}
	close(start)
	<-allAttempted
	if got := atomic.LoadInt32(&accepted); got != 4 {
		t.Fatalf("accepted %d concurrent connections, want exactly 4", got)
	}
	close(release)
	group.Wait()
	if got := atomic.LoadInt32(&client.NowConn); got != 0 {
		t.Fatalf("connection slots were not released, NowConn=%d", got)
	}
}

func TestTunnelConnectionCountTracksUnlimitedAndLimitedConnections(t *testing.T) {
	tunnel := &Tunnel{}
	if err := tunnel.TryAcquireConn(); err != nil {
		t.Fatalf("unlimited tunnel rejected a connection: %v", err)
	}
	if got := atomic.LoadInt32(&tunnel.CurrentConnections); got != 1 {
		t.Fatalf("unlimited tunnel current connections = %d, want 1", got)
	}
	tunnel.ReleaseConn()
	if got := atomic.LoadInt32(&tunnel.CurrentConnections); got != 0 {
		t.Fatalf("unlimited tunnel current connections after release = %d, want 0", got)
	}

	tunnel.MaxConn = 1
	if err := tunnel.TryAcquireConn(); err != nil {
		t.Fatalf("limited tunnel rejected its first connection: %v", err)
	}
	if got := atomic.LoadInt32(&tunnel.CurrentConnections); got != 1 {
		t.Fatalf("limited tunnel current connections = %d, want 1", got)
	}
	if err := tunnel.TryAcquireConn(); err == nil {
		t.Fatal("limited tunnel accepted a connection above its limit")
	}
	tunnel.ReleaseConn()
	if got := atomic.LoadInt32(&tunnel.CurrentConnections); got != 0 {
		t.Fatalf("limited tunnel current connections after release = %d, want 0", got)
	}
}

func TestFlowRateSnapshotUsesCounterDelta(t *testing.T) {
	flow := &Flow{InletFlow: 100, ExportFlow: 40}
	if inRate, outRate := flow.RateSnapshot(); inRate != 0 || outRate != 0 {
		t.Fatalf("first rate sample = (%d, %d), want zero baseline", inRate, outRate)
	}
	flow.Lock()
	flow.rateSampleAt = time.Now().Add(-time.Second)
	flow.rateSampleIn = 100
	flow.rateSampleOut = 40
	flow.Unlock()
	flow.Add(200, 80)
	inRate, outRate := flow.RateSnapshot()
	if inRate < 100 || outRate < 30 {
		t.Fatalf("rate sample = (%d, %d), want positive counter deltas", inRate, outRate)
	}
}

func TestFlowLimitUsesDirectionalTotal(t *testing.T) {
	flow := &Flow{FlowLimit: 1}
	flow.Add(600<<10, 0)
	flow.Add(0, 600<<10)
	if !flow.Exceeded() {
		t.Fatal("combined inbound and outbound flow should exceed one MiB")
	}
	if got := flow.Total(); got != 1200<<10 {
		t.Fatalf("total flow = %d, want %d", got, 1200<<10)
	}
}

func TestFlowMigratesLegacyMirroredCountersWithoutDoublingQuota(t *testing.T) {
	flow := &Flow{InletFlow: 900 << 10, ExportFlow: 900 << 10, FlowLimit: 1}
	if !flow.NormalizeLegacyAccounting() {
		t.Fatal("expected legacy flow migration")
	}
	inlet, export, _ := flow.Snapshot()
	if inlet != 0 || export != 0 {
		t.Fatalf("directional counters after migration = (%d, %d), want zero", inlet, export)
	}
	if got := flow.LegacySnapshot(); got != 900<<10 {
		t.Fatalf("legacy total = %d, want %d", got, 900<<10)
	}
	if flow.Exceeded() {
		t.Fatal("900 KiB historical usage must not exceed a 1 MiB quota")
	}
	flow.Add(200<<10, 0)
	if !flow.Exceeded() {
		t.Fatal("historical and new directional traffic should share the quota")
	}
}

func TestFlowResetCountersClearsLegacyQuotaAndRateBaseline(t *testing.T) {
	flow := &Flow{
		InletFlow:   5 << 20,
		ExportFlow:  4 << 20,
		LegacyTotal: 3 << 20,
		FlowLimit:   1,
	}
	flow.rateSampleAt = time.Now().Add(-time.Second)
	flow.rateSampleIn = 5 << 20
	flow.rateSampleOut = 4 << 20
	flow.rateIn = 1024
	flow.rateOut = 2048

	flow.ResetCounters(10, 20)
	inlet, export, limit := flow.Snapshot()
	if inlet != 10 || export != 20 || limit != 1 {
		t.Fatalf("reset counters = (%d, %d, limit %d), want (10, 20, 1)", inlet, export, limit)
	}
	if legacy := flow.LegacySnapshot(); legacy != 0 {
		t.Fatalf("legacy total after reset = %d, want 0", legacy)
	}
	if flow.AccountingVersion != directionalFlowAccountingVersion {
		t.Fatalf("accounting version after reset = %d, want %d", flow.AccountingVersion, directionalFlowAccountingVersion)
	}
	if flow.Exceeded() {
		t.Fatal("reset flow must not remain over quota because of legacy usage")
	}
	if inRate, outRate := flow.RateSnapshot(); inRate != 0 || outRate != 0 {
		t.Fatalf("rate after reset = (%d, %d), want zero baseline", inRate, outRate)
	}

	flow.ResetCounters(-1, -1)
	if inlet, export, _ := flow.Snapshot(); inlet != 0 || export != 0 {
		t.Fatalf("negative reset counters = (%d, %d), want zero", inlet, export)
	}
}

// A tunnel created from the Web panel stores its target after the record is
// written, which leaves an empty (non-nil) TargetArr in the database. A restart
// must rebuild the list instead of reporting every backend as offline.
func TestGetRandomTargetRebuildsEmptyTargetArr(t *testing.T) {
	target := &Target{TargetStr: "file://abc", TargetArr: []string{}}
	got, err := target.GetRandomTarget()
	if err != nil {
		t.Fatalf("GetRandomTarget returned error: %v", err)
	}
	if got != "file://abc" {
		t.Fatalf("GetRandomTarget = %q, want file://abc", got)
	}
}

func TestSetTargetStrResetsDerivedTargets(t *testing.T) {
	target := &Target{TargetStr: "10.0.0.1:80", TargetArr: []string{"10.0.0.1:80"}, nowIndex: 0}
	target.SetTargetStr("file://def")
	got, err := target.GetRandomTarget()
	if err != nil {
		t.Fatalf("GetRandomTarget returned error: %v", err)
	}
	if got != "file://def" {
		t.Fatalf("GetRandomTarget = %q, want file://def", got)
	}
}

func TestNormalizeFileAuth(t *testing.T) {
	value, err := NormalizeFileAuth("  alice:secret \r\n\r\nbob:p@ss:word ")
	if err != nil {
		t.Fatalf("NormalizeFileAuth returned error: %v", err)
	}
	want := "alice:secret\nbob:p@ss:word"
	if value != want {
		t.Fatalf("NormalizeFileAuth = %q, want %q", value, want)
	}
	if _, err := NormalizeFileAuth("missing-colon"); err == nil {
		t.Fatal("NormalizeFileAuth accepted a credential without a colon")
	}
	empty, err := NormalizeFileAuth("   ")
	if err != nil || empty != "" {
		t.Fatalf("NormalizeFileAuth(blank) = %q, %v", empty, err)
	}
}
