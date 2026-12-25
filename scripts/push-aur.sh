#!/usr/bin/env bash
set -euo pipefail

AUR_REPO="ssh://aur@aur.archlinux.org/culina.git"
CLONE_DIR="/tmp/aur-culina"
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"

cd "${ROOT_DIR}"

VERSION=$(grep -E '^pkgver=' PKGBUILD | head -n1 | cut -d'=' -f2 | tr -d '[:space:]')

echo "==> Pushing culina v${VERSION} to AUR (${AUR_REPO})..."

if [ -n "$(git status --porcelain)" ]; then
    echo "ERROR: Git working directory is not clean. Commit or stash changes first." >&2
    exit 1
fi

if ! git rev-parse "v${VERSION}" >/dev/null 2>&1; then
    echo "ERROR: Tag v${VERSION} does not exist locally." >&2
    exit 1
fi

TAG_URL="https://github.com/chrisfair/culina/archive/refs/tags/v${VERSION}.tar.gz"
SUM=$(curl -fsSL --retry 5 --retry-delay 2 "${TAG_URL}" | sha256sum | awk '{print $1}')

if [ -z "${SUM}" ] || [ "${#SUM}" -ne 64 ]; then
    echo "ERROR: Failed to download or calculate sha256 for ${TAG_URL}" >&2
    exit 1
fi

echo "==> Live tarball SHA256: ${SUM}"
sed -i -E "s/sha256sums=\('[^']+'\)/sha256sums=('${SUM}')/" PKGBUILD

makepkg --printsrcinfo > .SRCINFO

if [ -n "$(git status --porcelain PKGBUILD .SRCINFO)" ]; then
    git add PKGBUILD .SRCINFO
    git commit -m "chore(aur): update sha256sum and .SRCINFO for v${VERSION}"
    git push origin main
fi

if [ ! -d "${CLONE_DIR}/.git" ]; then
    rm -rf "${CLONE_DIR}"
    git clone "${AUR_REPO}" "${CLONE_DIR}"
else
    git -C "${CLONE_DIR}" fetch origin
    if git -C "${CLONE_DIR}" rev-parse origin/master >/dev/null 2>&1; then
        git -C "${CLONE_DIR}" reset --hard origin/master
    fi
fi

# AUR requires pushing to the master branch.
git -C "${CLONE_DIR}" checkout -B master

cp PKGBUILD "${CLONE_DIR}/PKGBUILD"
cp .SRCINFO "${CLONE_DIR}/.SRCINFO"

echo "==> Verifying package integrity with makepkg..."
(cd "${CLONE_DIR}" && makepkg -f -C --noconfirm)

git -C "${CLONE_DIR}" add PKGBUILD .SRCINFO
if [ -n "$(git -C "${CLONE_DIR}" diff --cached --name-only)" ]; then
    if git -C "${CLONE_DIR}" rev-parse HEAD >/dev/null 2>&1; then
        git -C "${CLONE_DIR}" commit -m "Update to v${VERSION}"
    else
        git -C "${CLONE_DIR}" commit -m "Initial import: culina v${VERSION}"
    fi
    git -C "${CLONE_DIR}" push origin master
    echo "==> Successfully pushed culina v${VERSION} to AUR"
else
    echo "==> AUR package is already up to date with v${VERSION}"
fi
