#!/usr/bin/env bash
set -euo pipefail

if [ "$#" -ne 4 ]; then
  echo "Usage: $0 <version> <arch: x86_64|aarch64> <binary_path> <output_spk>" >&2
  exit 2
fi

VERSION="$1"
ARCH="$2"
BIN_PATH="$3"
OUT_SPK="$4"

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/../.." && pwd)"
WORK_DIR="$(mktemp -d)"
trap 'rm -rf "${WORK_DIR}"' EXIT

PKG_DIR="${WORK_DIR}/pkg"
SPK_DIR="${WORK_DIR}/spk"
mkdir -p "${PKG_DIR}/bin" "${PKG_DIR}/etc" "${PKG_DIR}/ui/images" "${SPK_DIR}/conf" "${SPK_DIR}/scripts"

# 1. Populate package.tgz contents (installed under /var/packages/avdc/target)
cp "${BIN_PATH}" "${PKG_DIR}/bin/avdc"
chmod 755 "${PKG_DIR}/bin/avdc"

cp "${REPO_ROOT}/config.ini" "${PKG_DIR}/etc/config.ini.default"
cp "${SCRIPT_DIR}/ui/config" "${PKG_DIR}/ui/config"
cp "${SCRIPT_DIR}/icons/PACKAGE_ICON.PNG" "${PKG_DIR}/ui/images/avdc_64.png"
cp "${SCRIPT_DIR}/icons/PACKAGE_ICON_256.PNG" "${PKG_DIR}/ui/images/avdc_256.png"

# Ensure LF line endings on config/ui files
sed -i 's/\r$//' "${PKG_DIR}/ui/config"

tar -czf "${SPK_DIR}/package.tgz" -C "${PKG_DIR}" .
EXTRACT_SIZE="$(du -sk "${PKG_DIR}" | awk '{print $1}')"

# 2. Populate top-level SPK metadata, conf, scripts, and icons
cp "${SCRIPT_DIR}/conf/privilege" "${SPK_DIR}/conf/privilege"
sed -i 's/\r$//' "${SPK_DIR}/conf/privilege"

for f in start-stop-status preinst postinst preuninst postuninst preupgrade postupgrade; do
  cp "${SCRIPT_DIR}/scripts/${f}" "${SPK_DIR}/scripts/${f}"
  sed -i 's/\r$//' "${SPK_DIR}/scripts/${f}"
  chmod 755 "${SPK_DIR}/scripts/${f}"
done

cp "${SCRIPT_DIR}/icons/PACKAGE_ICON.PNG" "${SPK_DIR}/PACKAGE_ICON.PNG"
cp "${SCRIPT_DIR}/icons/PACKAGE_ICON_256.PNG" "${SPK_DIR}/PACKAGE_ICON_256.PNG"

cat > "${SPK_DIR}/INFO" <<EOF
package="avdc"
version="${VERSION}-1"
os_min_ver="7.0-40000"
description="AVDC (Go) - Local media metadata scraper, artwork cropper, NFO generator, and WebUI media browser."
description_chs="AVDC (Go 独立版) - 本地影片元数据刮削、封面裁切水印、NFO 生成与媒体库浏览器。支持 WebUI 自定义代理与自动读取群晖 DSM 系统代理。"
displayname="AVDC"
arch="${ARCH}"
maintainer="chriscainx"
maintainer_url="https://github.com/chriscainx/AVDC"
distributor="chriscainx"
distributor_url="https://github.com/chriscainx/AVDC"
dsmuidir="ui"
dsmappname="SYNO.SDS.AVDC"
adminprotocol="http"
adminport="18080"
adminurl="/"
startable="yes"
silent_install="yes"
silent_upgrade="yes"
silent_uninstall="yes"
extractsize="${EXTRACT_SIZE}"
EOF

# 3. Create final uncompressed tar archive (.spk)
OUT_DIR="$(dirname "${OUT_SPK}")"
mkdir -p "${OUT_DIR}"
OUT_ABS="$(cd "${OUT_DIR}" && pwd)/$(basename "${OUT_SPK}")"
tar -cf "${OUT_ABS}" -C "${SPK_DIR}" .
echo "Built Synology DSM 7 SPK: ${OUT_ABS} (arch=${ARCH}, extractsize=${EXTRACT_SIZE}KB)"
