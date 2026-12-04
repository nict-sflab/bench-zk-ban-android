#!/usr/bin/env python3
"""Save per-sample CSV and report timings from one device benchmark run."""
import csv
import json
from pathlib import Path
import statistics
import sys

directory = Path(sys.argv[1])
combined = directory / "results-with-T.jsonl"
if not combined.exists():
    combined = directory / "results.jsonl"
paths = [combined] if combined.exists() else [
    directory / "client-results.jsonl", directory / "worker-e2e-results.jsonl"
]
results = [json.loads(line) for path in paths if path.exists()
           for line in path.read_text().splitlines() if line.strip()]
with (directory / "samples.csv").open("w", newline="") as output:
    fields = ["benchmark", "service", "D", "T", "sample", "ns_per_op", "error"]
    writer = csv.DictWriter(output, fieldnames=fields, extrasaction="ignore")
    writer.writeheader()
    writer.writerows(results)
groups = {}
for result in results:
    if result.get("error"):
        print(f'FAILED: {result["benchmark"]}: {result["error"]}')
    elif "ns_per_op" in result:
        key = (result["benchmark"], result.get("service", ""), result.get("D", ""), result.get("T", ""))
        groups.setdefault(key, []).append(result["ns_per_op"] / 1e9)
with (directory / "summary.csv").open("w", newline="") as output:
    writer = csv.writer(output)
    writer.writerow(["benchmark", "service", "D", "T", "samples", "mean_s", "median_s", "min_s", "max_s"])
    for (benchmark, service, days, periods), values in groups.items():
        row = [benchmark, service, days, periods, len(values), statistics.mean(values),
               statistics.median(values), min(values), max(values)]
        writer.writerow(row)
        print(f'{benchmark} {service} D={days} T={periods}: mean={row[5]:.3f}s median={row[6]:.3f}s (n={len(values)})')
if any(result.get("error") for result in results):
    sys.exit(1)
