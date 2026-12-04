#!/usr/bin/env bash
set -euo pipefail

# Build crypto/zk-ban-bench.aar, then use ./gradlew :app:assembleRelease.
# Install app/build/outputs/apk/release/app-release.apk for measurement.
# Existing proving keys in /sdcard/zk-ban must match the GM. Set DOWNLOAD_KEYS=true
# to download them before measurement. The GM must accept debug registration.
# Usage: ./worker-benchmark.sh [operation] [GM URL] [samples per case] [period in ms] [offline days: 1,90]
# Operations: auth, update (existing proof-only benchmarks), switch-e2e,
# update-e2e, workers (both workers, default), classic, classic-e2e, all, crypto.
# For E2E, the app moves to the background. Turn the screen off when prompted.
# Keep the screen off and the app in the background until completion.
# All operations run sequentially. 'all' runs the full crypto suite (sync, auth,
# update, classic ablation), then switch E2E and both offline update E2E cases.
# Update E2E measures both 1-day and 90-day offline recovery by default (5 samples each).
# Each GM period represents one day; period_ms must match the GM (default 120000).
# The period clock follows the GM's HTTP Date; measurements use CLOCK_BOOTTIME.
# Samples wait outside timing to avoid accelerated-period boundaries.
# Historical credentials require POST /debug/issue-credential?D=1 or D=90 on the GM.
# A running measurement is left running; use 'all' for a sequential batch.
# Results: /sdcard/zk-ban/runs/<run_token>/worker-e2e-results.jsonl
# Logs: adb logcat -s GoLog zk-ban-worker-bench zk-ban-bench zk-ban
# Registration, key download, cache clearing and queue wait are outside timing.
# Timing includes the production worker's HTTP, proofs and persistence.
mode=workers
case "${1:-}" in
    auth|update|switch-e2e|update-e2e|workers|classic|classic-e2e|all|crypto) mode="$1"; shift ;;
    switch) mode=switch-e2e; shift ;;
    both) shift ;;
    http://*|https://*|'') ;;
    *) printf 'Unknown operation: %s\n' "$1" >&2; exit 2 ;;
esac
if [ "$#" -gt 4 ]; then
    printf 'Usage: %s [operation] [GM URL] [samples per case] [period in ms] [offline days: 1,90]\n' "$0" >&2
    exit 2
fi
case "${4:-1,90}" in
    1|90|1,90) ;;
    *) printf 'Offline days must be 1, 90, or 1,90\n' >&2; exit 2 ;;
esac
bash -- "$(dirname -- "${BASH_SOURCE[0]}")/check-device-unlocked.sh"
exec "${ADB:-adb}" shell am start -W --activity-clear-top --activity-single-top \
    -n com.akakou.zkbanandroid.bench/.MainActivity \
    --es benchmark "$mode" \
    --es gm_url "${1:-http://172.20.250.58:8080}" \
    --ei iterations "${2:-5}" \
    --el period_ms "${3:-120000}" \
    --es offline_days "${4:-1,90}" \
    --es run_token "${RUN_TOKEN:-}" \
    --ez download_keys "${DOWNLOAD_KEYS:-false}"
