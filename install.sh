#!/usr/bin/env bash
# Keep stdin attached to the terminal for the interactive setup.
set -euo pipefail
version=v0.2.0
repo=https://github.com/StixHub/omniquota
if [[ -e omniquota || -L omniquota ]]; then
  echo 'The omniquota path already exists. Run bash setup.sh inside your trusted checkout or start in an empty directory.' >&2
  exit 1
fi
git clone --depth 1 --branch "$version" --single-branch "$repo.git" omniquota
cd omniquota
unset OMNIQUOTA_IMAGE_DIGEST
digest=$(curl -fsSL --max-time 15 "$repo/releases/download/$version/image.txt" 2>/dev/null || true)
if [[ $digest =~ ^sha256:[a-f0-9]{64}$ ]]; then
  export OMNIQUOTA_IMAGE_DIGEST="$digest"
fi
exec bash ./setup.sh
