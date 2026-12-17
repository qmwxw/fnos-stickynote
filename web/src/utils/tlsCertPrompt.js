// tlsCertPrompt.js —— 2.7.3-1 Windows 客户端自签/异常 HTTPS 证书安全风险提示弹窗。
// 全部证书字段均通过 Vue h() 文本节点渲染（禁 dangerouslyUseHTMLString），防恶意证书 CN/SAN 注入 HTML。
import { h } from 'vue'
import { ElMessageBox } from 'element-plus'

function formatCertTime (raw) {
  const s = String(raw || '').trim()
  if (!s) return '未知'
  const d = new Date(s)
  if (Number.isNaN(d.getTime())) return s
  const pad = (n) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`
}

export function formatCertFingerprintShort (fp) {
  const s = String(fp || '').trim()
  if (s.length <= 32) return s
  return `${s.slice(0, 20)}…${s.slice(-11)}`
}

/**
 * 弹出自签/异常 HTTPS 证书安全风险确认框。
 * @param {object} certInfo Go 侧 CertVerifyError.Info() 返回的证书详情
 * @returns {Promise<boolean>} true=用户明确确认信任；false=取消或关闭
 */
export async function confirmUntrustedCert (certInfo = {}) {
  const changed = certInfo.changed === true
  const reasons = Array.isArray(certInfo.reasons) && certInfo.reasons.length
    ? certInfo.reasons
    : [certInfo.reason || '证书未通过系统安全校验']
  const sanList = [
    ...(Array.isArray(certInfo.dns_names) ? certInfo.dns_names : []),
    ...(Array.isArray(certInfo.ip_addresses) ? certInfo.ip_addresses : [])
  ].filter(Boolean)

  const rowStyle = { display: 'flex', gap: '8px', marginBottom: '6px', fontSize: '12.5px', lineHeight: '1.5' }
  const labelStyle = { color: 'var(--el-text-color-secondary, #64748b)', flexShrink: '0', width: '74px' }
  const valStyle = { color: 'var(--el-text-color-primary, #0f172a)', wordBreak: 'break-all', flex: '1' }

  const makeRow = (label, value, extraStyle = null) =>
    h('div', { style: rowStyle }, [
      h('span', { style: labelStyle }, label),
      h('span', { style: extraStyle ? { ...valStyle, ...extraStyle } : valStyle }, value || '—')
    ])

  const intro = changed
    ? '警告：该服务器本次返回的证书与本机此前信任的指纹不一致！如服务器并未更换证书，可能存在中间人窃听或篡改风险，请先与管理员核实证书指纹。'
    : '当前 HTTPS 服务器使用了系统未信任的证书（常见于自签名证书或内网反向代理）。继续连接前请确认该服务器归属可信并核对证书指纹，防范中间人窃听风险。'

  const rows = [
    makeRow('服务器地址', certInfo.host_port || '未知'),
    h('div', { style: rowStyle }, [
      h('span', { style: labelStyle }, '异常类型'),
      h(
        'div',
        { style: { ...valStyle, color: 'var(--el-color-danger, #dc2626)', fontWeight: '600' } },
        reasons.map((r) => h('div', null, `• ${r}`))
      )
    ]),
    makeRow('证书主体', sanList.length ? `${certInfo.subject || '—'}（SAN: ${sanList.join(', ')}）` : (certInfo.subject || '—')),
    makeRow('颁发机构', certInfo.issuer || '—'),
    makeRow('有效期', `${formatCertTime(certInfo.not_before)} 至 ${formatCertTime(certInfo.not_after)}`),
    makeRow('SHA-256 指纹', certInfo.fingerprint || '—', {
      fontFamily: 'Consolas, Monaco, monospace',
      fontSize: '12px',
      userSelect: 'text'
    })
  ]

  if (changed && certInfo.previous_fingerprint) {
    rows.push(
      makeRow('原信任指纹', certInfo.previous_fingerprint, {
        fontFamily: 'Consolas, Monaco, monospace',
        fontSize: '12px',
        color: 'var(--el-text-color-secondary, #64748b)',
        userSelect: 'text'
      })
    )
  }

  const content = h('div', { style: { textAlign: 'left' } }, [
    h('p', { style: { margin: '0 0 12px', fontSize: '13px', lineHeight: '1.6' } }, intro),
    h(
      'div',
      {
        style: {
          padding: '10px 12px',
          borderRadius: '8px',
          background: 'var(--el-fill-color-light, #f8fafc)',
          border: '1px solid var(--el-border-color-lighter, #e2e8f0)',
          marginBottom: '10px'
        }
      },
      rows
    ),
    h(
      'p',
      { style: { margin: '0', fontSize: '12px', color: 'var(--el-text-color-secondary, #64748b)', lineHeight: '1.5' } },
      '确认后仅对当前服务器的这张特定证书放行（按 SHA-256 指纹绑定）；后续可随时在「个人中心 → 账号与设备」撤销信任。'
    )
  ])

  try {
    await ElMessageBox.confirm(content, changed ? '警告：服务器证书已变更' : '服务器证书不受信任', {
      confirmButtonText: '信任此证书并继续登录',
      cancelButtonText: '取消',
      type: 'warning',
      confirmButtonClass: 'el-button--warning',
      distinguishCancelAndClose: true,
      autofocus: false,
      customStyle: { maxWidth: '520px' }
    })
    return true
  } catch {
    return false
  }
}
