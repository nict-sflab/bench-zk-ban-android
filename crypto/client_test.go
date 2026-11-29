package crypto

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/akakou/zk-ban/bench"
	"github.com/akakou/zk-ban/core"
)

func TestClientBenchmarks(t *testing.T) {
	benchmarks, err := clientBenchmarks()
	if err != nil {
		t.Fatal(err)
	}
	want := []struct {
		service, operation string
		e                  float64
		d, periods, nyms   int
	}{
		{"twitch", "sync", 6.51, 1, 8, 6508},
		{"twitch", "auth", 6.51, 1, 8, 6508},
		{"twitch", "update", 6.51, 1, 8, 6508},
		{"twitch", "sync", 6.51, 90, 30, 15346},
		{"twitch", "update", 6.51, 90, 30, 15346},
		{"tiktok", "sync", 194, 1, 70, 3100396},
		{"tiktok", "auth", 194, 1, 70, 3100396},
		{"tiktok", "update", 194, 1, 70, 3100396},
		{"tiktok", "sync", 194, 90, 236, 6669225},
		{"tiktok", "update", 194, 90, 236, 6669225},
	}
	if len(benchmarks) != len(want) {
		t.Fatalf("benchmarks: %+v", benchmarks)
	}
	for i, expected := range want {
		got := benchmarks[i]
		setting := bench.Setting{Service: expected.service, D: expected.d, E: expected.e, T: expected.periods, K: 5, NymCount: expected.nyms}
		if got.operation != expected.operation || got.setting != setting {
			t.Fatalf("benchmark %d: got %+v, want %s %+v", i, got, expected.operation, setting)
		}
	}
}

func TestAuthAndUpdateResults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "results")
	var client clientProvers
	for _, operation := range []string{"auth", "update"} {
		t.Run(operation, func(t *testing.T) {
			previousT, previousK := core.MaxPeriod, core.MaxSession
			result, err := benchmarkClient(&client, bench.Setting{Service: "test", D: 1, E: 1, T: 3, K: 3, NymCount: 5}, operation)
			if err != nil {
				t.Fatal(err)
			}
			if core.MaxPeriod != previousT || core.MaxSession != previousK {
				t.Fatal("benchmark did not restore circuit parameters")
			}
			periods, nyms := 3, 5
			if operation == "auth" {
				periods, nyms = 6, 10
				if result.VerifiedSignatures != 5 || result.VerifiedRequests != 0 {
					t.Fatalf("invalid Auth verification count: %+v", result)
				}
			} else if result.VerifiedRequests != 5 || result.VerifiedSignatures != 0 {
				t.Fatalf("invalid Update verification count: %+v", result)
			}
			if result.Benchmark != "zkban-"+operation+"-prove" || result.MeasuredPeriods != periods ||
				result.MeasuredNyms != nyms || result.Iterations != 5 || result.Warmups != 1 ||
				result.VerifiedProofs != 0 || result.Constraints <= 0 || result.NSPerOp <= 0 ||
				result.NSPerOp != (result.EndNS-result.StartNS)/5 || result.Scope != "full" {
				t.Fatalf("invalid result: %+v", result)
			}
			if !strings.Contains(result.latencyLine(), "--"+operation+"-prove") {
				t.Fatalf("incorrect latency label: %s", result.latencyLine())
			}
			encoded, err := json.Marshal(result)
			if err != nil {
				t.Fatal(err)
			}
			for range 2 {
				if err := appendClientResult(path, operation, encoded); err != nil {
					t.Fatal(err)
				}
			}
			saved, err := os.ReadFile(filepath.Join(path, operation+"-results.jsonl"))
			if err != nil || string(saved) != string(encoded)+"\n"+string(encoded)+"\n" {
				t.Fatalf("saved results: %s, %v", saved, err)
			}
		})
	}
}
