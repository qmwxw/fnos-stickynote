#!/bin/bash
# build-fnpack.sh — 个人笔记 FPK 组包入口（Linux / macOS / Windows 通用）
# 组包核心逻辑位于 scripts/pack-fpk.sh（本地与 CI 单一事实源），
# 本脚本负责解析官方 fnpack CLI、按架构循环并产出独立个人版 FPK。
# 源 fnpack/manifest 不再备份/恢复——组包在临时 stage 内改副本，源树零改动
# （取代 v21.57 的 manifest.bak 环节，同时消除 .bak 被 cp -r 带进 fpk 的隐患）。

set -e

PROJECT_DIR="$( cd "$( dirname "${BASH_SOURCE[0]}" )/.." && pwd )"
cd "$PROJECT_DIR"

# fnpack CLI：优先由环境变量 FNPACK 指定，其次 PATH，最后兼容本地隔离安装目录。
if [ -z "${FNPACK:-}" ]; then
    for cand in "$(command -v fnpack 2>/dev/null || true)" \
                "$HOME/.workbuddy/binaries/fnpack/fnpack" \
                "$HOME/.workbuddy/binaries/fnpack/fnpack.exe"; do
        if [ -n "$cand" ] && [ -f "$cand" ]; then
            FNPACK="$cand"
            break
        fi
    done
fi
if [ -z "${FNPACK:-}" ]; then
    echo "❌ 未找到 fnpack CLI（请安装官方 fnpack 并加入 PATH，或用 FNPACK=/path/to/fnpack 指定；文档：developer.fnnas.com/docs/cli/fnpack/）" >&2
    exit 1
fi
if command -v cygpath >/dev/null 2>&1 && printf '%s' "${FNPACK}" | grep -qi '\.exe$'; then
    FNPACK="$(cygpath -u "${FNPACK}")"
fi
[ -f "${FNPACK}" ] || { echo "❌ 未找到 fnpack CLI：${FNPACK}（下载：developer.fnnas.com/docs/cli/fnpack/）" >&2; exit 1; }
chmod +x "${FNPACK}" 2>/dev/null || true

VERSION=$(cat VERSION)
[ -z "$VERSION" ] && echo "❌ 无法获取版本号" && exit 1

APP_NAME="sticky-note"
# 内部二进制名保持 sticky-note（与 fnpack/cmd/main 启动路径一致）；FPK 包标识取自
# manifest.appname（stickynote-personal），产物文件名以 FPK_NAME 为准。
FPK_NAME="$(sed -n 's/^appname[[:space:]]*=[[:space:]]*//p' "${PROJECT_DIR}/fnpack/manifest" | tr -d '[:space:]')"
RELEASE_DIR="release/v${VERSION}"

echo "============================================"
echo "  飞牛 fnOS 打包 v${VERSION}"
echo "============================================"


echo ""
# 飞牛商店上架双架构构建（amd64 + arm64）；可按需通过 FNPACK_ARCHS="amd64" 覆盖
# 签名：默认使用 fnpack 已导入的开发者证书；也可设置 FNPACK_KEY/FNPACK_CERT，
# 或设置 FNPACK_NOSIGN=1 生成用于本地安装验证的未签名候选包（不可提交商店）。
ARCHS="${FNPACK_ARCHS:-amd64 arm64}"
for a in ${ARCHS}; do
    case "$a" in
        amd64) build_arch="amd64"; build_platform="x86"; build_label="fnos-amd64" ;;
        arm64) build_arch="arm64"; build_platform="arm"; build_label="fnos-arm64" ;;
        *)     echo "❌ 未知架构: $a（仅支持 amd64、arm64）" >&2; exit 1 ;;
    esac
    [ -d "${RELEASE_DIR}/${APP_NAME}-${VERSION}-linux-${build_arch}" ] || { echo "❌ 缺少 ${RELEASE_DIR}/${APP_NAME}-${VERSION}-linux-${build_arch}，请先运行 ./scripts/build-all.sh" >&2; exit 1; }
    echo -n "  📦 ${build_label}.fpk... "
    ARCH="$build_arch" PLATFORM="$build_platform" LABEL="$build_label" \
    VERSION="$VERSION" APP_NAME="$APP_NAME" FPK_NAME="$FPK_NAME" \
    RELEASE_DIR="$RELEASE_DIR" SRC_ROOT="$PROJECT_DIR" \
    FNPACK="${FNPACK}" FNPACK_NOSIGN="${FNPACK_NOSIGN:-0}" \
    FNPACK_KEY="${FNPACK_KEY:-}" FNPACK_CERT="${FNPACK_CERT:-}" \
        bash scripts/pack-fpk.sh || { echo ""; echo "❌ fpk 组包/校验失败，中止发布" >&2; exit 1; }
done

echo ""
echo "✅ 完成!"
ls -lh "${RELEASE_DIR}"/*.fpk | awk '{print "  " $NF " (" $5 ")"}'
