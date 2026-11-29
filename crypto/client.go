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

	"github.com/akakou/zk-ban/bench"
	"github.com/akakou/zk-ban/circuit"
	"github.com/consensys/gnark/logger"
	"golang.org/x/sys/unix"
)

type clientResult struct {
	Benchmark          string  `json:"benchmark"`
	Service            string  `json:"service"`
	D                  int     `json:"D"`
	E                  float64 `json:"E"`
	T                  int     `json:"T"`
	K                  int     `json:"K"`
	DeltaL             int     `json:"deltaL"`
	MeasuredPeriods    int     `json:"measured_periods"`
	MeasuredNyms       int     `json:"measured_nyms"`
	Scope              string  `json:"scope"`
	Iterations         int     `json:"iterations"`
	Warmups            int     `json:"warmups"`
	Constraints        int     `json:"constraints"`
	VerifiedProofs     int     `json:"verified_proofs,omitempty"`
	VerifiedSignatures int     `json:"verified_signatures,omitempty"`
	VerifiedRequests   int     `json:"verified_requests,omitempty"`
	NSPerOp            int64   `json:"ns_per_op"`
	Clock              string  `json:"clock"`
	StartNS            int64   `json:"start_ns"`
	EndNS              int64   `json:"end_ns"`
	PID                int     `json:"pid"`
	Workers            int     `json:"workers,omitempty"`
	NumCPU             int     `json:"num_cpu"`
	GOMAXPROCS         int     `json:"gomaxprocs"`
	GOOS               string  `json:"goos"`
	GOARCH             string  `json:"goarch"`
	GoVersion          string  `json:"go_version"`
	CircuitVersion     byte    `json:"circuit_version"`
}

type clientBenchmark struct {
	operation string
	setting   bench.Setting
}

func clientBenchmarks() ([]clientBenchmark, error) {
	settings, err := bench.Settings()
	if err != nil {
		return nil, err
	}
	var benchmarks []clientBenchmark
	for _, setting := range settings {
		if setting.K != 5 || (setting.D != 1 && setting.D != 90) {
			continue
		}
		if !(setting.Service == "twitch" && setting.E == 6.51 || setting.Service == "tiktok" && setting.E == 194) {
			continue
		}
		benchmarks = append(benchmarks, clientBenchmark{"sync", setting})
		if setting.D == 1 {
			benchmarks = append(benchmarks, clientBenchmark{"auth", setting})
		}
		benchmarks = append(benchmarks, clientBenchmark{"update", setting})
	}
	if len(benchmarks) != 10 {
		return nil, fmt.Errorf("expected 10 client benchmarks, got %d", len(benchmarks))
	}
	return benchmarks, nil
}

func Benchmark(path string) string {
	results, err := runClientBenchmarks(path)
	if err != nil {
		failure, _ := json.Marshal(map[string]string{"benchmark": "zkban-client", "error": err.Error()})
		fmt.Fprintln(os.Stderr, err)
		results += string(failure) + "\n"
	}
	return results
}

func runClientBenchmarks(path string) (string, error) {
	benchmarks, err := clientBenchmarks()
	if err != nil {
		return "", err
	}
	previousLogger := logger.Logger()
	logger.Disable()
	defer logger.Set(previousLogger)
	fmt.Printf("goos: %s\ngoarch: %s\npkg: github.com/akakou/benchzkban/crypto\n", runtime.GOOS, runtime.GOARCH)
	var results strings.Builder
	var client clientProvers
	for _, benchmark := range benchmarks {
		runtime.GC()
		fmt.Printf("%s service=%s D=%d E=%g T=%d K=%d phase=prepare\n", benchmark.operation,
			benchmark.setting.Service, benchmark.setting.D, benchmark.setting.E, benchmark.setting.T, benchmark.setting.K)
		result, err := benchmarkClient(&client, benchmark.setting, benchmark.operation)
		if err != nil {
			return results.String(), fmt.Errorf("%s D=%d: %w", benchmark.operation, benchmark.setting.D, err)
		}
		encoded, err := json.Marshal(result)
		if err != nil {
			return results.String(), err
		}
		if err := appendClientResult(path, benchmark.operation, encoded); err != nil {
			return results.String(), err
		}
		fmt.Println(result.latencyLine())
		results.Write(encoded)
		results.WriteByte('\n')
	}
	return results.String(), nil
}

func newClientResult(setting bench.Setting, operation string) clientResult {
	return clientResult{
		Benchmark: "zkban-" + operation + "-prove", Service: setting.Service, D: setting.D, E: setting.E,
		T: setting.T, K: setting.K, DeltaL: setting.NymCount, MeasuredNyms: setting.NymCount,
		Scope: "full", Iterations: 5, Warmups: 1,
		PID: os.Getpid(), NumCPU: runtime.NumCPU(), GOMAXPROCS: runtime.GOMAXPROCS(0),
		GOOS: runtime.GOOS, GOARCH: runtime.GOARCH, GoVersion: runtime.Version(),
		Clock: "CLOCK_BOOTTIME", CircuitVersion: circuit.SyncCircuitVersion,
	}
}

func (result clientResult) latencyLine() string {
	operation := strings.TrimPrefix(result.Benchmark, "zkban-")
	name := fmt.Sprintf("BenchmarkBaselineClientRun/baseline-%s-D%d-E%g-T%d-K%d-deltaL%d--%s",
		result.Service, result.D, result.E, result.T, result.K, result.DeltaL, operation)
	if result.GOMAXPROCS > 1 {
		name += fmt.Sprintf("-%d", result.GOMAXPROCS)
	}
	measurement := testing.BenchmarkResult{
		N: result.Iterations,
		T: time.Duration(result.NSPerOp) * time.Duration(result.Iterations),
	}
	return name + "\t" + measurement.String()
}

func measureClient[T any](result *clientResult, prove func() (T, error), verify func(T) error) error {
	if _, err := prove(); err != nil {
		return err
	}
	proofs := make([]T, result.Iterations)
	runtime.GC()
	var start, end unix.Timespec
	if err := unix.ClockGettime(unix.CLOCK_BOOTTIME, &start); err != nil {
		return err
	}
	for i := range proofs {
		proof, err := prove()
		if err != nil {
			return err
		}
		proofs[i] = proof
	}
	if err := unix.ClockGettime(unix.CLOCK_BOOTTIME, &end); err != nil {
		return err
	}
	result.StartNS, result.EndNS = start.Nano(), end.Nano()
	result.NSPerOp = (result.EndNS - result.StartNS) / int64(result.Iterations)
	for _, proof := range proofs {
		if err := verify(proof); err != nil {
			return err
		}
	}
	return nil
}

func appendClientResult(path, operation string, encoded []byte) error {
	if err := os.MkdirAll(path, 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(path, operation+"-results.jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintln(f, string(encoded)); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}
