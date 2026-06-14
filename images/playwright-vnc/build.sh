#!/usr/bin/env bash
# Usage: ./build.sh <version> [distro]
#
# version  Playwright version, e.g. 1.48.0
# distro   Ubuntu codename: noble (24.04) | jammy (22.04) | focal (20.04)
#          Defaults to noble.
#
# Examples:
#   ./build.sh 1.48.0
#   ./build.sh 1.48.0 jammy
set -euo pipefail

VERSION=${1:?"Usage: ./build.sh <playwright-version> [distro]  e.g. ./build.sh 1.48.0 jammy"}
DISTRO=${2:-noble}
IMAGE="docker-session/playwright-vnc"
TAG="${IMAGE}:${VERSION}-${DISTRO}"

echo "Building ${TAG}  (playwright@${VERSION} on ${DISTRO}) ..."
docker build \
  --build-arg PW_VERSION="${VERSION}" \
  --build-arg PW_DISTRO="${DISTRO}" \
  -t "${TAG}" \
  "$(dirname "$0")"

echo ""
echo "Done: ${TAG}"
echo ""
echo "Add to browsers.json:"
cat <<EOF
    "${VERSION}-vnc": {
      "image": "${TAG}",
      "command": [],
      "port": "3000",
      "vnc_port": "5900"
    }
EOF
