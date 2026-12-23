#!/bin/bash
# 个人版网络访问配置持久化辅助函数（由 install_callback / config_callback / upgrade_callback 引用）。
# 使用应用二进制的 write-personal-network 子命令完成严格校验与原子替换，
# 校验失败时保留原有配置与原进程。

personal_network_config_path() {
  printf '%s/data/personal-network.json' "${TRIM_PKGVAR}"
}

write_personal_network_config() {
  local bin="${TRIM_APPDEST}/server/sticky-note"
  local dest
  dest="$(personal_network_config_path)"
  if [ ! -x "${bin}" ]; then
    echo "错误：找不到应用二进制 ${bin}，无法保存网络访问配置" >&2
    return 1
  fi

  local args=(write-personal-network "${dest}" --mode "${wizard_personal_network_mode:-trusted}")
  if [ -n "${wizard_personal_trusted_cidrs:-}" ]; then
    args+=(--trusted-cidrs "${wizard_personal_trusted_cidrs}")
  fi
  if [ -n "${wizard_personal_allowed_origins:-}" ]; then
    args+=(--allowed-origins "${wizard_personal_allowed_origins}")
  fi
  if [ -n "${wizard_personal_trusted_proxies:-}" ]; then
    args+=(--trusted-proxies "${wizard_personal_trusted_proxies}")
  fi
  if [ -n "${wizard_personal_trusted_gateway_origins:-}" ]; then
    args+=(--trusted-gateway-origins "${wizard_personal_trusted_gateway_origins}")
  fi
  local lb="${wizard_personal_allow_loopback:-false}"
  case "${lb,,}" in
    1|true|yes|on) args+=(--allow-loopback=true) ;;
    *) args+=(--allow-loopback=false) ;;
  esac

  if ! "${bin}" "${args[@]}" >/dev/null; then
    echo "错误：网络访问配置校验或写入失败，已保留原配置" >&2
    return 1
  fi
  chmod 600 "${dest}" 2>/dev/null || true
  return 0
}
