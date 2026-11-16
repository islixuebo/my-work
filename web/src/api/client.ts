import type { Sprint, Issue, ReconcileResult, JiraConfig, TestResult, AIConfig, TestAIResult, ReportResult, HomeSummary, RelatedProject, TransitionInfo, Meeting, AIOverview, AIAccount, AIPerson, AILink, AIUsage, AIUnlockResult, AICallLog, AIBalanceInfo, Release, User } from '../types'

const BROWSE = 'https://idv-jira.tcl.com/browse'
let syncInFlight: Promise<{ ok: boolean; updated: number; full: boolean }> | null = null
let lastSyncAt = 0

// JIRA 原生搜索页地址（右上角「在 JIRA 查看」用），baseUrl 缺省取 BROWSE 的站点根
export function jqlSearchUrl(jql: string, baseUrl?: string) {
  const base = (baseUrl || BROWSE.replace('/browse', '')).replace(/\/$/, '')
  return `${base}/issues/?jql=${encodeURIComponent(jql)}`
}

async function get<T>(path: string): Promise<T> {
  const r = await fetch(path)
  if (!r.ok) throw new Error(`HTTP ${r.status}`)
  return r.json() as Promise<T>
}

async function send<T>(path: string, method: string, body?: any, token?: string): Promise<T> {
  const headers: Record<string, string> = {}
  if (body !== undefined) headers['Content-Type'] = 'application/json'
  if (token) headers['X-Unlock-Token'] = token
  const r = await fetch(path, {
    method, headers,
    body: body === undefined ? undefined : JSON.stringify(body)
  })
  const data = await r.json()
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
        const r = await fetch('/api/sync', { method: 'POST', signal: ctrl.signal })
        if (!r.ok) throw new Error(`HTTP ${r.status}`)
        return await r.json() as { ok: boolean; updated: number; full: boolean }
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
  getIssue: (key: string) => get<any>(`/api/issues/${encodeURIComponent(key)}`),
  getTransitions: (key: string) => get<TransitionInfo[]>(`/api/issues/${encodeURIComponent(key)}/transitions`),
  getJiraPriorities: () => get<{ id: string; name: string }[]>('/api/jira/priorities'),
  getAssignableUsers: (key: string, q = '') => get<{ name: string; displayName: string }[]>(`/api/issues/${encodeURIComponent(key)}/assignees?q=${encodeURIComponent(q)}`),
  updateIssue: async (key: string, body: Partial<{ summary: string; priority: string; assignee: string; duedate: string; description: string; status: string }>) => {
    const r = await fetch(`/api/issues/${encodeURIComponent(key)}`, {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body)
    })
    const data = await r.json()
    if (!r.ok) throw new Error(data.error || `HTTP ${r.status}`)
    return data as { ok: boolean; issue: Issue | null; message?: string }
  },
  getMyIssues: () => get<{ user: string; issues: Issue[]; projects: Record<string, string> }>('/api/my-issues'),
  getBaseline: (id: number) => get<any>(`/api/sprints/${id}/baseline`),
  createBaseline: async (id: number) => {
    const r = await fetch(`/api/sprints/${id}/baseline`, { method: 'POST' })
    const data = await r.json()
    if (!r.ok) throw new Error(data.error || `HTTP ${r.status}`)
    return data
  },
  reconcile: (id: number) => get<ReconcileResult>(`/api/sprints/${id}/reconcile`),
  listFocus: () => get<string[]>('/api/focus'),
  setFocus: async (key: string, note = '') => {
    const r = await fetch(`/api/focus/${key}`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ note })
    })
    if (!r.ok) throw new Error(`HTTP ${r.status}`)
  },
  removeFocus: async (key: string) => {
    const r = await fetch(`/api/focus/${key}`, { method: 'DELETE' })
    if (!r.ok) throw new Error(`HTTP ${r.status}`)
  },
  getConfig: () => get<JiraConfig>('/api/config'),
  updateConfig: async (body: { baseUrl: string; pat?: string; browseBaseUrl?: string }) => {
    const r = await fetch('/api/config', {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body)
    })
    const data = await r.json()
    if (!r.ok) throw new Error(data.error || `HTTP ${r.status}`)
    return data as JiraConfig & { ok: boolean }
  },
  testConfig: async (body: { baseUrl: string; pat?: string }) => {
    const r = await fetch('/api/config/test', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body)
    })
    return r.json() as Promise<TestResult>
  },
  browseUrl: (key: string, browse?: string) => `${browse || BROWSE}/${key}`,

  getRelatedConfig: () => get<{ projects: RelatedProject[] }>('/api/related/config'),
  getProjectList: () => get<{ projects: Record<string, string> }>('/api/projects'),
  getExcludedProjects: () => get<{ projects: string[] }>('/api/excluded-projects'),
  updateExcludedProjects: async (projects: string[]) => {
    const r = await fetch('/api/excluded-projects', {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ projects })
    })
    const data = await r.json()
    if (!r.ok) throw new Error(data.error || `HTTP ${r.status}`)
    return data as { ok: boolean; projects: string[] }
  },
  updateRelatedConfig: async (projects: RelatedProject[]) => {
    const r = await fetch('/api/related/config', {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ projects })
    })
    const data = await r.json()
    if (!r.ok) throw new Error(data.error || `HTTP ${r.status}`)
    return data as { ok: boolean; projects: RelatedProject[] }
  },
  getAIConfig: () => get<AIConfig>('/api/ai/config'),
  updateAIConfig: async (body: { baseUrl?: string; apiKey?: string; model?: string }) => {
    const r = await fetch('/api/ai/config', {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body)
    })
    const data = await r.json()
    if (!r.ok) throw new Error(data.error || `HTTP ${r.status}`)
    return data as AIConfig & { ok: boolean }
  },
  testAIConfig: async (body: { baseUrl?: string; apiKey?: string; model?: string }) => {
    const r = await fetch('/api/ai/config/test', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body)
    })
    return r.json() as Promise<TestAIResult>
  },
  listAIModels: async (body: { baseUrl?: string; apiKey?: string }) => {
    const r = await fetch('/api/ai/models', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body)
    })
    return r.json() as Promise<{ ok: boolean; models?: string[]; error?: string }>
  },
  generateReport: async (sprintId: number) => {
    const r = await fetch(`/api/sprints/${sprintId}/report`, { method: 'POST' })
    const data = await r.json()
    if (!r.ok) throw new Error(data.error || `HTTP ${r.status}`)
    return data as ReportResult
  },
  aiEpicSummary: async (project: string, epicKey: string) => {
    const r = await fetch('/api/ai/epic-summary', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ project, epicKey })
    })
    const data = await r.json()
    if (!r.ok) throw new Error(data.error || `HTTP ${r.status}`)
    return data as { summary?: string; error?: string; message?: string }
  },
  aiRiskAnalysis: async (sprintId: number) => {
    const r = await fetch(`/api/ai/risk-analysis/${sprintId}`, { method: 'POST' })
    const data = await r.json()
    if (!r.ok) throw new Error(data.error || `HTTP ${r.status}`)
    return data as { analysis?: string; error?: string; message?: string }
  },

  listMeetings: () => get<Meeting[]>('/api/meetings'),
  getMeeting: (id: string) => get<Meeting>(`/api/meetings/${encodeURIComponent(id)}`),
  createMeeting: async (body: { title: string; metAt: string; attendees: string; notes: string }) => {
    const r = await fetch('/api/meetings', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body)
    })
    const data = await r.json()
    if (!r.ok) throw new Error(data.error || `HTTP ${r.status}`)
    return data as Meeting
  },
  updateMeeting: async (id: string, body: { title: string; metAt: string; attendees: string; notes: string; minutes: string }) => {
    const r = await fetch(`/api/meetings/${encodeURIComponent(id)}`, {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body)
    })
    const data = await r.json()
    if (!r.ok) throw new Error(data.error || `HTTP ${r.status}`)
    return data as Meeting
  },
  deleteMeeting: async (id: string) => {
    const r = await fetch(`/api/meetings/${encodeURIComponent(id)}`, { method: 'DELETE' })
    if (!r.ok) throw new Error(`HTTP ${r.status}`)
  },
  generateMeetingMinutes: async (body: { title: string; metAt: string; attendees: string; notes: string }) => {
    const r = await fetch('/api/meetings/generate-minutes', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body)
    })
    const data = await r.json()
    if (!r.ok) throw new Error(data.error || `HTTP ${r.status}`)
    return data as { minutes?: string; error?: string; message?: string }
  },

  getIssueMeetings: (key: string) => get<Meeting[]>(`/api/issues/${encodeURIComponent(key)}/meetings`),
  linkIssueMeeting: async (key: string, meetingId: string) => {
    const r = await fetch(`/api/issues/${encodeURIComponent(key)}/meetings`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ meetingId })
    })
    const data = await r.json()
    if (!r.ok) throw new Error(data.error || `HTTP ${r.status}`)
  },
  unlinkIssueMeeting: async (key: string, meetingId: string) => {
    const r = await fetch(`/api/issues/${encodeURIComponent(key)}/meetings/${encodeURIComponent(meetingId)}`, { method: 'DELETE' })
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
  listUsers: () => get<User[]>('/api/users'),
  createUser: (body: { username: string; displayName: string; source: string; domain: string; email: string; dept: string; role: string; enabled: boolean; note: string; password: string }) =>
    send<User>('/api/users', 'POST', body),
  updateUser: (id: string, body: { username: string; displayName: string; source: string; domain: string; email: string; dept: string; role: string; enabled: boolean; note: string; password: string }) =>
    send<User>(`/api/users/${encodeURIComponent(id)}`, 'PUT', body),
  deleteUser: (id: string) => send<{ ok: boolean }>(`/api/users/${encodeURIComponent(id)}`, 'DELETE')
}
