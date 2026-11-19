package crypto

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/akakou/zk-ban/bench"
	"github.com/akakou/zk-ban/core"
)

func TestSyncSettings(t *testing.T) {
	settings, err := syncSettings()
	if err != nil {
		t.Fatal(err)
	}
	want := []bench.Setting{
		{Service: "twitch", D: 1, E: 18.8, T: 11, K: 5, NymCount: 18331},
		{Service: "twitch", D: 90, E: 18.8, T: 69, K: 5, NymCount: 30216},
	}
	if len(settings) != len(want) {
		t.Fatalf("settings: %v", settings)
	}
	for i := range want {
		if settings[i] != want[i] {
			t.Fatalf("setting %d: got %+v, want %+v", i, settings[i], want[i])
		}
	}
}

func TestSyncProofsAndResult(t *testing.T) {
	previousT, previousK := core.MaxPeriod, core.MaxSession
	result, err := benchmarkSync(bench.Setting{Service: "test", D: 1, E: 1, T: 2, K: 1, NymCount: 5})
	if err != nil {
		t.Fatal(err)
	}
	if core.MaxPeriod != previousT || core.MaxSession != previousK {
		t.Fatal("benchmark did not restore circuit parameters")
	}
	if result.MeasuredPeriods != 2 || result.MeasuredNyms != 5 || result.VerifiedProofs != 2 ||
		result.NSPerOp <= 0 || result.NSPerOp != result.EndNS-result.StartNS || result.Scope != "full" {
		t.Fatalf("invalid result: %+v", result)
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "results")
	for range 2 {
		if err := appendSyncResult(path, encoded); err != nil {
			t.Fatal(err)
		}
	}
	saved, err := os.ReadFile(filepath.Join(path, "sync-results.jsonl"))
	if err != nil || string(saved) != string(encoded)+"\n"+string(encoded)+"\n" {
		t.Fatalf("saved results: %s, %v", saved, err)
	}
}
