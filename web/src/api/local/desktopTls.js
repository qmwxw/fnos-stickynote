// desktopTls.js —— 2.7.3-1 Windows 桌面端自签 HTTPS 证书信任 Wails 绑定封装。
// 独立模块，避免污染既有 desktopApi 单测 mock 列表；仅在桌面桥可用时调用。

function bridge () {
  const s = typeof window !== 'undefined' && window.go && window.go.main && window.go.main.LocalService
  return s || null
}

async function callTlsBridge (fn, ...args) {
  const svc = bridge()
  if (!svc || typeof svc[fn] !== 'function') {
    throw new Error('DESKTOP_BRIDGE_UNAVAILABLE')
  }
  return svc[fn](...args)
}

export async function trustServerCert (baseURL, certInfo = {}) {
  return callTlsBridge(
    'TrustServerCert',
    String(baseURL || '').trim(),
    String(certInfo.fingerprint || '').trim(),
    String(certInfo.subject || '').trim(),
    String(certInfo.issuer || '').trim(),
    String(certInfo.not_before || '').trim(),
    String(certInfo.not_after || '').trim()
  )
}

export async function revokeTrustedCert (serverURL) {
  return callTlsBridge('RevokeTrustedCert', String(serverURL || '').trim())
}

export async function listTrustedCerts () {
  const list = await callTlsBridge('ListTrustedCerts')
  return Array.isArray(list) ? list : []
}

export async function clearAllTrustedCerts () {
  return callTlsBridge('ClearAllTrustedCerts')
}
