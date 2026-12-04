package crypto

import (
	"fmt"
	"os"

	_ "github.com/akakou/zk-ban-android"
	_ "golang.org/x/mobile/bind"
)

// Benchmark is the gomobile entry point for the complete benchmark suite.
// It runs both the zk-ban client benchmarks and the classic ablation, then
// replays the results in a single summary and returns the combined JSONL.
func Benchmark(path string) string {
	return runBenchmarkSuite(path, os.Stdout, runClientBenchmarks, runClassicBenchmarks)
}

// BenchmarkClient runs the existing proof-only measurement for one operation.
func BenchmarkClient(path, operation string) string {
	report := &benchmarkReport{output: os.Stdout}
	if operation != "sync" && operation != "auth" && operation != "update" {
		report.failure("zkban-client", fmt.Errorf("unknown operation %q", operation))
	} else if err := runSelectedClientBenchmarks(path, report, operation); err != nil {
		report.failure("zkban-"+operation+"-prove", err)
	}
	return report.finish()
}

// BenchmarkClassic remains available for running only the classic ablation.
func BenchmarkClassic(path string) string {
	report := &benchmarkReport{output: os.Stdout}
	runClassicBenchmarks(path, report)
	return report.finish()
}
