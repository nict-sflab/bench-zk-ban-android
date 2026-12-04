#!/usr/bin/env bash
set -euo pipefail

trust_state=$("${ADB:-adb}" shell dumpsys trust)
if ! printf '%s\n' "$trust_state" | rg -q '\(current\):.*deviceLocked=(0|false)(,|[[:space:]]|$)'; then
    printf 'Could not confirm that the phone is unlocked. Unlock it manually with its PIN, pattern or biometrics, then rerun.\n' >&2
    exit 1
fi
