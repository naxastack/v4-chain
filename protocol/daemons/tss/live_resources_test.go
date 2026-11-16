package tss

import (
	"encoding/hex"
	"encoding/json"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	core "github.com/dydxprotocol/v4-chain/protocol/tss/runtime"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Running nodes own the private database. Inspect public, post-close completion
// counters here, then inspect the private current epoch after orderly shutdown.
func (n *liveNetwork) waitResourceCompletion(t *testing.T, id []byte, m manifest.Manifest, recovering ...string) {
	t.Helper()
	for _, participant := range m.Participants {
		skip := false
		for _, node := range recovering {
			if node == participant.NodeID {
				skip = true
			}
		}
		if skip {
			continue
		}
		var node *liveNode
		for _, v := range n.nodes {
			if v.member.NodeId == participant.NodeID {
				node = v
				break
			}
		}
		if node == nil {
			t.Fatal("missing resource participant")
		}
		deadline := time.Now().Add(30 * time.Second)
		var report core.PublicSummary
		found := false
		for time.Now().Before(deadline) {
			raw, e := os.ReadFile(filepath.Join(node.tssHome, "resources-"+hex.EncodeToString(id)+".public"))
			if e == nil {
				if e = json.Unmarshal(raw, &report); e != nil {
					t.Fatal(e)
				}
				found = true
				break
			}
			time.Sleep(200 * time.Millisecond)
		}
		if !found {
			t.Fatal("missing post-close worker resource report", participant.NodeID, n.work)
		}
		digest, e := m.Digest()
		if e != nil {
			t.Fatal(e)
		}
		if report.Status != "completed" || report.SessionID != hex.EncodeToString(m.SessionID[:]) || report.ManifestHash != hex.EncodeToString(digest[:]) || report.PID != node.process.Process.Pid || report.OwnedTasksAfter != 0 || report.ConnectionsReady > 20 || report.StreamsReady > 40 || report.CloseMillis > int64(m.Limits.CloseMS) || report.Counters.IngressBytes > m.Limits.IngressBytes || report.Counters.EgressBytes > m.Limits.EgressBytes || report.Counters.Frames > uint32(m.Limits.SessionFrames) {
			t.Fatalf("owned resource bound failed: %+v", report)
		}
		children, e := os.ReadFile(filepath.Join("/proc", strconv.Itoa(report.PID), "task", strconv.Itoa(report.PID), "children"))
		if e != nil || strings.TrimSpace(string(children)) != "" {
			t.Fatal("node spawned resident child", e, string(children))
		}
		t.Logf("RESOURCE_PASS node=%s epoch=%d pid=%d own_tasks=%d connections=%d streams=%d close_ms=%d rss_observed=%d fd_before=%d fd_after=%d goroutines_before=%d goroutines_after=%d", participant.NodeID, m.NextEpoch, report.PID, report.OwnedTasksAfter, report.ConnectionsReady, report.StreamsReady, report.CloseMillis, report.PeakRSSBytes, report.BeforeFD, report.AfterFD, report.GoroutinesBefore, report.GoroutinesAfter)
	}
}
