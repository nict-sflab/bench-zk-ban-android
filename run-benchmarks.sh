#!/usr/bin/env bash
set -Eeuo pipefail
cd -- "$(dirname -- "${BASH_SOURCE[0]}")"

# nix-shell builds, installs and runs all benchmarks. Override GM_URL,
# SAMPLES, PERIOD_MS, OFFLINE_DAYS or BENCHMARK_MODE in the calling environment.
# BENCH_AUTORUN=0 nix-shell opens the build environment without starting a run.
# 'all' runs proof benchmarks with the screen on, then turns it off for E2E.
# Run screen-state instrumentation tests separately from measurements.
run_id="$(date -u +%Y%m%dT%H%M%SZ)-$$"
run_dir="$PWD/results/$run_id"
mkdir -p "$run_dir"
exec > >(tee "$run_dir/run.log") 2>&1
exec 9>"$PWD/results/.benchmark.lock"
flock -n 9 || { printf 'Another benchmark runner is active.\n' >&2; exit 1; }

gm_url="${GM_URL:-http://10.155.193.216:8080}"
mode="${BENCHMARK_MODE:-all}"
samples="${SAMPLES:-5}"
period_ms="${PERIOD_MS:-120000}"
offline_days="${OFFLINE_DAYS:-1,90}"
timeout_seconds="${BENCH_TIMEOUT_SECONDS:-7200}"
package=com.akakou.zkbanandroid.bench
remote_dir="/sdcard/zk-ban/runs/$run_id"
adb_command="${ADB:-adb}"
logcat_pid=
started=false
finished=false

device_adb() { "$adb_command" -s "$serial" "$@"; }
cleanup() {
    local status=$?
    trap - EXIT
    if [ "$started" = true ]; then
        if [ "$finished" != true ]; then
            device_adb shell am force-stop "$package" || true
        fi
        if device_adb pull "$remote_dir/." "$run_dir/"; then
            python3 ./summarize-results.py "$run_dir" || status=1
        else
            status=1
        fi
    fi
    if [ -n "$logcat_pid" ]; then
        kill "$logcat_pid" 2>/dev/null || true
        wait "$logcat_pid" 2>/dev/null || true
    fi
    printf 'Exit status: %s\nLogs and results: %s\n' "$status" "$run_dir"
    exit "$status"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

printf 'Run: %s\nGM: %s\nMode: %s; samples/case: %s; offline days: %s\n' \
    "$run_id" "$gm_url" "$mode" "$samples" "$offline_days"
"$adb_command" start-server
serial="${ANDROID_SERIAL:-}"
if [ -z "$serial" ]; then
    mapfile -t devices < <("$adb_command" devices | awk 'NR > 1 && $2 == "device" {print $1}')
    [ "${#devices[@]}" -eq 1 ] || { printf 'Connect one authorized device, or set ANDROID_SERIAL.\n' >&2; exit 1; }
    serial="${devices[0]}"
fi
[ "$(device_adb get-state)" = device ]
if device_adb shell dumpsys activity services "$package" | rg -q 'ServiceRecord.*BenchmarkService'; then
    printf 'A benchmark is already running on the device. Wait for it to finish.\n' >&2
    exit 1
fi
ANDROID_SERIAL="$serial" bash ./check-device-unlocked.sh
curl --noproxy '*' --fail --silent --show-error --connect-timeout 5 --max-time 15 \
    "$gm_url/group-public-key" -o "$run_dir/group-public-key.txt"
git rev-parse HEAD > "$run_dir/git-head.txt"
git diff --binary > "$run_dir/source.diff"
git ls-files --cached --others --exclude-standard -z | tar --null -T - -czf "$run_dir/source.tar.gz"
device_adb shell getprop > "$run_dir/device-properties.txt"
go version
java -version

bash crypto/build-android.sh
(cd crypto && CGO_ENABLED=0 go test ./...)
bash ./gradlew --console=plain :app:assembleRelease :app:testReleaseUnitTest
sha256sum crypto/zk-ban-bench.aar app/build/outputs/apk/release/app-release.apk > "$run_dir/build-sha256.txt"
device_adb install -r app/build/outputs/apk/release/app-release.apk
device_adb shell appops set "$package" MANAGE_EXTERNAL_STORAGE allow
device_adb shell pm grant "$package" android.permission.POST_NOTIFICATIONS
"$adb_command" -s "$serial" logcat -v threadtime -T 1 -s GoLog:I zk-ban-worker-bench:I zk-ban-bench:V zk-ban:V AndroidRuntime:E '*:S' \
    > >(tee "$run_dir/logcat.log") 2>&1 &
logcat_pid=$!
device_adb shell input keyevent KEYCODE_WAKEUP
device_adb shell wm dismiss-keyguard
ANDROID_SERIAL="$serial" bash ./check-device-unlocked.sh
started=true
ANDROID_SERIAL="$serial" RUN_TOKEN="$run_id" DOWNLOAD_KEYS="${DOWNLOAD_KEYS:-true}" \
    bash ./worker-benchmark.sh "$mode" "$gm_url" "$samples" "$period_ms" "$offline_days"
background_prepared=false
deadline=$((SECONDS + timeout_seconds))
while [ "$SECONDS" -lt "$deadline" ]; do
    kill -0 "$logcat_pid" 2>/dev/null || { printf 'Logcat capture stopped.\n' >&2; exit 1; }
    if device_adb shell cat "$remote_dir/status.json" > "$run_dir/status-poll.json" 2>/dev/null; then
        state=$(python3 -c 'import json,sys; s=json.load(open(sys.argv[1])); assert s["run_token"] == sys.argv[2]; print(s["state"],s.get("phase",""))' \
            "$run_dir/status-poll.json" "$run_id")
        case "$state" in
            complete\ *) finished=true; printf 'All requested benchmarks completed.\n'; exit 0 ;;
            failed\ *) finished=true; cat "$run_dir/status-poll.json"; exit 1 ;;
            'running background')
                if [ "$background_prepared" = false ]; then
                    device_adb shell input keyevent KEYCODE_HOME
                    device_adb shell input keyevent KEYCODE_SLEEP
                    background_prepared=true
                fi ;;
        esac
    fi
    device_adb shell pidof "$package" > /dev/null || { printf 'Benchmark app exited before completion.\n' >&2; exit 1; }
    sleep 3
done
printf 'Timed out after %s seconds.\n' "$timeout_seconds" >&2
exit 1
