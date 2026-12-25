#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"
cd "${ROOT_DIR}"

if [ $# -lt 1 ]; then
    CURRENT_VER=$(grep -E '^pkgver=' PKGBUILD | head -n1 | cut -d'=' -f2 | tr -d '[:space:]')
    echo "Usage: $0 <X.Y.Z> (current: ${CURRENT_VER})" >&2
    exit 1
fi

NEW_VER="$1"
if [[ ! "${NEW_VER}" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
    echo "ERROR: Version must be semver X.Y.Z (got: ${NEW_VER})" >&2
    exit 1
fi

if [ -n "$(git status --porcelain)" ]; then
    echo "ERROR: Git working tree is not clean. Commit or stash changes first." >&2
    git status -s >&2
    exit 1
fi

CURRENT_VER=$(grep -E '^pkgver=' PKGBUILD | head -n1 | cut -d'=' -f2 | tr -d '[:space:]')
echo "==> Preparing culina release v${CURRENT_VER} -> v${NEW_VER}"

echo "==> Running coverage gate (>= 95%)..."
make coverage

echo "==> Bumping version to ${NEW_VER}..."
sed -i -E "s/^const appVersion = \"[0-9]+\.[0-9]+\.[0-9]+\"/const appVersion = \"${NEW_VER}\"/" main.go
sed -i -E "s/^pkgver=.*/pkgver=${NEW_VER}/" PKGBUILD
sed -i -E "s/^pkgrel=.*/pkgrel=1/" PKGBUILD
sed -i -E "s/^  \"version\": \"[0-9]+\.[0-9]+\.[0-9]+\",/  \"version\": \"${NEW_VER}\",/" frontend/package.json
npm --prefix frontend install --package-lock-only --no-audit --no-fund >/dev/null

git add main.go PKGBUILD frontend/package.json frontend/package-lock.json
git commit -m "chore(release): bump version to ${NEW_VER}"
git push origin main

echo "==> Creating and pushing immutable tag v${NEW_VER}..."
git tag -a "v${NEW_VER}" -m "Release v${NEW_VER}"
git push origin "v${NEW_VER}"

sleep 3
TAG_URL="https://github.com/chrisfair/culina/archive/refs/tags/v${NEW_VER}.tar.gz"
SUM=$(curl -fsSL --retry 5 --retry-delay 2 "${TAG_URL}" | sha256sum | awk '{print $1}')
if [ -z "${SUM}" ] || [ "${#SUM}" -ne 64 ]; then
    echo "ERROR: Failed to fetch valid SHA256 from ${TAG_URL}" >&2
    exit 1
fi
echo "==> Live tarball SHA256: ${SUM}"

sed -i -E "s/sha256sums=\('[^']+'\)/sha256sums=('${SUM}')/" PKGBUILD
makepkg --printsrcinfo > .SRCINFO

git add PKGBUILD .SRCINFO
git commit -m "chore(aur): update sha256sum and .SRCINFO for v${NEW_VER}"
git push origin main

echo "==> Verifying with makepkg and pushing to AUR..."
./scripts/push-aur.sh

if command -v gh >/dev/null 2>&1; then
    PKG_FILE=$(find /tmp/aur-culina -maxdepth 1 -name "culina-${NEW_VER}-*.pkg.tar*" -print -quit || true)
    echo "==> Publishing GitHub release v${NEW_VER}..."
    gh release view "v${NEW_VER}" >/dev/null 2>&1 || gh release create "v${NEW_VER}" --title "culina v${NEW_VER}" --generate-notes || true
    if [ -n "${PKG_FILE}" ]; then
        gh release upload "v${NEW_VER}" "${PKG_FILE}" --clobber
    fi
fi

rm -rf /tmp/aur-culina
echo "==> Released culina v${NEW_VER} to GitHub and AUR."
