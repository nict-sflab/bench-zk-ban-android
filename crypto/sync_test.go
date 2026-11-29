package crypto

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/akakou/zk-ban/bench"
	"github.com/akakou/zk-ban/core"
)

func TestSyncProofsAndResult(t *testing.T) {
	previousT, previousK := core.MaxPeriod, core.MaxSession
	result, err := benchmarkClient(&clientProvers{}, bench.Setting{Service: "test", D: 1, E: 1, T: 2, K: 1, NymCount: 5}, "sync")
	if err != nil {
		t.Fatal(err)
	}
	if core.MaxPeriod != previousT || core.MaxSession != previousK {
		t.Fatal("benchmark did not restore circuit parameters")
	}
	if result.MeasuredPeriods != 2 || result.MeasuredNyms != 5 || result.VerifiedProofs != 10 ||
		result.Iterations != 5 || result.Warmups != 1 || result.NSPerOp <= 0 ||
		result.NSPerOp != (result.EndNS-result.StartNS)/int64(result.Iterations) || result.Scope != "full" {
		t.Fatalf("invalid result: %+v", result)
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "results")
	for range 2 {
		if err := appendClientResult(path, "sync", encoded); err != nil {
			t.Fatal(err)
		}
	}
	saved, err := os.ReadFile(filepath.Join(path, "sync-results.jsonl"))
	if err != nil || string(saved) != string(encoded)+"\n"+string(encoded)+"\n" {
		t.Fatalf("saved results: %s, %v", saved, err)
	}
}
