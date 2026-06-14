#!/usr/bin/env bash
# Pull all Docker images referenced in browsers.json in parallel.
# Usage: bash scripts/prefetch-images.sh [path/to/browsers.json]
set -uo pipefail

CONFIG="${1:-browsers.json}"

if ! command -v jq &>/dev/null; then
    echo "Error: jq is required. Install with: apt-get install jq / brew install jq" >&2
    exit 1
fi

if [[ ! -f "$CONFIG" ]]; then
    echo "Error: config file not found: $CONFIG" >&2
    exit 1
fi

mapfile -t IMAGES < <(jq -r '.. | .image? // empty' "$CONFIG" | sort -u)

if [[ ${#IMAGES[@]} -eq 0 ]]; then
    echo "No images found in $CONFIG"
    exit 0
fi

echo "Pulling ${#IMAGES[@]} image(s) from $CONFIG ..."

pids=()
for img in "${IMAGES[@]}"; do
    echo "  → $img"
    docker pull "$img" &
    pids+=($!)
done

failed=0
for pid in "${pids[@]}"; do
    if ! wait "$pid"; then
        failed=$((failed + 1))
    fi
done

if [[ $failed -gt 0 ]]; then
    echo "Warning: $failed image(s) failed to pull." >&2
    exit 1
fi

echo "All images ready."
