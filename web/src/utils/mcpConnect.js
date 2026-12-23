import { detectBase } from './appBase'

export const MCP_ENDPOINT_KIND_TEXT = {
  current: '当前访问地址',
  lan: '局域网地址',
  vpn: 'VPN / 异地组网地址',
  fnos_gateway: '飞牛网关 / FN Connect 地址',
  custom_domain: '自定义域名地址',
  manual: '手动补充地址',
  browser: '当前访问地址'
}

export function normalizeMcpUrl(raw) {
  const value = String(raw || '').trim()
  if (!value) return ''
  return value.replace(/\/+$/, '')
}

export function browserMcpHref(loc = typeof window !== 'undefined' ? window.location : null, base) {
  if (!loc || !loc.origin || loc.origin === 'null') return ''
  const prefix = typeof base === 'string' ? base.replace(/\/+$/, '') : detectBase()
  return normalizeMcpUrl(`${loc.origin}${prefix}/mcp`)
}

// Merges the browser-visible address only when it is actually observed. LAN/VPN/gateway
// addresses come from the backend probe or admin manual fallback, never from guesses.
export function mergeMcpEndpoints(status, loc = typeof window !== 'undefined' ? window.location : null, base) {
  const list = Array.isArray(status?.endpoints) ? status.endpoints.map(ep => ({ ...ep })) : []
  const seen = new Set(list.map(ep => normalizeMcpUrl(ep.url)))
  const href = browserMcpHref(loc, base)
  if (href && !seen.has(href)) {
    list.unshift({
      url: href,
      kind: 'browser',
      label: MCP_ENDPOINT_KIND_TEXT.browser,
      source: 'browser',
      current: true,
      detail: '来自当前浏览器地址栏'
    })
  }
  return list.map(ep => ({
    ...ep,
    url: normalizeMcpUrl(ep.url),
    kindText: ep.label || MCP_ENDPOINT_KIND_TEXT[ep.kind] || 'MCP 地址'
  }))
}

export function preferredMcpEndpointUrl(status, endpoints = []) {
  const current = normalizeMcpUrl(status?.current_url)
  if (current) return current
  const currentEp = endpoints.find(ep => ep.current)
  if (currentEp) return currentEp.url
  return endpoints[0]?.url || ''
}

export function buildClientSnippets(url) {
  const endpoint = normalizeMcpUrl(url) || 'http://<你的访问地址>/mcp'
  const jsonUrl = JSON.stringify(endpoint)
  const mcpServersJson = `{\n  "mcpServers": {\n    "stickynote-personal": {\n      "url": ${jsonUrl}\n    }\n  }\n}`
  return [
    {
      id: 'codeg',
      name: 'Codeg',
      filename: 'mcp.json',
      hint: '将 Streamable HTTP 地址加入 Codeg 的 MCP 服务配置（mcpServers）。',
      code: mcpServersJson
    },
    {
      id: 'claude-code',
      name: 'Claude Code',
      filename: '终端命令 / .mcp.json',
      hint: '个人模式无需 API Key 或 Token；可直接运行命令或写入项目 .mcp.json。',
      code: `claude mcp add --transport http stickynote-personal ${endpoint}\n\n# 或写入 .mcp.json：\n${mcpServersJson}`
    },
    {
      id: 'codex',
      name: 'Codex',
      filename: '~/.codex/config.toml',
      hint: '在 Codex 配置文件中追加 Streamable HTTP MCP 服务。',
      code: `[mcp_servers.stickynote-personal]\nurl = ${jsonUrl}`
    },
    {
      id: 'cursor',
      name: 'Cursor',
      filename: '.cursor/mcp.json',
      hint: '在项目或全局 .cursor/mcp.json 中添加服务地址。',
      code: mcpServersJson
    }
  ]
}

export function mcpLogResultText(result) {
  const map = {
    success: '成功',
    tool_error: '工具执行失败',
    rpc_error: '协议错误',
    invalid_params: '参数无效',
    unknown_tool: '未知工具',
    readonly_denied: '只读已拒绝',
    unknown_method: '未知方法',
    notification: '通知'
  }
  return map[result] || result || '未知'
}
