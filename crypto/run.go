package crypto

import (
	"encoding/json"
	"fmt"
	"os"

	_ "golang.org/x/mobile/bind"
)

// Benchmark is the gomobile entry point for the complete benchmark suite.
// It runs both the zk-ban client benchmarks and the classic ablation, then
// replays the results in a single summary and returns the combined JSONL.
func Benchmark(path string) string {
	return runBenchmarkSuite(path, os.Stdout, runClientBenchmarks, runClassicBenchmarks)
}

// BenchmarkClassic remains available for running only the classic ablation.
func BenchmarkClassic(path string) string {
	report := &benchmarkReport{output: os.Stdout}
	runClassicBenchmarks(path, report)
	return report.finish()
}

func runClassicBenchmarks(path string, report *benchmarkReport) {
	for _, count := range classicRevocationCounts {
		fmt.Fprintf(report.output, "classic revocations=%d phase=prepare\n", count)
		result, err := benchmarkAblation(path, count, 1)
		if err == nil {
			// Retain the measurement even if persisting it fails.
			report.add(result, "")
			err = appendClassicResult(path, result)
		}
		if err != nil {
			failure, _ := json.Marshal(struct {
				Benchmark   string `json:"benchmark"`
				Revocations int    `json:"revocations"`
				Error       string `json:"error"`
			}{"classic-load-prove", count, err.Error()})
			report.add(string(failure), "")
			break
		}
	}
}
