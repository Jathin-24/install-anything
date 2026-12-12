#!/bin/sh
# Runs INSIDE a fresh container as root: full install/upgrade/uninstall of jq.
set -eu
export IA_HOME=/tmp/ia-home
if command -v pacman >/dev/null 2>&1; then pacman -Syu --noconfirm >/dev/null; fi   # Arch needs synced databases
ia version
ia scan
ia doctor
ia install jq --yes
jq --version
ia list | grep -q jq
ia install jq --yes | grep -q "already installed"
ia upgrade jq --yes
ia uninstall jq --yes
if command -v jq >/dev/null 2>&1; then echo "jq still installed"; exit 1; fi
echo "E2E OK on $(. /etc/os-release && echo "$PRETTY_NAME")"
