export interface Sprint {
  id: number
  name: string
  state: string
  startDate: string
  endDate: string
  isCurrent: boolean
}

export interface Issue {
  key: string
  project?: string
  summary: string
  type: string
  status: string
  statusCategory: string
  priority: string
  assignee: string
  reporter?: string
  duedate: string
  deliveryDate?: string
  parentKey?: string
  epicKey: string
  sprintId: number
  system: string
  version?: string
}

export interface KPI {
  total: number
  completed: number
  undone: number
  overdue: number
  moved: number
  added: number
  completionRate: number | null
}

export interface MovedIssue {
  key: string
  summary: string
  type: string
  parentKey?: string
  epicKey?: string
  fromSprint: number
  toSprint: number
  duedate: string
}

export interface ReconcileResult {
  error?: string
  message?: string
  completed: Issue[]
  undone: Issue[]
  moved: MovedIssue[]
  added: Issue[]
  removed: Issue[]
  overdue: Issue[]
  kpi: KPI
}

export interface JiraConfig {
  baseUrl: string
  browseBaseUrl: string
  browseUrl: string
  patMasked: string
  configured: boolean
  updatedAt?: string
}

export interface TestResult {
  ok: boolean
  displayName?: string
  error?: string
}

export interface AIConfig {
  baseUrl: string
  model: string
  apiKeyMasked: string
  configured: boolean
}

export interface TestAIResult {
  ok: boolean
  reply?: string
  error?: string
}

export interface HomeKPI {
  total: number
  completed: number
  undone: number
  overdue: number
  moved: number
  added: number
  completionRate: number | null
}

export interface FocusTask {
  key: string
  summary: string
  type: string
  status: string
  statusCategory: string
  assignee: string
  duedate: string
  overdue: boolean
  sprintId: number
}

export interface TransitionInfo {
  id: string
  name: string
  toStatus: string
}

export interface RelatedProject {
  project: string
  statuses: string[]
  reporter: string
  assignee: string
}

export interface RelatedTask {
  key: string
  project: string
  summary: string
  type: string
  status: string
  statusCategory: string
  assignee: string
  reporter: string
  duedate: string
  epicKey: string
}

export interface HomeSummary {
  currentSprint: { id: number; name: string; startDate: string; endDate: string } | null
  kpi: HomeKPI | null
  focusTasks: FocusTask[]
  focusCount: number
  relatedTasks: RelatedTask[]
}

export interface ReportResult {
  report?: string
  sprintName?: string
  model?: string
  error?: string
  message?: string
}

export interface Meeting {
  id: string
  title: string
  metAt: string
  attendees: string
  notes: string
  minutes: string
  issueKeys: string[]
  createdAt: string
  updatedAt: string
}

export interface AIAccount {
  id: string
  account: string
  tool: string
  owner: string
  quotaExhausted: boolean
  passwordSet: boolean
  note: string
  createdAt: string
  updatedAt: string
}

export interface AIPerson {
  id: string
  name: string
  dept: string
  createdAt: string
}

export interface AILink {
  id: string
  person: string
  account: string
}

export interface AIUsage {
  id: string
  scope: 'account' | 'person'
  key: string
  month: string
  value: number
}

export interface Release {
  id: string
  project: string
  version: string
  issueKeys: string[]
  count: number
  releasedAt: string
}

export interface AICallLog {
  id: string
  time: string
  feature: string
  model: string
  promptTokens: number
  completionTokens: number
  cachedTokens: number
  totalTokens: number
  cost: number
}

export interface AIBalanceInfo {
  currency: string
  total_balance: string
  granted_balance: string
  topped_up_balance: string
}

export interface AIOverview {
  accounts: AIAccount[]
  people: AIPerson[]
  links: AILink[]
  usages: AIUsage[]
}

export interface AIUnlockResult {
  ok: boolean
  token: string
  expiresAt: string
}

export interface AIPrice {
  input: number
  cachedInput: number
  output: number
}

export interface AIOutput {
  id: string
  feature: string
  title: string
  content: string
  model: string
  refType: string
  refId: string
  createdAt: string
}

export interface User {
  id: string
  username: string
  displayName: string
  source: 'local' | 'domain'
  domain: string
  email: string
  dept: string
  role: 'admin' | 'user'
  enabled: boolean
  note: string
  passwordSet: boolean
  createdAt: string
  updatedAt: string
}
