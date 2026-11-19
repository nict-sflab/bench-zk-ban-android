package crypto

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/akakou/zk-ban/snark"
	"github.com/consensys/gnark/backend/groth16"
	"github.com/consensys/gnark/frontend"
)

func TestClassicProof(t *testing.T) {
	path := t.TempDir()
	_, vk, err := dumpClassicArtifacts(path, 2)
	if err != nil {
		t.Fatal(err)
	}
	assignment := classicAssignment(2)
	proof, err := proveClassic(classicDir(path, 2), assignment)
	if err != nil {
		t.Fatal(err)
	}
	wit, err := frontend.NewWitness(assignment, snark.EcCurve.ScalarField())
	if err != nil {
		t.Fatal(err)
	}
	public, err := wit.Public()
	if err != nil {
		t.Fatal(err)
	}
	if err := groth16.Verify(proof, vk, public); err != nil {
		t.Fatal(err)
	}
}

func TestBenchmarkCompilesOnEachRun(t *testing.T) {
	path := t.TempDir()
	previousCounts := classicRevocationCounts
	classicRevocationCounts = []int{2}
	t.Cleanup(func() { classicRevocationCounts = previousCounts })
	var combined string
	for run := 0; run < 2; run++ {
		// First run starts empty; the second must replace the broken dump.
		if run > 0 {
			if err := os.Truncate(filepath.Join(classicDir(path, 2), "pk.dump"), 8); err != nil {
				t.Fatal(err)
			}
		}
		encoded := BenchmarkClassic(path)
		var result classicResult
		if err := json.Unmarshal([]byte(strings.TrimSpace(encoded)), &result); err != nil {
			t.Fatal(err)
		}
		if result.Benchmark != "classic-load-prove" || result.Revocations != 2 ||
			result.Iterations != 1 || result.NSPerOp <= 0 || result.ProvingKeyBytes <= 8 {
			t.Fatalf("Benchmark did not compile and prove locally: %s", encoded)
		}
		combined += encoded
	}
	saved, err := os.ReadFile(filepath.Join(path, "ablation-results.jsonl"))
	if err != nil || string(saved) != combined {
		t.Fatalf("Benchmark did not save its results: %s, %v", saved, err)
	}
}

func TestAblationRejectsInvalidParameters(t *testing.T) {
	for _, params := range [][2]int{{0, 1}, {2, 0}} {
		if _, err := benchmarkAblation(t.TempDir(), params[0], params[1]); err == nil {
			t.Fatalf("accepted invalid parameters: %v", params)
		}
	}
}
