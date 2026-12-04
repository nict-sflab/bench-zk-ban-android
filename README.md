# bench-zk-ban-android

Run all zk-ban and Classic benchmarks on an Android phone.

Requires Nix and one arm64 Android phone with USB debugging authorized.
Place `zk-ban-system`, `zk-ban-android`, `zk-ban`,
`zk-ban-comparison-targets`, and `linkg16` beside this repository.

Run the following commands from this repository's root.

**First-time key setup** (skip if current keys already exist):

```bash
BENCH_AUTORUN=0 nix-shell --run 'cd ../zk-ban-system/dump && go run .'
```

**Terminal 1 — start the GM** and leave it running:

```bash
BENCH_AUTORUN=0 nix-shell --run \
  'cd ../zk-ban-system/example/gm && go run -tags debug .'
```

**Terminal 2 — manually unlock the phone**, then run everything:

```bash
BENCH_AUTORUN=0 nix-shell
adb reverse tcp:8080 tcp:8080
GM_URL=http://127.0.0.1:8080 BENCHMARK_MODE=all bash ./run-benchmarks.sh
```

The runner builds and installs the app, runs **non-E2E with the screen on**,
then automatically turns the screen off and runs **E2E**. Leave the phone
untouched until completion. The full suite can take an hour or longer.

Results and logs are saved in `results/<run-id>/`.
Open `summary.csv` for timings or `results.jsonl` for full results.

E2E uses five samples per condition by default. Add `SAMPLES=1` to the run
command for one sample; non-E2E measurements remain fixed at five iterations.
Press `Ctrl+C` to stop and collect available partial results.
