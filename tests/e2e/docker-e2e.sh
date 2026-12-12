#!/usr/bin/env bash
# Real end-to-end test on several Linux distributions using Docker.
# Run from the repo root inside WSL / Linux / macOS with Docker running:
#   tests/e2e/docker-e2e.sh                # all distros
#   tests/e2e/docker-e2e.sh ubuntu:24.04   # just one
set -u
cd "$(dirname "$0")/../.."
case "$(uname -m)" in x86_64|amd64) ARCH=amd64 ;; aarch64|arm64) ARCH=arm64 ;; *) echo "unsupported arch"; exit 1 ;; esac
mkdir -p dist
CGO_ENABLED=0 GOOS=linux GOARCH=$ARCH go build -o dist/ia-e2e ./cmd/ia || exit 1

IMAGES=("$@")
[ ${#IMAGES[@]} -eq 0 ] && IMAGES=(ubuntu:24.04 debian:12 fedora:40 alpine:3.20 archlinux:latest opensuse/leap:15.6)
failed=0
for img in "${IMAGES[@]}"; do
  echo "=============== $img ==============="
  if docker run --rm \
      -v "$PWD/dist/ia-e2e:/usr/local/bin/ia:ro" \
      -v "$PWD/tests/e2e/inside.sh:/inside.sh:ro" \
      "$img" sh /inside.sh; then
    echo ">> PASS $img"
  else
    echo ">> FAIL $img"; failed=$((failed+1))
  fi
done
echo "=============== $failed failed ==============="
[ $failed -eq 0 ]
