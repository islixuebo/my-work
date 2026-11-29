import type { Sprint, Issue, ReconcileResult, JiraConfig, TestResult, AIConfig, TestAIResult, ReportResult, HomeSummary, RelatedProject, TransitionInfo, Meeting, AIOverview, AIAccount, AIPerson, AILink, AIUsage, AIUnlockResult, AICallLog, AIBalanceInfo, Release, User, AIPrice, AIOutput, Credential, CredOptions, SineConfig, SineDbConfig, SineDashboard, SineRisk } from '../types'

const BROWSE = 'https://idv-jira.tcl.com/browse'
let syncInFlight: Promise<{ ok: boolean; updated: number; full: boolean }> | null = null
let lastSyncAt = 0

const AUTH_KEY = 'authToken'
export const getToken = () => localStorage.getItem(AUTH_KEY) || ''
export function setToken(t: string) {
  if (t) localStorage.setItem(AUTH_KEY, t)
  else localStorage.removeItem(AUTH_KEY)
}
export function onUnauthorized(fn: () => void) {
  window.addEventListener('auth:unauthorized', fn)
  return () => window.removeEventListener('auth:unauthorized', fn)
}

const authFetchRaw = (path: string, init?: RequestInit) => fetch(path, init)

// 应用挂载在 /opera 下：所有 /api/* 请求走 /opera/api/*。
const APP_BASE = '/opera'
const apiPath = (path: string) => path.startsWith('/api/') ? APP_BASE + path : path

// 统一注入 token；401 时清理令牌并广播，由 App 跳登录页。
async function authFetch(path: string, init?: RequestInit): Promise<Response> {
  const url = apiPath(path)
  const headers = new Headers(init?.headers)
  const t = getToken()
  if (t && path.startsWith('/api/')) headers.set('Authorization', 'Bearer ' + t)
  const r = await authFetchRaw(url, { ...init, headers })
  if (r.status === 401 && path.startsWith('/api/') && path !== '/api/auth/login') {
    setToken('')
    window.dispatchEvent(new Event('auth:unauthorized'))
  }
  return r
}

// 非 JSON 响应（如旧服务的 404 文本、网关 HTML）给出可读错误，避免 JSON.parse 报 position N。
async function parseJSON<T>(r: Response): Promise<T> {
  const text = await r.text()
  const type = r.headers.get('content-type') || ''
  if (!type.includes('json')) {
    const preview = text.trim().slice(0, 120) || '(空响应)'
    throw new Error(`服务返回非 JSON（HTTP ${r.status}）：${preview}`)
  }
  try {
    return JSON.parse(text) as T
  } catch {
    throw new Error(`服务返回无效 JSON（HTTP ${r.status}）：${text.trim().slice(0, 120)}`)
  }
}

// JIRA 原生搜索页地址（右上角「在 JIRA 查看」用），baseUrl 缺省取 BROWSE 的站点根
export function jqlSearchUrl(jql: string, baseUrl?: string) {
  const base = (baseUrl || BROWSE.replace('/browse', '')).replace(/\/$/, '')
  return `${base}/issues/?jql=${encodeURIComponent(jql)}`
}

async function get<T>(path: string): Promise<T> {
  const r = await authFetch(path)
  if (!r.ok) {
    const body = await r.json().catch(() => null) as { error?: string } | null
    throw new Error(body?.error || `HTTP ${r.status}`)
  }
  return parseJSON<T>(r)
}

async function send<T>(path: string, method: string, body?: any, token?: string): Promise<T> {
  const headers: Record<string, string> = {}
  if (body !== undefined) headers['Content-Type'] = 'application/json'
  if (token) headers['X-Unlock-Token'] = token
  const r = await authFetch(path, {
    method, headers,
    body: body === undefined ? undefined : JSON.stringify(body)
  })
  const data = await parseJSON<any>(r)
  if (!r.ok) throw new Error(data.error || `HTTP ${r.status}`)
  return data as T
}

export const apiClient = {
  getHomeSummary: () => get<HomeSummary>('/api/home/summary'),
  syncIssues: async () => {
    if (syncInFlight) return syncInFlight
    if (Date.now() - lastSyncAt < 30_000) return { ok: true, updated: 0, full: false }
    syncInFlight = (async () => {
      const ctrl = new AbortController()
      // 首次全量约需 1 分钟，放宽超时避免前端提前中断
      const timer = setTimeout(() => ctrl.abort(), 90000)
      try {
        const r = await authFetch('/api/sync', { method: 'POST', signal: ctrl.signal })
        if (!r.ok) throw new Error(`HTTP ${r.status}`)
        return await parseJSON<{ ok: boolean; updated: number; full: boolean }>(r)
      } finally {
        clearTimeout(timer)
        lastSyncAt = Date.now()
      }
    })()
    try { return await syncInFlight } finally { syncInFlight = null }
  },
  getSprints: () => get<Sprint[]>('/api/sprints'),
  getIssues: (id: number) => get<Issue[]>(`/api/sprints/${id}/issues`),
  getRequirements: () => get<Issue[]>('/api/requirements'),
  getDigitalProjects: () => get<Issue[]>('/api/digital-projects'),
  getDigitalProjectVersions: () => get<{ id: string; name: string; description?: string; archived?: boolean; released?: boolean; releaseDate?: string }[]>('/api/digital-projects/versions'),
  getDigitalProjectVersionIssues: (version: string) => get<Issue[]>(`/api/digital-projects/version-issues?version=${encodeURIComponent(version)}`),
  getIssue: (key: string) => get<any>(`/api/issues/${encodeURIComponent(key)}`),
  getTransitions: (key: string) => get<TransitionInfo[]>(`/api/issues/${encodeURIComponent(key)}/transitions`),
  getJiraPriorities: () => get<{ id: string; name: string }[]>('/api/jira/priorities'),
  getAssignableUsers: (key: string, q = '') => get<{ name: string; displayName: string }[]>(`/api/issues/${encodeURIComponent(key)}/assignees?q=${encodeURIComponent(q)}`),
  updateIssue: async (key: string, body: Partial<{ summary: string; priority: string; assignee: string; duedate: string; description: string; status: string }>) => {
    const r = await authFetch(`/api/issues/${encodeURIComponent(key)}`, {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body)
    })
    const data = await parseJSON<any>(r)
    if (!r.ok) throw new Error(data.error || `HTTP ${r.status}`)
    return data as { ok: boolean; issue: Issue | null; message?: string }
  },
  createIssue: async (body: {
    project: string; type: string; summary: string; assignee: string; priority: string
    duedate: string; deliveryDate: string; epicKey: string; system: string; description: string
  }) => {
    const r = await authFetch('/api/issues', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body)
    })
    const data = await parseJSON<any>(r)
    if (!r.ok) throw new Error(data.error || `HTTP ${r.status}`)
    return data as { ok: boolean; key?: string; message?: string; error?: string }
  },
  getMyIssues: () => get<{ user: string; issues: Issue[]; projects: Record<string, string> }>('/api/my-issues'),
  getBaseline: (id: number) => get<any>(`/api/sprints/${id}/baseline`),
  createBaseline: async (id: number) => {
    const r = await authFetch(`/api/sprints/${id}/baseline`, { method: 'POST' })
    const data = await parseJSON<any>(r)
    if (!r.ok) throw new Error(data.error || `HTTP ${r.status}`)
    return data
  },
  reconcile: (id: number) => get<ReconcileResult>(`/api/sprints/${id}/reconcile`),
  listFocus: () => get<string[]>('/api/focus'),
  setFocus: async (key: string, note = '') => {
    const r = await authFetch(`/api/focus/${key}`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ note })
    })
    if (!r.ok) throw new Error(`HTTP ${r.status}`)
  },
  removeFocus: async (key: string) => {
    const r = await authFetch(`/api/focus/${key}`, { method: 'DELETE' })
    if (!r.ok) throw new Error(`HTTP ${r.status}`)
  },
  getConfig: () => get<JiraConfig>('/api/config'),
  updateConfig: async (body: { baseUrl: string; pat?: string; browseBaseUrl?: string }) => {
    const r = await authFetch('/api/config', {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body)
    })
    const data = await parseJSON<any>(r)
    if (!r.ok) throw new Error(data.error || `HTTP ${r.status}`)
    return data as JiraConfig & { ok: boolean }
  },
  testConfig: async (body: { baseUrl: string; pat?: string }) => {
    const r = await authFetch('/api/config/test', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body)
    })
    return parseJSON<TestResult>(r)
  },
  browseUrl: (key: string, browse?: string) => `${browse || BROWSE}/${key}`,

  getRelatedConfig: () => get<{ projects: RelatedProject[] }>('/api/related/config'),
  getProjectList: () => get<{ projects: Record<string, string> }>('/api/projects'),
  getExcludedProjects: () => get<{ projects: string[] }>('/api/excluded-projects'),
  updateExcludedProjects: async (projects: string[]) => {
    const r = await authFetch('/api/excluded-projects', {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ projects })
    })
    const data = await parseJSON<any>(r)
    if (!r.ok) throw new Error(data.error || `HTTP ${r.status}`)
    return data as { ok: boolean; projects: string[] }
  },
  updateRelatedConfig: async (projects: RelatedProject[]) => {
    const r = await authFetch('/api/related/config', {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ projects })
    })
    const data = await parseJSON<any>(r)
    if (!r.ok) throw new Error(data.error || `HTTP ${r.status}`)
    return data as { ok: boolean; projects: RelatedProject[] }
  },
  getAIConfig: () => get<AIConfig>('/api/ai/config'),
  updateAIConfig: async (body: { baseUrl?: string; apiKey?: string; model?: string }) => {
    const r = await authFetch('/api/ai/config', {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body)
    })
    const data = await parseJSON<any>(r)
    if (!r.ok) throw new Error(data.error || `HTTP ${r.status}`)
    return data as AIConfig & { ok: boolean }
  },
  testAIConfig: async (body: { baseUrl?: string; apiKey?: string; model?: string }) => {
    const r = await authFetch('/api/ai/config/test', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body)
    })
    return parseJSON<TestAIResult>(r)
  },
  listAIModels: async (body: { baseUrl?: string; apiKey?: string }) => {
    const r = await authFetch('/api/ai/models', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body)
    })
    return parseJSON<{ ok: boolean; models?: string[]; error?: string }>(r)
  },
  generateReport: async (sprintId: number) => {
    const r = await authFetch(`/api/sprints/${sprintId}/report`, { method: 'POST' })
    const data = await parseJSON<any>(r)
    if (!r.ok) throw new Error(data.error || `HTTP ${r.status}`)
    return data as ReportResult
  },
  aiEpicSummary: async (project: string, epicKey: string) => {
    const r = await authFetch('/api/ai/epic-summary', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ project, epicKey })
    })
    const data = await parseJSON<any>(r)
    if (!r.ok) throw new Error(data.error || `HTTP ${r.status}`)
    return data as { summary?: string; error?: string; message?: string }
  },
  aiRiskAnalysis: async (sprintId: number) => {
    const r = await authFetch(`/api/ai/risk-analysis/${sprintId}`, { method: 'POST' })
    const data = await parseJSON<any>(r)
    if (!r.ok) throw new Error(data.error || `HTTP ${r.status}`)
    return data as { analysis?: string; error?: string; message?: string }
  },

  listMeetings: () => get<Meeting[]>('/api/meetings'),
  getMeeting: (id: string) => get<Meeting>(`/api/meetings/${encodeURIComponent(id)}`),
  createMeeting: async (body: { title: string; metAt: string; attendees: string; notes: string }) => {
    const r = await authFetch('/api/meetings', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body)
    })
    const data = await parseJSON<any>(r)
    if (!r.ok) throw new Error(data.error || `HTTP ${r.status}`)
    return data as Meeting
  },
  updateMeeting: async (id: string, body: { title: string; metAt: string; attendees: string; notes: string; minutes: string }) => {
    const r = await authFetch(`/api/meetings/${encodeURIComponent(id)}`, {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body)
    })
    const data = await parseJSON<any>(r)
    if (!r.ok) throw new Error(data.error || `HTTP ${r.status}`)
    return data as Meeting
  },
  deleteMeeting: async (id: string) => {
    const r = await authFetch(`/api/meetings/${encodeURIComponent(id)}`, { method: 'DELETE' })
    if (!r.ok) throw new Error(`HTTP ${r.status}`)
  },
  generateMeetingMinutes: async (body: { title: string; metAt: string; attendees: string; notes: string }) => {
    const r = await authFetch('/api/meetings/generate-minutes', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body)
    })
    const data = await parseJSON<any>(r)
    if (!r.ok) throw new Error(data.error || `HTTP ${r.status}`)
    return data as { minutes?: string; error?: string; message?: string }
  },
  extractMeeting: async (text: string, image = '') => {
    const r = await authFetch('/api/meetings/extract-ai', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ text, image })
    })
    const data = await parseJSON<any>(r)
    if (!r.ok) throw new Error(data.error || `HTTP ${r.status}`)
    return data as { ok?: boolean; meeting?: { title: string; metAt: string; attendees: string; notes: string }; error?: string }
  },

  getIssueMeetings: (key: string) => get<Meeting[]>(`/api/issues/${encodeURIComponent(key)}/meetings`),
  linkIssueMeeting: async (key: string, meetingId: string) => {
    const r = await authFetch(`/api/issues/${encodeURIComponent(key)}/meetings`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ meetingId })
    })
    const data = await parseJSON<any>(r)
    if (!r.ok) throw new Error(data.error || `HTTP ${r.status}`)
  },
  unlinkIssueMeeting: async (key: string, meetingId: string) => {
    const r = await authFetch(`/api/issues/${encodeURIComponent(key)}/meetings/${encodeURIComponent(meetingId)}`, { method: 'DELETE' })
    if (!r.ok) throw new Error(`HTTP ${r.status}`)
  },

  aiOverview: () => get<AIOverview>('/api/ai/overview'),
  aiAdminStatus: () => get<{ configured: boolean }>('/api/ai/admin/status'),
  aiSetAdminPassword: (password: string) => send<AIUnlockResult>('/api/ai/admin/password', 'POST', { password }),
  aiUnlock: (password: string) => send<AIUnlockResult>('/api/ai/admin/unlock', 'POST', { password }),
  aiDecryptPassword: (id: string, token: string) => send<{ password: string }>(`/api/ai/accounts/${encodeURIComponent(id)}/password`, 'GET', undefined, token),
  aiSaveAccount: (id: string, body: { account: string; tool: string; owner: string; password: string; note: string; quotaExhausted?: boolean }) =>
    send<AIAccount>(id ? `/api/ai/accounts/${encodeURIComponent(id)}` : '/api/ai/accounts', id ? 'PUT' : 'POST', body),
  aiDeleteAccount: (id: string) => send<{ ok: boolean }>(`/api/ai/accounts/${encodeURIComponent(id)}`, 'DELETE'),
  aiSavePerson: (id: string, body: { name: string; dept: string }) =>
    send<AIPerson>(id ? `/api/ai/people/${encodeURIComponent(id)}` : '/api/ai/people', id ? 'PUT' : 'POST', body),
  aiDeletePerson: (id: string) => send<{ ok: boolean }>(`/api/ai/people/${encodeURIComponent(id)}`, 'DELETE'),
  aiAddLink: (person: string, account: string) => send<AILink>('/api/ai/links', 'POST', { person, account }),
  aiDeleteLink: (id: string) => send<{ ok: boolean }>(`/api/ai/links/${encodeURIComponent(id)}`, 'DELETE'),
  aiSaveUsage: (scope: 'account' | 'person', key: string, month: string, value: number) =>
    send<AIUsage>('/api/ai/usages', 'POST', { scope, key, month, value }),
  aiDeleteUsage: (id: string) => send<{ ok: boolean }>(`/api/ai/usages/${encodeURIComponent(id)}`, 'DELETE'),
  aiBalance: () => get<{ ok: boolean; error?: string; infos: AIBalanceInfo[] }>('/api/ai/balance'),
  aiCallLogs: (limit = 200) => get<{ logs: AICallLog[] }>(`/api/ai/logs?limit=${limit}`),
  publishRelease: (body: { project: string; version: string; issueKeys: string[] }) =>
    send<{ ok: boolean; error?: string; keys?: string[]; failed?: string[]; version?: string; count?: number }>('/api/releases', 'POST', body),
  listReleases: (project: string, limit = 10) => get<{ records: Release[] }>(`/api/releases?project=${encodeURIComponent(project)}&limit=${limit}`),
  listCredentials: () => get<Credential[]>('/api/credentials'),
  createCredential: (body: { username: string; password: string; secret: string; category: string; accountType: string; account: string; note: string }) =>
    send<Credential>('/api/credentials', 'POST', body),
  updateCredential: (id: string, body: { username: string; password: string; secret: string; category: string; accountType: string; account: string; note: string }) =>
    send<Credential>(`/api/credentials/${encodeURIComponent(id)}`, 'PUT', body),
  deleteCredential: (id: string) => send<{ ok: boolean }>(`/api/credentials/${encodeURIComponent(id)}`, 'DELETE'),
  decryptCredential: async (id: string, token: string) => {
    const r = await authFetch(`/api/credentials/${encodeURIComponent(id)}/decrypt`, {
      method: 'POST', headers: { 'X-Unlock-Token': token }
    })
    const data = await parseJSON<any>(r)
    if (!r.ok) throw new Error(data.error || `HTTP ${r.status}`)
    return data as { password: string; secret: string }
  },
  uploadCredAttachment: async (id: string, file: File) => {
    const fd = new FormData()
    fd.append('file', file)
    const r = await authFetch(`/api/credentials/${encodeURIComponent(id)}/attachments`, { method: 'POST', body: fd })
    const data = await parseJSON<any>(r)
    if (!r.ok) throw new Error(data.error || `HTTP ${r.status}`)
    return data as Credential
  },
  deleteCredAttachment: (id: string, aid: string) =>
    send<Credential>(`/api/credentials/${encodeURIComponent(id)}/attachments/${encodeURIComponent(aid)}`, 'DELETE'),
  downloadCredAttachment: async (id: string, aid: string, name: string) => {
    const r = await authFetch(`/api/credentials/${encodeURIComponent(id)}/attachments/${encodeURIComponent(aid)}/download`)
    if (!r.ok) throw new Error(`HTTP ${r.status}`)
    const blob = await r.blob()
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = name
    document.body.appendChild(a)
    a.click()
    a.remove()
    URL.revokeObjectURL(url)
  },
  getCredOptions: () => get<CredOptions>('/api/cred-options'),
  saveCredOptions: (o: CredOptions) => send<{ ok: boolean }>('/api/cred-options', 'PUT', o),

  listUsers: () => get<User[]>('/api/users'),
  createUser: (body: { username: string; displayName: string; source: string; domain: string; email: string; dept: string; role: string; enabled: boolean; note: string; password: string }) =>
    send<User>('/api/users', 'POST', body),
  updateUser: (id: string, body: { username: string; displayName: string; source: string; domain: string; email: string; dept: string; role: string; enabled: boolean; note: string; password: string }) =>
    send<User>(`/api/users/${encodeURIComponent(id)}`, 'PUT', body),
  deleteUser: (id: string) => send<{ ok: boolean }>(`/api/users/${encodeURIComponent(id)}`, 'DELETE'),

  login: (username: string, password: string) =>
    send<{ token: string; expiresAt: string; user: User }>('/api/auth/login', 'POST', { username, password }),
  logout: () => send<{ ok: boolean }>('/api/auth/logout', 'POST'),
  authMe: () => get<User>('/api/auth/me'),
  changePassword: (oldPassword: string, newPassword: string) =>
    send<{ ok: boolean }>('/api/auth/password', 'POST', { oldPassword, newPassword }),

  getAIPricing: () => get<{ prices: Record<string, AIPrice>; default: AIPrice; configured: boolean }>('/api/ai/pricing'),
  saveAIPricing: (prices: Record<string, AIPrice>) => send<{ ok: boolean }>('/api/ai/pricing', 'PUT', { prices }),
  listAIOutputs: (params: { feature?: string; refType?: string; refId?: string; limit?: number } = {}) => {
    const q = new URLSearchParams()
    if (params.feature) q.set('feature', params.feature)
    if (params.refType) q.set('refType', params.refType)
    if (params.refId) q.set('refId', params.refId)
    if (params.limit) q.set('limit', String(params.limit))
    const s = q.toString()
    return get<{ outputs: AIOutput[] }>('/api/ai/outputs' + (s ? '?' + s : ''))
  },
  saveAIOutput: (body: { feature: string; title: string; content: string; model?: string; refType?: string; refId?: string }) =>
    send<AIOutput>('/api/ai/outputs', 'POST', body),
  deleteAIOutput: (id: string) => send<{ ok: boolean }>(`/api/ai/outputs/${encodeURIComponent(id)}`, 'DELETE'),

  getSineConfig: () => get<SineConfig>('/api/sine/config'),
  updateSineConfig: (body: { baseUrl: string; loginPath?: string; username: string; password?: string; token?: string }) =>
    send<SineConfig>('/api/sine/config', 'PUT', body),
  testSineConfig: () => send<{ ok: boolean; modules?: number; subModules?: number; error?: string }>('/api/sine/config/test', 'POST'),
  refreshSineStats: (timeRange: string) =>
    send<SineDashboard>(`/api/sine/refresh?timeRange=${encodeURIComponent(timeRange)}`, 'POST'),
  getSineStats: () => get<SineDashboard & { not_refreshed?: boolean }>('/api/sine/access-stats'),
  getSineHistory: (start: string, end: string) =>
    get<SineDashboard & { not_refreshed?: boolean }>(`/api/sine/history?start=${encodeURIComponent(start)}&end=${encodeURIComponent(end)}`),
  sineAIRisk: (dashboard: SineDashboard) =>
    send<{ risks: SineRisk[]; error?: string }>('/api/sine/ai-risk', 'POST', dashboard),

  getSineDbConfig: () => get<SineDbConfig>('/api/sinedb/config'),
  updateSineDbConfig: (body: { url: string; user: string; password?: string }) =>
    send<SineDbConfig>('/api/sinedb/config', 'PUT', body),
  getSineDbStats: (start: string, end: string) =>
    get<SineDashboard & { error?: string }>(`/api/sinedb/stats?start=${encodeURIComponent(start)}&end=${encodeURIComponent(end)}`)
}
