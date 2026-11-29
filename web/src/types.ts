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
  status: string
  statusCategory: string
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

export interface CredAttachment {
  id: string
  name: string
  size: number
  uploadedAt: string
}

export interface Credential {
  id: string
  username: string
  passwordSet: boolean
  secretSet: boolean
  category: string
  accountType: string
  account: string
  note: string
  attachments: CredAttachment[]
  createdAt: string
  updatedAt: string
}

export interface CredOptions {
  categories: string[]
  accountTypes: string[]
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

// —— SINE 访问统计 ——

export interface SineConfig {
  baseUrl: string
  loginPath: string
  username: string
  passwordMasked: string
  tokenMasked: string
  configured: boolean
  updatedAt: string
}

export interface SineDbConfig {
  url: string
  user: string
  passwordMasked: string
  configured: boolean
}

export interface SineNameValue {
  name: string
  value: number
  share: number
}

export interface SineKPI {
  totalVisits: number
  activeUsers: number
  roomCount: number
  featureCount: number
  queryPct: number
  universalCount: number
  conclusion: string
}

export interface SineRoom {
  name: string
  bold: boolean
  users: number
  visits: number
  share: number
  avg: number
  avgExTop1: number
  subModuleCount: number
  topSub: string
  topVisits: number
  topSubShare: number
  topUser: string
  topUserVisits: number
  topUserShare: number
  editPct: number
  modules: SineNameValue[]
  topSubs: SineNameValue[]
  topUsers: SineNameValue[]
}

export interface SineFeature {
  key: string
  module: string
  label: string
  visits: number
  share: number
  users: number
  roomCount: number
  hhi: number
  topRoom: string
  topRoomShare: number
  topUser: string
  topUserShare: number
  queryPct: number
  editPct: number
  mainOp: string
  kind: '通用型' | '混合型' | '专用型'
}

export interface SineMatrixFeature {
  key: string
  label: string
  module: string
}

export interface SineMatrix {
  rooms: string[]
  features: SineMatrixFeature[]
  cells: number[][]
  max: number
}

export interface SineOpCategory {
  name: string
  visits: number
  share: number
}

export interface SineEditRate {
  name: string
  editPct: number
  visits: number
}

export interface SineRisk {
  level: 'high' | 'mid' | 'low' | 'info'
  title: string
  detail: string
}

export interface SineDashboard {
  generatedAt: string
  timeRange: string
  kpi: SineKPI
  rooms: SineRoom[]
  features: SineFeature[]
  matrix: SineMatrix
  readWrite: {
    categories: SineOpCategory[]
    featureEditTop: SineEditRate[]
    roomEditTop: SineEditRate[]
  }
  risks: SineRisk[]
  opCategories: SineOpCategory[]
  meta: { rawModules: number; rawSubModules: number; detailRows: number; unknownUsers: number }
}
