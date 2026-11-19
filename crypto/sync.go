package crypto

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	zkban "github.com/akakou/zk-ban"
	"github.com/akakou/zk-ban/bench"
	"github.com/akakou/zk-ban/circuit"
	"github.com/akakou/zk-ban/core"
	"github.com/akakou/zk-ban/snark"
	"github.com/akakou/zk-ban/test"
	"github.com/consensys/gnark/backend/groth16"
	"github.com/consensys/gnark/logger"
	"golang.org/x/sys/unix"
)

type syncResult struct {
	Benchmark       string  `json:"benchmark"`
	Service         string  `json:"service"`
	D               int     `json:"D"`
	E               float64 `json:"E"`
	T               int     `json:"T"`
	K               int     `json:"K"`
	DeltaL          int     `json:"deltaL"`
	MeasuredPeriods int     `json:"measured_periods"`
	MeasuredNyms    int     `json:"measured_nyms"`
	Scope           string  `json:"scope"`
	Iterations      int     `json:"iterations"`
	Warmups         int     `json:"warmups"`
	Constraints     int     `json:"constraints"`
	VerifiedProofs  int     `json:"verified_proofs"`
	NSPerOp         int64   `json:"ns_per_op"`
	Clock           string  `json:"clock"`
	StartNS         int64   `json:"start_ns"`
	EndNS           int64   `json:"end_ns"`
	PID             int     `json:"pid"`
	Workers         int     `json:"workers"`
	NumCPU          int     `json:"num_cpu"`
	GOMAXPROCS      int     `json:"gomaxprocs"`
	GOOS            string  `json:"goos"`
	GOARCH          string  `json:"goarch"`
	GoVersion       string  `json:"go_version"`
	CircuitVersion  byte    `json:"circuit_version"`
}

func syncSettings() ([]bench.Setting, error) {
	settings, err := bench.Settings()
	if err != nil {
		return nil, err
	}
	var selected []bench.Setting
	// Select the Twitch workloads from the current zk-ban/bench/settings.csv.
	for _, d := range []int{1, 90} {
		var matches []bench.Setting
		for _, setting := range settings {
			if setting.Service == "twitch" && setting.E == 18.8 && setting.D == d && setting.K == 5 {
				matches = append(matches, setting)
			}
		}
		if len(matches) != 1 {
			return nil, fmt.Errorf("expected one Twitch setting for D=%d E=18.8 K=5, got %d", d, len(matches))
		}
		selected = append(selected, matches[0])
	}
	return selected, nil
}

func Benchmark(path string) string {
	results, err := runSyncBenchmarks(path)
	if err != nil {
		failure, _ := json.Marshal(map[string]string{"benchmark": "zkban-sync-prove", "error": err.Error()})
		fmt.Fprintln(os.Stderr, err)
		results += string(failure) + "\n"
	}
	return results
}

func runSyncBenchmarks(path string) (string, error) {
	settings, err := syncSettings()
	if err != nil {
		return "", err
	}
	previousLogger := logger.Logger()
	logger.Disable()
	defer logger.Set(previousLogger)
	fmt.Printf("goos: %s\ngoarch: %s\npkg: github.com/akakou/benchzkban/crypto\n", runtime.GOOS, runtime.GOARCH)
	var results strings.Builder
	for _, setting := range settings {
		result, err := benchmarkSync(setting)
		if err != nil {
			return results.String(), fmt.Errorf("sync D=%d: %w", setting.D, err)
		}
		encoded, err := json.Marshal(result)
		if err != nil {
			return results.String(), err
		}
		if err := appendSyncResult(path, encoded); err != nil {
			return results.String(), err
		}
		fmt.Println(result.latencyLine())
		results.Write(encoded)
		results.WriteByte('\n')
	}
	return results.String(), nil
}

func (result syncResult) latencyLine() string {
	name := fmt.Sprintf("BenchmarkBaselineClientRun/baseline-%s-D%d-E%g-T%d-K%d-deltaL%d--sync-prove",
		result.Service, result.D, result.E, result.T, result.K, result.DeltaL)
	if result.GOMAXPROCS > 1 {
		name += fmt.Sprintf("-%d", result.GOMAXPROCS)
	}
	measurement := testing.BenchmarkResult{
		N: result.Iterations,
		T: time.Duration(result.NSPerOp) * time.Duration(result.Iterations),
	}
	return name + "\t" + measurement.String()
}

func benchmarkSync(setting bench.Setting) (syncResult, error) {
	previousT, previousK := core.MaxPeriod, core.MaxSession
	defer func() { core.MaxPeriod, core.MaxSession = previousT, previousK }()
	core.MaxPeriod, core.MaxSession = setting.T, setting.K
	result := syncResult{
		Benchmark: "zkban-sync-prove", Service: setting.Service, D: setting.D, E: setting.E,
		T: setting.T, K: setting.K, DeltaL: setting.NymCount, Scope: "full", Iterations: 1, Warmups: 1,
		PID: os.Getpid(), NumCPU: runtime.NumCPU(), GOMAXPROCS: runtime.GOMAXPROCS(0),
		GOOS: runtime.GOOS, GOARCH: runtime.GOARCH, GoVersion: runtime.Version(),
		Clock: "CLOCK_BOOTTIME", CircuitVersion: circuit.SyncCircuitVersion,
	}
	params := test.PrepareParams()
	rl, err := params.GSK.GenerateRL(test.EmptyRevocationList(), test.EmptyRevokedNyms(setting.NymCount), 1)
	if err != nil {
		return result, err
	}
	result.MeasuredPeriods = len(rl.Entries)
	result.MeasuredNyms = len(rl.Entries)*(setting.NymCount/setting.T) + min(len(rl.Entries), setting.NymCount%setting.T)
	result.Workers = min(len(rl.Entries), min(8, max(1, runtime.GOMAXPROCS(0)/2)))
	base, err := snark.InitSNARK(circuit.NewSyncCircuit(params.GPK))
	if err != nil {
		return result, err
	}
	prover, err := snark.NewSyncParams(base)
	if err != nil {
		return result, err
	}
	result.Constraints = base.ConstraintSystem.GetNbConstraints()
	if _, err := zkban.SyncProves(params.USK, rl, prover); err != nil {
		return result, err
	}
	runtime.GC()

	var start, end unix.Timespec
	if err := unix.ClockGettime(unix.CLOCK_BOOTTIME, &start); err != nil {
		return result, err
	}
	proofs, err := zkban.SyncProves(params.USK, rl, prover)
	if err != nil {
		return result, err
	}
	if err := unix.ClockGettime(unix.CLOCK_BOOTTIME, &end); err != nil {
		return result, err
	}
	result.StartNS, result.EndNS = start.Nano(), end.Nano()
	result.NSPerOp = result.EndNS - result.StartNS

	for i, proof := range proofs {
		wit, err := circuit.NewSyncWitness(params.USK, rl.Entries[i])
		if err != nil {
			return result, err
		}
		public, err := wit.Public()
		if err != nil {
			return result, err
		}
		if err := groth16.Verify(proof, prover.VerifyKey.Groth16, public); err != nil {
			return result, err
		}
		result.VerifiedProofs++
	}
	return result, nil
}

func appendSyncResult(path string, encoded []byte) error {
	if err := os.MkdirAll(path, 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(path, "sync-results.jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintln(f, string(encoded)); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}
