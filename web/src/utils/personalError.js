const PERSONAL_ERROR_KEY = 'personal_session_error'

const CODE_MESSAGES = {
  personal_network_forbidden: {
    title: '当前网络来源未被允许',
    message: '当前设备所在网络不在可信访问范围内。可将本网络加入应用配置中的可信 IP/CIDR（VPN 可加入 100.64.0.0/10 等网段），或由管理员切换为「全部来源放行模式」后重试。'
  },
  personal_origin_rejected: {
    title: '访问来源或域名校验未通过',
    message: '当前访问域名或请求来源未被信任。若使用自定义域名直连，请在应用配置的「允许的域名或 Origin」中添加该域名；若通过飞牛手机 App / 网关访问，请在应用配置的「飞牛手机 App / 网关 WebView 可信来源主机」中填写应用日志记录的真实来源主机名（不含端口）。跨站请求与伪造转发头会被拒绝。'
  },
  personal_account_ambiguous: {
    title: '检测到多个账号，无法自动选择个人账号',
    message: '数据库中存在多个用户。请管理员通过 PERSONAL_USER_ID 指定个人账号并重启应用后重试。'
  },
  personal_account_unavailable: {
    title: '个人账号初始化异常',
    message: '个人账号不存在或已被禁用，请检查数据目录与账号状态后重试。'
  },
  personal_session_failed: {
    title: '个人会话创建失败',
    message: '服务端未能创建个人会话，请稍后重试或查看应用日志。'
  },
  personal_network_error: {
    title: '无法连接到服务',
    message: '无法连接笔记服务，请确认应用正在运行、网络与访问地址正常后重试。'
  },
  personal_server_error: {
    title: '服务暂时不可用',
    message: '服务端返回异常，请稍后重试。'
  }
}

function normalizeInfo (code, serverMessage = '', status = 0) {
  const known = CODE_MESSAGES[code] || CODE_MESSAGES.personal_server_error
  return {
    code: code || 'personal_server_error',
    title: known.title,
    message: known.message,
    detail: typeof serverMessage === 'string' ? serverMessage : '',
    status: status || 0,
    retryable: true
  }
}

export function classifyPersonalResponse (data, status = 0) {
  if (!data || typeof data !== 'object') {
    return normalizeInfo('personal_server_error', '', status)
  }
  if (data.code && CODE_MESSAGES[data.code]) {
    return normalizeInfo(data.code, data.error || '', status)
  }
  if (data.code) {
    return normalizeInfo(data.code, data.error || '', status)
  }
  if (status === 403 || data.personal_mode === true) {
    return normalizeInfo('personal_network_forbidden', data.error || '', status)
  }
  return normalizeInfo('personal_server_error', data.error || '', status)
}

export function classifyPersonalError (err) {
  const response = err?.response
  const data = response?.data
  if (data && typeof data === 'object' &&
      (data.code || data.error || data.personal_mode === true || data.enabled === false)) {
    return classifyPersonalResponse(data, response?.status || 0)
  }
  if (!response || err?.code === 'ERR_NETWORK' || err?.code === 'ECONNABORTED') {
    return normalizeInfo('personal_network_error', err?.message || '', 0)
  }
  return normalizeInfo('personal_server_error', data?.error || err?.message || '', response.status || 0)
}

export function savePersonalError (info) {
  try {
    sessionStorage.setItem(PERSONAL_ERROR_KEY, JSON.stringify(info))
  } catch { /* ignore */ }
}

export function readPersonalError () {
  try {
    const raw = sessionStorage.getItem(PERSONAL_ERROR_KEY)
    if (!raw) return null
    const parsed = JSON.parse(raw)
    return parsed && typeof parsed === 'object' ? parsed : null
  } catch {
    return null
  }
}

export function clearPersonalError () {
  try {
    sessionStorage.removeItem(PERSONAL_ERROR_KEY)
  } catch { /* ignore */ }
}
