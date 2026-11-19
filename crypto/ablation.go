package crypto

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"os"
	"path/filepath"
	"runtime"
	"time"

	abr "github.com/akakou/zk-ban-comparisons/abration"
	"github.com/akakou/zk-ban/primitives"
	"github.com/akakou/zk-ban/snark"
	zkbanwitness "github.com/akakou/zk-ban/witness"
	"github.com/consensys/gnark/backend/groth16"
	"github.com/consensys/gnark/constraint"
	"github.com/consensys/gnark/frontend"
	"github.com/consensys/gnark/frontend/cs/r1cs"
)

var classicRevocationCounts = []int{2569, 796, 32768}

type classicArtifacts struct {
	Revocations     int   `json:"revocations"`
	Constraints     int   `json:"constraints"`
	CircuitBytes    int64 `json:"circuit_bytes"`
	ProvingKeyBytes int64 `json:"proving_key_bytes"`
}

type classicResult struct {
	classicArtifacts
	Benchmark   string  `json:"benchmark"`
	Iterations  int     `json:"iterations"`
	LoadProveNS []int64 `json:"load_prove_ns"`
	NSPerOp     int64   `json:"ns_per_op"`
	NumCPU      int     `json:"num_cpu"`
	GOMAXPROCS  int     `json:"gomaxprocs"`
	GOOS        string  `json:"goos"`
	GOARCH      string  `json:"goarch"`
}

func classicDir(path string, revocations int) string {
	return filepath.Join(path, "ablation", fmt.Sprintf("classic-%d", revocations))
}

// Compile, set up and dump on the device running Benchmark, before timing starts.
// Return the verifying key for proof validation in tests; it is not benchmarked.
func dumpClassicArtifacts(path string, revocations int) (classicArtifacts, groth16.VerifyingKey, error) {
	artifacts := classicArtifacts{Revocations: revocations}
	template := &abr.ClassicCircuit{Entries: make([]abr.ClassicRevocationEntry, revocations)}
	ccs, err := frontend.Compile(snark.EcCurve.ScalarField(), r1cs.NewBuilder, template)
	if err != nil {
		return artifacts, nil, fmt.Errorf("compile classic: %w", err)
	}
	pk, vk, err := groth16.Setup(ccs)
	if err != nil {
		return artifacts, nil, fmt.Errorf("setup classic: %w", err)
	}
	dir := classicDir(path, revocations)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return artifacts, nil, err
	}
	artifacts.Constraints = ccs.GetNbConstraints()
	artifacts.CircuitBytes, err = writeClassicFile(filepath.Join(dir, "ccs.bin"), func(w io.Writer) error {
		_, err := ccs.WriteTo(w)
		return err
	})
	if err != nil {
		return artifacts, nil, err
	}
	artifacts.ProvingKeyBytes, err = writeClassicFile(filepath.Join(dir, "pk.dump"), pk.WriteDump)
	if err != nil {
		return artifacts, nil, err
	}
	fmt.Printf("constraints=%d ccs_size=%d proving_key_size=%d\n",
		artifacts.Constraints, artifacts.CircuitBytes, artifacts.ProvingKeyBytes)
	return artifacts, vk, nil
}

func writeClassicFile(path string, write func(io.Writer) error) (int64, error) {
	f, err := os.Create(path)
	if err != nil {
		return 0, err
	}
	if err := write(f); err != nil {
		_ = f.Close()
		return 0, fmt.Errorf("write %s: %w", path, err)
	}
	if err := f.Close(); err != nil {
		return 0, err
	}
	info, err := os.Stat(path)
	if err != nil {
		return 0, err
	}
	return info.Size(), nil
}

// Match abration/bench's witness, including the public Target entry.
func classicAssignment(revocations int) *abr.ClassicCircuit {
	secret := primitives.RandBigInt()
	tagBase := zkbanwitness.MimcInitBigInt()
	tag := new(big.Int).Add(&tagBase.Int, big.NewInt(1))
	emptyNym := zkbanwitness.MimcInitBigInt()
	entry := abr.ClassicRevocationEntry{Tag: tag, Nym: &emptyNym.Int}
	entries := make([]abr.ClassicRevocationEntry, revocations)
	for i := range entries {
		entries[i] = entry
	}
	return &abr.ClassicCircuit{Entries: entries, SecretKey: &secret.Int, Target: entry}
}

func loadClassicArtifacts(dir string) (constraint.ConstraintSystem, groth16.ProvingKey, error) {
	// Keep the original benchmark's ReadFile + ReadDump/ReadFrom sequence.
	pkBin, err := os.ReadFile(filepath.Join(dir, "pk.dump"))
	if err != nil {
		return nil, nil, err
	}
	pk := groth16.NewProvingKey(snark.EcCurve)
	if err := pk.ReadDump(bytes.NewReader(pkBin)); err != nil {
		return nil, nil, fmt.Errorf("read classic proving key: %w", err)
	}
	ccsBin, err := os.ReadFile(filepath.Join(dir, "ccs.bin"))
	if err != nil {
		return nil, nil, err
	}
	ccs := groth16.NewCS(snark.EcCurve)
	if _, err := ccs.ReadFrom(bytes.NewReader(ccsBin)); err != nil {
		return nil, nil, fmt.Errorf("read classic circuit: %w", err)
	}
	return ccs, pk, nil
}

func proveClassic(dir string, assignment frontend.Circuit) (groth16.Proof, error) {
	ccs, pk, err := loadClassicArtifacts(dir)
	if err != nil {
		return nil, err
	}
	wit, err := frontend.NewWitness(assignment, snark.EcCurve.ScalarField())
	if err != nil {
		return nil, err
	}
	return groth16.Prove(ccs, pk, wit)
}

func benchmarkAblation(path string, revocations, iterations int) (string, error) {
	if revocations <= 0 || iterations <= 0 {
		return "", fmt.Errorf("revocations and iterations must be positive")
	}
	fmt.Println("ready...")
	assignment := classicAssignment(revocations)
	// Always compile and set up here, including on Android. Existing dumps are replaced.
	artifacts, _, err := dumpClassicArtifacts(path, revocations)
	if err != nil {
		return "", err
	}
	result := classicResult{
		classicArtifacts: artifacts, Benchmark: "classic-load-prove", Iterations: iterations,
		LoadProveNS: make([]int64, 0, iterations), NumCPU: runtime.NumCPU(),
		GOMAXPROCS: runtime.GOMAXPROCS(0), GOOS: runtime.GOOS, GOARCH: runtime.GOARCH,
	}
	fmt.Println("start...")
	runtime.GC()
	defer runtime.GC()
	var total int64
	for i := 0; i < iterations; i++ {
		start := time.Now()
		_, err := proveClassic(classicDir(path, revocations), assignment)
		elapsed := time.Since(start).Nanoseconds()
		if err != nil {
			return "", fmt.Errorf("classic revocations=%d iteration=%d: %w", revocations, i+1, err)
		}
		result.LoadProveNS = append(result.LoadProveNS, elapsed)
		total += elapsed
	}
	result.NSPerOp = total / int64(iterations)
	encoded, err := json.Marshal(result)
	if err != nil {
		return "", err
	}
	fmt.Println(string(encoded))
	return string(encoded), nil
}

func appendClassicResult(path, result string) error {
	f, err := os.OpenFile(filepath.Join(path, "ablation-results.jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintln(f, result); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}
