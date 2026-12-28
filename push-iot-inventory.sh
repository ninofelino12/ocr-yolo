#!/usr/bin/env bash
set -euo pipefail

# Jalankan dari root project.
cd "$(dirname "$0")"

BRANCH="${BRANCH:-main}"
MESSAGE="${1:-chore: update iot-inventory}"

git add iot-inventory run-iot-inventory.sh push-iot-inventory.sh

if git diff --cached --quiet; then
  echo "Tidak ada perubahan untuk di-commit."
else
  git commit -m "$MESSAGE"
fi

git push origin "$BRANCH"
echo "Push selesai."
