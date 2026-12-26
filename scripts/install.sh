#!/bin/sh
# The released copy contains the exact SHA-256 of the accompanying archive.
set -eu
# The HarmonyOS shared home uses a mapped owner and the shared file group.
# Preserve group access on newly created temporary directories.
umask 007
test "$(uname -m)" = aarch64 || { echo "需要 HarmonyOS PC ARM64" >&2; exit 1; }
root=${HARMONYGET_HOME:-"$HOME/.harmonyget"}
case "$root" in /*) ;; *) echo '请选择绝对路径' >&2; exit 1;; esac
case "$root" in /|*:* ) echo '无效的安装路径' >&2; exit 1;; esac
version=0.1.4
digest=ARCHIVE_DIGEST
test "${#digest}" -eq 64 || { echo '请使用 GitHub Release 中的 install.sh' >&2; exit 1; }
mkdir -p "$root"
work=$(mktemp -d "$root/.bootstrap.XXXXXXXX")
trap 'rm -rf "$work"' EXIT
trap 'exit 1' HUP INT TERM
cd "$work"
asset="HarmonyGet-$version-harmonyos-arm64.tar.gz"
curl -fsSL --retry 2 --proto '=https' --proto-redir '=https' "https://github.com/HanversionOvO/HarmonyGet/releases/download/v$version/$asset" -o "$asset"
actual=$(sha256sum "$asset")
test "${actual%% *}" = "$digest" || { echo '下载校验失败' >&2; exit 1; }
tar -xzf "$asset"
chmod 755 bin/harmonyget libexec/hg-sign
test "$(bin/harmonyget --version)" = "$version"
mkdir -p "$root/bin" "$root/libexec" "$root/licenses"
cp licenses/*.txt "$root/licenses/"
mv -f libexec/hg-sign "$root/libexec/hg-sign"
mv -f bin/harmonyget "$root/bin/harmonyget"
printf 'HarmonyGet %s 已安装在 %s/bin\n' "$version" "$root"
printf '%s\n' '当前终端可用 eval "$("${HARMONYGET_HOME:-$HOME/.harmonyget}/bin/harmonyget" shellenv)" 启用'
