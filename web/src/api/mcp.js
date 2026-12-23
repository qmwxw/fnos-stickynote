import api from './request'

export function getMCPStatus() {
  return api.get('/mcp/status')
}

export function updateMCPConfig(payload) {
  return api.put('/mcp/config', payload)
}

export function testMCPConnection(target = '') {
  return api.post('/mcp/test', target ? { target } : {})
}

export function getMCPCallLogs(params = {}) {
  return api.get('/mcp/logs', { params })
}

export function clearMCPCallLogs() {
  return api.delete('/mcp/logs')
}
