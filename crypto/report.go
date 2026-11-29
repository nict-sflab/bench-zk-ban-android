package crypto

import (
	"encoding/json"
	"fmt"
	"io"
	"runtime"
	"strings"
)

const (
	benchmarkSummaryBegin = "=== BENCHMARK SUMMARY BEGIN ==="
	benchmarkSummaryEnd   = "=== BENCHMARK SUMMARY END ==="
)

// Keep the current invocation's results in memory, not in the append-only files
// (which can contain previous runs). All writes to the Android log are linewise.
type benchmarkReport struct {
	output  io.Writer
	results strings.Builder
	lines   []string
}

// Emit the live result and retain it for the final summary and JSONL return.
// Client results also have a Go benchmark-format latency line for benchstat.
func (r *benchmarkReport) add(encoded, latencyLine string) {
	if latencyLine == "" {
		latencyLine = encoded
	}
	fmt.Fprintln(r.output, latencyLine)
	r.lines = append(r.lines, latencyLine)
	if latencyLine != encoded {
		r.lines = append(r.lines, encoded)
	}
	r.results.WriteString(encoded)
	r.results.WriteByte('\n')
}

func (r *benchmarkReport) failure(benchmark string, err error) {
	encoded, _ := json.Marshal(struct {
		Benchmark string `json:"benchmark"`
		Error     string `json:"error"`
	}{benchmark, err.Error()})
	r.add(string(encoded), "")
}

func (r *benchmarkReport) finish() string {
	fmt.Fprintln(r.output, benchmarkSummaryBegin)
	for _, line := range r.lines {
		fmt.Fprintln(r.output, line)
	}
	fmt.Fprintln(r.output, benchmarkSummaryEnd)
	return r.results.String()
}

// Both runners share one report. A normal client error does not prevent the
// classic ablation from running; finish is called only after both phases.
func runBenchmarkSuite(path string, output io.Writer,
	runClient func(string, *benchmarkReport) error,
	runClassic func(string, *benchmarkReport),
) string {
	report := &benchmarkReport{output: output}
	fmt.Fprintln(output, "benchmark phase=client")
	if err := runClient(path, report); err != nil {
		report.failure("zkban-client", err)
	}
	// The client prover cache is no longer reachable after runClient returns.
	runtime.GC()
	fmt.Fprintln(output, "benchmark phase=ablation")
	runClassic(path, report)
	return report.finish()
}
