#!/bin/sh
# Double-click installer for lss on macOS.
# Downloads the latest release, verifies its checksum, adds it to PATH, then opens the interface.
cd "$HOME" || exit 1
echo "正在安裝 lss（Let's Skills Sync）…"
echo
if [ -n "${LSS_INSTALLER:-}" ]; then
  sh "$LSS_INSTALLER"
else
  curl -fsSL https://raw.githubusercontent.com/letswritetw/lets-skill-sync/main/install.sh | sh
fi
status=$?
if [ "$status" -ne 0 ]; then
  echo
  echo "安裝失敗，請看上面的訊息。按 Return 關閉。"
  [ -n "${LSS_NO_LAUNCH:-}" ] || read -r _
  exit "$status"
fi
[ -n "${LSS_NO_LAUNCH:-}" ] && exit 0
echo
echo "正在用瀏覽器打開 lss。關掉這個終端機視窗就會停止。"
exec "${INSTALL_DIR:-$HOME/.local/bin}/lss" ui
