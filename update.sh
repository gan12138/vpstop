#!/usr/bin/env bash
set -euo pipefail

REPO="gan12138/vpstop"
BIN_NAME="chachanide"
INSTALL_DIR="${CHACHANIDE_DIR:-/usr/local/bin}"
TARGET_VERSION=""
FORCE=0
USER_MODE=0

usage() {
  cat <<'EOF'
chachanide 一鍵安裝 / 更新腳本 (One-click installer & updater)

用法 (Usage):
  curl -fsSL https://raw.githubusercontent.com/gan12138/vpstop/main/update.sh | bash
  curl -fsSL https://raw.githubusercontent.com/gan12138/vpstop/main/update.sh | bash -s -- [選項]

選項 (Options):
  --user              安裝至 ~/.local/bin（無需 root / sudo）
  --version <vX.Y.Z>  指定安裝特定版本（例如 v0.2.0）
  --force             即使已是最新版本仍強制重新下載覆蓋
  -h, --help          顯示此說明
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --user)
      USER_MODE=1
      INSTALL_DIR="${HOME}/.local/bin"
      shift
      ;;
    --version)
      if [[ $# -lt 2 ]]; then
        echo "錯誤: --version 需要指定版本號（例如 v0.2.0）" >&2
        exit 1
      fi
      TARGET_VERSION="$2"
      shift 2
      ;;
    --force)
      FORCE=1
      shift
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "未知參數: $1" >&2
      usage
      exit 1
      ;;
  esac
done

OS="$(uname -s)"
if [[ "$OS" != "Linux" ]]; then
  echo "此腳本僅適用於 Linux（目前系統: ${OS}）。" >&2
  echo "Windows 請直接從 Releases 下載 chachanide-windows-amd64.exe：" >&2
  echo "  https://github.com/${REPO}/releases/latest" >&2
  exit 1
fi

RAW_ARCH="$(uname -m)"
case "$RAW_ARCH" in
  x86_64|amd64)
    ARCH="amd64"
    ;;
  aarch64|arm64)
    ARCH="arm64"
    ;;
  *)
    echo "不支援的 CPU 架構: ${RAW_ARCH}（目前支援 amd64 / arm64）" >&2
    exit 1
    ;;
esac

if command -v curl >/dev/null 2>&1; then
  DOWNLOADER="curl"
elif command -v wget >/dev/null 2>&1; then
  DOWNLOADER="wget"
else
  echo "錯誤: 找不到 curl 或 wget，請先安裝其中之一。" >&2
  exit 1
fi

fetch_text() {
  local url="$1"
  if [[ "$DOWNLOADER" == "curl" ]]; then
    curl -fsSL --connect-timeout 10 "$url"
  else
    wget -qO- --timeout=10 "$url"
  fi
}

download_file() {
  local url="$1"
  local out="$2"
  if [[ "$DOWNLOADER" == "curl" ]]; then
    curl -fL --progress-bar --connect-timeout 15 "$url" -o "$out"
  else
    wget -q --show-progress --timeout=15 "$url" -O "$out"
  fi
}

INSTALL_PATH="${INSTALL_DIR}/${BIN_NAME}"
CURRENT_VER=""
if [[ -x "$INSTALL_PATH" ]]; then
  CURRENT_VER="$("$INSTALL_PATH" --version 2>/dev/null | awk '{print $2}' || true)"
elif command -v "$BIN_NAME" >/dev/null 2>&1; then
  EXISTING="$(command -v "$BIN_NAME")"
  CURRENT_VER="$("$EXISTING" --version 2>/dev/null | awk '{print $2}' || true)"
fi

LATEST_TAG="$TARGET_VERSION"
if [[ -z "$LATEST_TAG" ]]; then
  echo "正在查詢 ${REPO} 最新版本..."
  API_JSON="$(fetch_text "https://api.github.com/repos/${REPO}/releases/latest" 2>/dev/null || true)"
  if [[ -n "$API_JSON" ]]; then
    LATEST_TAG="$(printf '%s\n' "$API_JSON" | grep -m1 '"tag_name"' | sed -E 's/.*"tag_name"[[:space:]]*:[[:space:]]*"([^"]+)".*/\1/' || true)"
  fi
fi

if [[ -n "$LATEST_TAG" && -n "$CURRENT_VER" && "$FORCE" -eq 0 ]]; then
  if [[ "$CURRENT_VER" == "$LATEST_TAG" || "v${CURRENT_VER#v}" == "v${LATEST_TAG#v}" ]]; then
    echo "chachanide 已是最新版本 (${CURRENT_VER})，無需更新。（如需重裝請加 --force）"
    exit 0
  fi
fi

ASSET_NAME="chachanide-linux-${ARCH}"
if [[ -n "$LATEST_TAG" ]]; then
  BASE_URL="https://github.com/${REPO}/releases/download/${LATEST_TAG}"
  echo "準備下載 ${BIN_NAME} ${LATEST_TAG} (linux/${ARCH})..."
else
  BASE_URL="https://github.com/${REPO}/releases/latest/download"
  echo "準備下載 ${BIN_NAME} latest (linux/${ARCH})..."
fi

TMP_DIR="$(mktemp -d)"
trap 'rm -rf "$TMP_DIR"' EXIT

TMP_BIN="${TMP_DIR}/${ASSET_NAME}"
TMP_SUM="${TMP_DIR}/checksums.txt"

download_file "${BASE_URL}/${ASSET_NAME}" "$TMP_BIN"

if [[ ! -s "$TMP_BIN" ]]; then
  echo "錯誤: 下載的檔案為空，請稍後重試。" >&2
  exit 1
fi

# 若有 sha256sum 則自動驗證校驗碼
if command -v sha256sum >/dev/null 2>&1; then
  if fetch_text "${BASE_URL}/checksums.txt" > "$TMP_SUM" 2>/dev/null && grep -q "${ASSET_NAME}" "$TMP_SUM"; then
    EXPECTED_HASH="$(grep "${ASSET_NAME}" "$TMP_SUM" | awk '{print $1}' | head -n1)"
    ACTUAL_HASH="$(sha256sum "$TMP_BIN" | awk '{print $1}')"
    if [[ -n "$EXPECTED_HASH" && "$EXPECTED_HASH" != "$ACTUAL_HASH" ]]; then
      echo "錯誤: SHA-256 校驗失敗！預期 ${EXPECTED_HASH}，實際 ${ACTUAL_HASH}" >&2
      exit 1
    fi
    echo "SHA-256 校驗通過。"
  fi
fi

chmod +x "$TMP_BIN"

NEED_SUDO=0
if [[ "$USER_MODE" -eq 0 ]]; then
  if [[ -d "$INSTALL_DIR" && ! -w "$INSTALL_DIR" ]] || [[ ! -d "$INSTALL_DIR" && "$(id -u)" -ne 0 ]]; then
    if command -v sudo >/dev/null 2>&1; then
      NEED_SUDO=1
    else
      echo "提示: 無權限寫入 ${INSTALL_DIR} 且未安裝 sudo，自動改為安裝至 ${HOME}/.local/bin"
      INSTALL_DIR="${HOME}/.local/bin"
      INSTALL_PATH="${INSTALL_DIR}/${BIN_NAME}"
    fi
  fi
fi

if [[ "$NEED_SUDO" -eq 1 ]]; then
  sudo mkdir -p "$INSTALL_DIR"
  sudo install -m 0755 "$TMP_BIN" "${INSTALL_PATH}.tmp"
  sudo mv -f "${INSTALL_PATH}.tmp" "$INSTALL_PATH"
else
  mkdir -p "$INSTALL_DIR"
  cp "$TMP_BIN" "${INSTALL_PATH}.tmp"
  chmod 0755 "${INSTALL_PATH}.tmp"
  mv -f "${INSTALL_PATH}.tmp" "$INSTALL_PATH"
fi

NEW_VER="$("$INSTALL_PATH" --version 2>/dev/null | awk '{print $2}' || echo "${LATEST_TAG:-unknown}")"
if [[ -n "$CURRENT_VER" ]]; then
  echo "更新完成: ${CURRENT_VER} -> ${NEW_VER} (${INSTALL_PATH})"
else
  echo "安裝完成: ${BIN_NAME} ${NEW_VER} (${INSTALL_PATH})"
fi

if [[ ":${PATH}:" != *":${INSTALL_DIR}:"* ]]; then
  echo "提示: 請將 ${INSTALL_DIR} 加入 PATH，例如："
  echo "  export PATH=\"${INSTALL_DIR}:\$PATH\""
fi
