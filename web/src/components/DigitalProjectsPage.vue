<script setup lang="ts">
import { ref, computed, inject, onMounted, type Ref } from 'vue'
import { apiClient, jqlSearchUrl } from '../api/client'
import type { Issue, RelatedProject, JiraConfig } from '../types'
import MultiSelect from './MultiSelect.vue'
import EditIssueDialog from './EditIssueDialog.vue'
import DateRange from './DateRange.vue'
import { useTableSort } from '../composables/useTableSort'
import { useDateRange } from '../composables/useDateRange'
import { buildIssueTree, useTreeCollapse, columnCompare } from '../composables/useIssueTree'

const issues = ref<Issue[]>([])
const loading = ref(false)
const error = ref('')

const filterType = ref<string[]>([])
const filterStatus = ref<string[]>([])
const filterAssignee = ref<string[]>([])
const filterVersion = ref<string[]>([])
const filterPriority = ref<string[]>([])
const filterEpic = ref<string[]>([])
const onlyRelated = ref(true)
const relatedConfig = ref<RelatedProject[]>([])
const onlyFocus = ref(false)
const searchText = ref('')
const focusSet = ref<Set<string>>(new Set())
const dateRange = useDateRange()

const typeOptions = computed(() => [...new Set(issues.value.map(i => i.type))].filter(Boolean).sort())
const statusOptions = computed(() => [...new Set(issues.value.map(i => i.status))].filter(Boolean).sort())
const assigneeOptions = computed(() => [...new Set(issues.value.map(i => i.assignee))].filter(Boolean).sort())
const versionOptions = computed(() => [...new Set(issues.value.map(i => i.version || ''))].filter(Boolean).sort())
const priorityOptions = computed(() => [...new Set(issues.value.map(i => i.priority))].filter(Boolean).sort())
const epicFilterOptions = computed(() => [...new Set(issues.value.map(i => i.epicKey || '未关联数字化项目'))].filter(Boolean).sort())

// 与我相关匹配：同项目下 状态命中 / 报告人命中 / 经办人命中，任一命中即相关
function matchesRelated(i: Issue): boolean {
  for (const p of relatedConfig.value) {
    if (p.project !== i.project) continue
    if (p.statuses?.length && p.statuses.includes(i.status)) return true
    if (p.reporter && i.reporter === p.reporter) return true
    if (p.assignee && i.assignee === p.assignee) return true
  }
  return false
}

// 顶部 KPI：总数/已完成/未完结/逾期/完成率，逾期按截止日
const today = new Date().toLocaleDateString('sv-SE')
const kpi = computed(() => {
  const all = issues.value
  const done = all.filter(i => i.statusCategory === 'done').length
  const overdue = all.filter(i => i.statusCategory !== 'done' && i.duedate && i.duedate < today).length
  return { total: all.length, done, undone: all.length - done, overdue, rate: all.length ? done / all.length : null }
})
function pct(r: number | null) {
  return r == null ? '-' : (r * 100).toFixed(0) + '%'
}

// KPI 卡片点击筛选：再点同卡片取消
const kpiFilter = ref<'' | 'done' | 'undone' | 'overdue'>('')
function toggleKpi(key: string) {
  kpiFilter.value = kpiFilter.value === key ? '' : (key as typeof kpiFilter.value)
}
function matchesKpi(i: Issue): boolean {
  if (!kpiFilter.value) return true
  if (kpiFilter.value === 'done') return i.statusCategory === 'done'
  if (kpiFilter.value === 'undone') return i.statusCategory !== 'done'
  return i.statusCategory !== 'done' && !!i.duedate && i.duedate < today
}

const filteredIssues = computed(() => issues.value.filter(i =>
  matchesKpi(i) &&
  (!onlyRelated.value || matchesRelated(i)) &&
  (!filterType.value.length || filterType.value.includes(i.type)) &&
  (!filterStatus.value.length || filterStatus.value.includes(i.status)) &&
  (!filterAssignee.value.length || filterAssignee.value.includes(i.assignee)) &&
  (!filterVersion.value.length || filterVersion.value.includes(i.version || '')) &&
  (!filterPriority.value.length || filterPriority.value.includes(i.priority)) &&
  (!filterEpic.value.length || filterEpic.value.includes(i.epicKey || '未关联数字化项目')) &&
  (!onlyFocus.value || focusSet.value.has(i.key)) &&
  dateRange.inRange(i.duedate) &&
  (!searchText.value || i.summary.toLowerCase().includes(searchText.value.toLowerCase()) || i.key.toLowerCase().includes(searchText.value.toLowerCase()))
))

const relatedCount = computed(() => issues.value.filter(matchesRelated).length)

const editing = ref<Issue | null>(null)
function onEdited(updated: Issue | null) {
  editing.value = null
  if (!updated) return
  const idx = issues.value.findIndex(i => i.key === updated.key)
  if (idx >= 0) issues.value[idx] = { ...issues.value[idx], ...updated }
}

const { sortKey, sortDir, sortBy, icon, sorted: sortedIssues } = useTableSort<Issue>(
  filteredIssues,
  (i, k) => k === 'focus' ? (focusSet.value.has(i.key) ? 1 : 0) : (i as any)[k]
)
const { collapsed, toggleNode } = useTreeCollapse()
const compareByColumn = computed(() => columnCompare(sortKey.value, sortDir.value, focusSet.value))

const epicGroups = computed(() => {
  const m = new Map<string, Issue[]>()
  for (const i of sortedIssues.value) {
    const epic = i.epicKey || '未关联数字化项目'
    if (!m.has(epic)) m.set(epic, [])
    m.get(epic)!.push(i)
  }
  return [...m.entries()]
    .map(([epic, items]) => ({ epic, items, rows: buildIssueTree(items, collapsed.value, compareByColumn.value) }))
    .sort((a, b) => b.items.length - a.items.length)
})

const hasFilter = computed(() => !!kpiFilter.value || !onlyRelated.value ||
  filterType.value.length > 0 || filterStatus.value.length > 0 ||
  filterAssignee.value.length > 0 || filterVersion.value.length > 0 || filterPriority.value.length > 0 ||
  filterEpic.value.length > 0 || onlyFocus.value || !!dateRange.startDate || !!dateRange.endDate || !!searchText.value)
function clearFilters() {
  kpiFilter.value = ''
  onlyRelated.value = true
  filterType.value = []
  filterStatus.value = []
  filterAssignee.value = []
  filterVersion.value = []
  filterPriority.value = []
  filterEpic.value = []
  onlyFocus.value = false
  dateRange.clear()
  searchText.value = ''
}

// —— AI 分组摘要 ——
const aiSummaries = ref<Record<string, { loading?: boolean; text?: string; error?: string }>>({})
function aiState(epic: string) { return aiSummaries.value[epic] }
async function toggleAISummary(grp: { epic: string }) {
  const k = grp.epic
  const cur = aiSummaries.value[k]
  if (cur && !cur.loading && cur.text) {
    const next = { ...aiSummaries.value }
    delete next[k]
    aiSummaries.value = next
    return
  }
  aiSummaries.value = { ...aiSummaries.value, [k]: { loading: true } }
  try {
    const r = await apiClient.aiEpicSummary('SDCDIGI', k === '未关联数字化项目' ? '' : k)
    if (r.error === 'not_configured') aiSummaries.value = { ...aiSummaries.value, [k]: { error: '请先在「配置管理」页配置 DeepSeek' } }
    else if (r.error) aiSummaries.value = { ...aiSummaries.value, [k]: { error: r.message || r.error } }
    else aiSummaries.value = { ...aiSummaries.value, [k]: { text: r.summary || '（无摘要）' } }
  } catch (e: any) {
    aiSummaries.value = { ...aiSummaries.value, [k]: { error: '生成失败：' + e.message } }
  }
}

// 右上角「在 JIRA 查看」：按当前筛选拼 JQL
const config = inject<Ref<JiraConfig | null>>('config')
function quoteList(arr: string[]) { return arr.map(s => `"${s}"`).join(', ') }
const jqlUrl = computed(() => {
  const parts = ['project = SDCDIGI']
  if (kpiFilter.value === 'done') parts.push('statusCategory = done')
  else if (kpiFilter.value === 'undone') parts.push('statusCategory != done')
  else if (kpiFilter.value === 'overdue') { parts.push('statusCategory != done'); parts.push('duedate < startOfDay()') }
  if (filterType.value.length) parts.push(`issuetype IN (${quoteList(filterType.value)})`)
  if (filterStatus.value.length) parts.push(`status IN (${quoteList(filterStatus.value)})`)
  if (filterAssignee.value.length) parts.push(`assignee IN (${quoteList(filterAssignee.value)})`)
  if (filterPriority.value.length) parts.push(`priority IN (${quoteList(filterPriority.value)})`)
  if (filterVersion.value.length) parts.push(`fixVersion IN (${quoteList(filterVersion.value)})`)
  if (filterEpic.value.length) {
    const keys = filterEpic.value.filter(e => e !== '未关联数字化项目')
    const exprs: string[] = []
    if (keys.length) exprs.push(`"Epic Link" IN (${quoteList(keys)})`)
    if (filterEpic.value.includes('未关联数字化项目')) exprs.push('"Epic Link" IS EMPTY')
    if (exprs.length) parts.push(`(${exprs.join(' OR ')})`)
  }
  if (dateRange.startDate) parts.push(`duedate >= "${dateRange.startDate}"`)
  if (dateRange.endDate) parts.push(`duedate <= "${dateRange.endDate}"`)
  if (searchText.value) parts.push(`text ~ "${searchText.value}"`)
  return jqlSearchUrl(parts.join(' AND '), config?.value?.baseUrl)
})

async function toggleFocus(key: string) {
  const next = new Set(focusSet.value)
  const had = next.has(key)
  if (had) next.delete(key)
  else next.add(key)
  focusSet.value = next
  try {
    if (had) await apiClient.removeFocus(key)
    else await apiClient.setFocus(key)
  } catch (e: any) {
    const revert = new Set(focusSet.value)
    if (had) revert.add(key); else revert.delete(key)
    focusSet.value = revert
    error.value = '关注标记保存失败：' + e.message
  }
}

async function load() {
  loading.value = true
  error.value = ''
  try {
    try { await apiClient.syncIssues() } catch { /* 同步失败降级用快照 */ }
    try { focusSet.value = new Set(await apiClient.listFocus()) } catch { /* ignore */ }
    try { relatedConfig.value = (await apiClient.getRelatedConfig()).projects } catch { /* ignore */ }
    issues.value = await apiClient.getDigitalProjects()
  } catch (e: any) {
    error.value = e.message
  } finally {
    loading.value = false
  }
}

onMounted(load)

// —— 版本信息弹窗（JIRA 全量版本 + 按版本查任务）——
type JiraVersionInfo = { id: string; name: string; description?: string; archived?: boolean; released?: boolean; releaseDate?: string }
const versionOpen = ref(false)
const versionBusy = ref(false)
const versionErr = ref('')
const versions = ref<JiraVersionInfo[]>([])
const versionQuery = ref('')
const selectedVersion = ref('')
const versionIssues = ref<Issue[]>([])
const versionIssuesBusy = ref(false)
const versionIssuesErr = ref('')

const filteredVersions = computed(() => {
  const q = versionQuery.value.trim().toLowerCase()
  return q ? versions.value.filter(v => v.name.toLowerCase().includes(q)) : versions.value
})

async function openVersions() {
  versionOpen.value = true
  versionErr.value = ''
  versionBusy.value = true
  selectedVersion.value = ''
  versionIssues.value = []
  versionIssuesErr.value = ''
  try {
    versions.value = await apiClient.getDigitalProjectVersions()
  } catch (e: any) {
    versionErr.value = '加载版本失败：' + e.message
    versions.value = []
  } finally {
    versionBusy.value = false
  }
}

async function selectVersion(v: JiraVersionInfo) {
  selectedVersion.value = v.name
  versionIssues.value = []
  versionIssuesErr.value = ''
  versionIssuesBusy.value = true
  try {
    versionIssues.value = await apiClient.getDigitalProjectVersionIssues(v.name)
  } catch (e: any) {
    versionIssuesErr.value = '加载任务失败：' + e.message
  } finally {
    versionIssuesBusy.value = false
  }
}

// —— 新增任务（JIRA 创建 + 自动关注）——
const createOpen = ref(false)
const createBusy = ref(false)
const createMsg = ref('')
const successMsg = ref('')
const createForm = ref({
  type: '任务', summary: '', assignee: '', priority: '', duedate: '',
  deliveryDate: '', epicKey: '', system: '', description: ''
})
const priorities = ref<{ id: string; name: string }[]>([])
const assignees = ref<{ name: string; displayName: string }[]>([])
const typeChoices = ['故事', '任务', '故障', '改进', '计划外任务', 'Issue', '项目故事', 'Epic']
const epicOptions = computed(() => [...new Set(issues.value.map(i => i.epicKey))].filter(k => k && k !== '未关联数字化项目').sort())
const systemOptions = computed(() => [...new Set(issues.value.map(i => i.system))].filter(Boolean).sort())

async function openCreate() {
  createMsg.value = ''
  successMsg.value = ''
  createForm.value = {
    type: '任务', summary: '', assignee: '', priority: '', duedate: '',
    deliveryDate: '', epicKey: '', system: '', description: ''
  }
  createOpen.value = true
  try { priorities.value = await apiClient.getJiraPriorities() } catch { /* ignore */ }
  try { assignees.value = await apiClient.getAssignableUsers(issues.value[0]?.key || 'SDCDIGI-1') } catch { /* ignore */ }
}

async function submitCreate() {
  if (!createForm.value.summary.trim()) { createMsg.value = '标题必填'; return }
  createBusy.value = true
  createMsg.value = ''
  try {
    const r = await apiClient.createIssue({ project: 'SDCDIGI', ...createForm.value })
    if (!r.ok) { createMsg.value = r.error || '创建失败'; return }
    createOpen.value = false
    await load()
    successMsg.value = `已创建 ${r.key} 并自动关注${r.message?.includes('失败') ? '（' + r.message + '）' : ''}`
  } catch (e: any) {
    createMsg.value = '创建失败：' + e.message
  } finally {
    createBusy.value = false
  }
}

const columns = [
  { k: 'key', t: 'Key', w: 110 },
  { k: 'summary', t: '标题', w: 0 },
  { k: 'type', t: '类型', w: 90 },
  { k: 'status', t: '状态', w: 130 },
  { k: 'assignee', t: '经办人', w: 110 },
  { k: 'version', t: '版本', w: 110 },
  { k: 'duedate', t: '截止日', w: 100 },
  { k: 'ops', t: '操作', w: 90 },
]
</script>

<template>
  <div style="padding:20px 24px">
    <div v-if="error" style="background:#FDF3F4;color:#C50F1F;border:1px solid #F1B9B9;padding:10px 14px;border-radius:8px;margin-bottom:16px">{{ error }}</div>
    <div v-if="successMsg" style="background:#F0FDF4;color:#0E700E;border:1px solid #BBF7D0;padding:10px 14px;border-radius:8px;margin-bottom:16px">{{ successMsg }}</div>

    <div style="display:grid;grid-template-columns:repeat(auto-fit,minmax(110px,1fr));gap:12px;margin-bottom:16px">
      <div
        v-for="(v, k) in [
          { label:'任务总数', val: kpi.total, red:false, key:'' },
          { label:'已完成', val: kpi.done, red:false, key:'done' },
          { label:'未完结', val: kpi.undone, red:false, key:'undone' },
          { label:'逾期', val: kpi.overdue, red:kpi.overdue>0, key:'overdue' },
          { label:'完成率', val: pct(kpi.rate), red:false, key:'' }
        ]"
        :key="k"
        :title="v.key ? '点击筛选，再点取消' : ''"
        @click="toggleKpi(v.key)"
        :style="{background: kpiFilter && kpiFilter===v.key ? '#F5F5F5' : (v.red ? '#FDF3F4' : '#FFFFFF'), border:'1px solid ' + (kpiFilter && kpiFilter===v.key ? '#0F6CBD' : (v.red ? '#F1B9B9' : '#E0E0E0')), borderRadius:8, padding:'14px 16px', cursor: v.key ? 'pointer' : 'default'}"
      >
        <div style="font-size:11px;color:#616161">{{ v.label }}</div>
        <div :style="{fontSize:20,fontWeight:600,marginTop:4,color: v.red ? '#C50F1F' : '#242424'}">{{ v.val }}</div>
      </div>
    </div>

    <h2 style="margin-top:0;font-size:18px">数字化项目</h2>
    <div style="display:flex;align-items:center;gap:10px;flex-wrap:wrap;color:#616161;font-size:13px;margin-bottom:16px">
      SDCDIGI 项目全部任务 · 共 <b style="color:#242424">{{ issues.length }}</b> 条
      <span>· 与我相关 <b style="color:#BC4B00">{{ relatedCount }}</b></span>
      <span style="color:#BDBDBD">（按周查看请用「周计划」）</span>
      <button :disabled="loading" @click="load" style="padding:3px 10px;border:1px solid #D1D1D1;background:#FFFFFF;border-radius:4px;cursor:pointer;font-size:11px">
        {{ loading ? '同步中…' : '刷新' }}
      </button>
      <button @click="openCreate" style="padding:5px 14px;border:none;background:#0F6CBD;color:#FFFFFF;border-radius:4px;cursor:pointer">新增任务</button>
      <button @click="openVersions" style="padding:5px 14px;border:1px solid #0F6CBD;background:#FFFFFF;color:#0F6CBD;border-radius:4px;cursor:pointer">版本信息</button>
      <a :href="jqlUrl" target="_blank" title="在 JIRA 中按当前筛选查看" style="margin-left:auto;color:#0F6CBD;font-size:12px;text-decoration:none;white-space:nowrap">在 JIRA 查看 ↗</a>
    </div>

    <div style="display:flex;gap:10px;flex-wrap:wrap;align-items:center;margin-bottom:14px;background:#FFFFFF;border:1px solid #E0E0E0;border-radius:8px;padding:10px 14px">
      <MultiSelect v-model="filterType" :options="typeOptions" placeholder="全部类型" />
      <MultiSelect v-model="filterStatus" :options="statusOptions" placeholder="全部状态" />
      <MultiSelect v-model="filterAssignee" :options="assigneeOptions" placeholder="全部经办人" />
      <MultiSelect v-model="filterPriority" :options="priorityOptions" placeholder="全部优先级" />
      <MultiSelect v-model="filterVersion" :options="versionOptions" placeholder="全部版本" />
      <MultiSelect v-model="filterEpic" :options="epicFilterOptions" placeholder="全部 Epic" />
      <DateRange v-model:start="dateRange.startDate" v-model:end="dateRange.endDate" />
      <label style="font-size:12px;color:#BC4B00;display:flex;align-items:center;gap:4px;cursor:pointer" title="按「配置管理 → 与我相关」的条件匹配">
        <input type="checkbox" v-model="onlyRelated" />只看与我相关
      </label>
      <label style="font-size:12px;color:#242424;display:flex;align-items:center;gap:4px;cursor:pointer">
        <input type="checkbox" v-model="onlyFocus" />只看关注
      </label>
      <input
        v-model="searchText"
        placeholder="搜索 Key 或标题…"
        style="flex:1;min-width:180px;padding:6px 10px;border:1px solid #D1D1D1;border-radius:4px;font-size:12px"
      />
      <span v-if="hasFilter" style="font-size:11px;color:#BDBDBD;cursor:pointer" @click="clearFilters">清除</span>
    </div>

    <div v-if="!epicGroups.length" style="color:#BDBDBD;font-size:12px;background:#FFFFFF;border:1px solid #E0E0E0;border-radius:8px;padding:16px">
      {{ loading ? '加载中…' : '当前无匹配任务。' }}
    </div>
    <div v-for="grp in epicGroups" :key="grp.epic" style="margin-bottom:18px">
      <h3 style="font-size:14px;color:#0F6CBD;margin:0 0 6px;color:#0F6CBD;display:flex;align-items:center;gap:8px">
        <span>{{ grp.epic }}<span style="color:#BDBDBD;font-weight:400;font-size:11px;margin-left:8px">{{ grp.items.length }} 条</span></span>
        <button @click="toggleAISummary(grp)" style="padding:2px 10px;border:1px solid #6264A7;background:#FFFFFF;color:#6264A7;border-radius:4px;cursor:pointer;font-size:11px;font-weight:400">
          {{ aiState(grp.epic)?.loading ? '生成中…' : (aiState(grp.epic)?.text ? '收起摘要' : 'AI 摘要') }}
        </button>
      </h3>
      <div v-if="aiState(grp.epic)" style="background:#F5F4FB;border:1px solid #B6B3DC;border-radius:8px;padding:10px 14px;font-size:12px;line-height:1.7;color:#616161;margin-bottom:8px">
        <span v-if="aiState(grp.epic)!.error" style="color:#BC4B00">{{ aiState(grp.epic)!.error }}</span>
        <template v-else>{{ aiState(grp.epic)!.text }}</template>
      </div>
      <table style="width:100%;border-collapse:collapse;background:#FFFFFF;border:1px solid #E0E0E0;border-radius:8px;overflow:hidden;table-layout:fixed">
        <colgroup>
          <col v-for="col in columns" :key="col.k" :style="col.w ? { width: col.w + 'px' } : {}" />
        </colgroup>
        <thead style="background:#FAFAFA;color:#616161;font-size:11px">
          <tr>
            <th v-for="col in columns" :key="col.k"
              @click="sortBy(col.k)" style="text-align:left;padding:8px 10px;cursor:pointer;user-select:none;white-space:nowrap">
              {{ col.t }} <span style="color:#BDBDBD;font-size:10px">{{ icon(col.k) }}</span>
            </th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="row in grp.rows" :key="row.it.key" :style="{borderTop:'1px solid #F0F0F0', fontSize:11, background: row.depth ? '#F5F5F5' : '#FFFFFF'}">
            <td :title="row.it.key" :style="{padding:'8px 10px', whiteSpace:'nowrap', overflow:'hidden', textOverflow:'ellipsis', paddingLeft:(10 + row.depth*20)+'px'}">
              <span v-if="row.expandable" @click="toggleNode(row.it.key)" style="cursor:pointer;display:inline-block;width:14px;color:#BDBDBD;user-select:none">{{ collapsed.has(row.it.key) ? '▸' : '▾' }}</span>
              <span v-else style="display:inline-block;width:14px"></span>
              <a :href="apiClient.browseUrl(row.it.key)" target="_blank" style="color:#0F6CBD;text-decoration:none">{{ row.it.key }}</a>
            </td>
            <td :title="row.it.summary" :style="{padding:'8px 10px', fontWeight: row.it.type==='Epic' ? 600 : 400, color: row.it.type==='Epic' ? '#0F6CBD' : '#242424'}">{{ row.it.summary }}</td>
            <td :title="row.it.type" style="padding:8px 10px;white-space:nowrap">{{ row.it.type }}</td>
            <td :title="row.it.status" style="padding:8px 10px;white-space:nowrap;overflow:hidden;text-overflow:ellipsis">
              <span :style="{color: row.it.statusCategory==='done' ? '#0E700E' : '#242424'}">{{ row.it.status }}</span>
            </td>
            <td :title="row.it.assignee || '-'" style="padding:8px 10px;white-space:nowrap;overflow:hidden;text-overflow:ellipsis">{{ row.it.assignee || '-' }}</td>
            <td :title="row.it.version || '-'" style="padding:8px 10px;white-space:nowrap;overflow:hidden;text-overflow:ellipsis;color:#0F6CBD">{{ row.it.version || '-' }}</td>
            <td :title="row.it.duedate || '-'" style="padding:8px 10px;white-space:nowrap">{{ row.it.duedate || '-' }}</td>
            <td style="padding:8px 10px;text-align:center;white-space:nowrap">
              <button @click="toggleFocus(row.it.key)" :title="focusSet.has(row.it.key) ? '取消关注' : '关注'" style="border:none;background:none;cursor:pointer;color:#D97706;font-size:13px">{{ focusSet.has(row.it.key) ? '★' : '☆' }}</button>
              <button @click="editing = row.it" title="详情 / 编辑并反传 JIRA" style="border:none;background:none;cursor:pointer;color:#0F6CBD;font-size:13px;margin-left:6px">✎</button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <div v-if="versionOpen" style="position:fixed;inset:0;background:rgba(0,0,0,.4);display:flex;align-items:center;justify-content:center;z-index:50">
      <div style="width:min(1100px,95vw);height:min(720px,90vh);background:#FFFFFF;border-radius:8px;box-shadow:0 8px 16px rgba(0,0,0,.14),0 0 2px rgba(0,0,0,.12);display:flex;flex-direction:column">
        <div style="display:flex;align-items:center;justify-content:space-between;padding:16px 20px;border-bottom:1px solid #E0E0E0">
          <h3 style="margin:0;font-size:14px;font-weight:600;color:#0F6CBD">版本信息 · SDCDIGI（共 {{ versions.length }} 个版本）</h3>
          <button @click="versionOpen = false" style="border:none;background:none;cursor:pointer;color:#BDBDBD;font-size:14px">✕</button>
        </div>
        <div style="display:flex;flex:1;min-height:0">
          <div style="width:280px;border-right:1px solid #E0E0E0;display:flex;flex-direction:column;min-height:0">
            <div style="padding:12px;border-bottom:1px solid #F0F0F0">
              <input v-model="versionQuery" placeholder="搜索版本…" style="width:100%;padding:6px 10px;border:1px solid #D1D1D1;border-radius:4px;font-size:12px" />
            </div>
            <div style="flex:1;overflow:auto">
              <div v-if="versionBusy" style="padding:16px;color:#BDBDBD;font-size:12px">加载中…</div>
              <div v-else-if="versionErr" style="padding:16px;color:#C50F1F;font-size:12px">{{ versionErr }}</div>
              <template v-else>
                <div v-for="v in filteredVersions" :key="v.id" @click="selectVersion(v)"
                  :style="{padding:'8px 12px',cursor:'pointer',borderBottom:'1px solid #F5F5F5',background:selectedVersion===v.name?'#E8F2FC':'#FFFFFF'}">
                  <div style="font-size:12px;color:#242424;font-weight:500">{{ v.name }}</div>
                  <div style="font-size:10px;color:#BDBDBD;margin-top:2px">
                    <span v-if="v.archived">已归档</span><span v-else-if="v.released">已发布</span><span v-else>未发布</span>
                    <span v-if="v.releaseDate"> · {{ v.releaseDate }}</span>
                  </div>
                </div>
                <div v-if="!filteredVersions.length" style="padding:16px;color:#BDBDBD;font-size:12px">无匹配版本</div>
              </template>
            </div>
          </div>
          <div style="flex:1;min-width:0;display:flex;flex-direction:column;min-height:0">
            <div style="padding:12px 16px;border-bottom:1px solid #F0F0F0;font-size:12px;color:#616161">
              <template v-if="selectedVersion">版本 <b style="color:#0F6CBD">{{ selectedVersion }}</b> 下共 <b>{{ versionIssues.length }}</b> 条任务</template>
              <template v-else>请从左侧选择一个版本查看任务</template>
            </div>
            <div style="flex:1;overflow:auto">
              <div v-if="versionIssuesBusy" style="padding:16px;color:#BDBDBD;font-size:12px">加载中…</div>
              <div v-else-if="versionIssuesErr" style="padding:16px;color:#C50F1F;font-size:12px">{{ versionIssuesErr }}</div>
              <table v-else-if="selectedVersion" style="width:100%;border-collapse:collapse;font-size:11px">
                <thead style="background:#FAFAFA;color:#616161;position:sticky;top:0">
                  <tr>
                    <th style="text-align:left;padding:8px 10px">Key</th>
                    <th style="text-align:left;padding:8px 10px">标题</th>
                    <th style="text-align:left;padding:8px 10px">类型</th>
                    <th style="text-align:left;padding:8px 10px">状态</th>
                    <th style="text-align:left;padding:8px 10px">经办人</th>
                    <th style="text-align:left;padding:8px 10px">截止日</th>
                  </tr>
                </thead>
                <tbody>
                  <tr v-for="it in versionIssues" :key="it.key" style="border-top:1px solid #F0F0F0">
                    <td style="padding:8px 10px;white-space:nowrap"><a :href="apiClient.browseUrl(it.key)" target="_blank" style="color:#0F6CBD;text-decoration:none">{{ it.key }}</a></td>
                    <td style="padding:8px 10px">{{ it.summary }}</td>
                    <td style="padding:8px 10px;white-space:nowrap">{{ it.type }}</td>
                    <td style="padding:8px 10px;white-space:nowrap">{{ it.status }}</td>
                    <td style="padding:8px 10px;white-space:nowrap">{{ it.assignee || '-' }}</td>
                    <td style="padding:8px 10px;white-space:nowrap">{{ it.duedate || '-' }}</td>
                  </tr>
                </tbody>
              </table>
              <div v-else style="padding:16px;color:#BDBDBD;font-size:12px">请从左侧选择一个版本查看任务</div>
            </div>
          </div>
        </div>
      </div>
    </div>

    <div v-if="createOpen" style="position:fixed;inset:0;background:rgba(0,0,0,.4);display:flex;align-items:center;justify-content:center;z-index:50">
      <div style="width:min(620px,92vw);max-height:88vh;overflow:auto;background:#FFFFFF;border-radius:8px;box-shadow:0 8px 16px rgba(0,0,0,.14),0 0 2px rgba(0,0,0,.12);display:flex;flex-direction:column">
        <div style="display:flex;align-items:center;justify-content:space-between;padding:16px 20px;border-bottom:1px solid #E0E0E0">
          <h3 style="margin:0;font-size:14px;font-weight:600;color:#0F6CBD">新增任务 · SDCDIGI</h3>
          <button @click="createOpen = false" style="border:none;background:none;cursor:pointer;color:#BDBDBD;font-size:14px">✕</button>
        </div>
        <div style="padding:16px 20px;display:grid;grid-template-columns:1fr 1fr;gap:14px">
          <label style="font-size:12px;color:#616161">
            任务类型 *
            <select v-model="createForm.type" style="width:100%;margin-top:6px">
              <option v-for="t in typeChoices" :key="t" :value="t">{{ t }}</option>
            </select>
          </label>
          <label style="font-size:12px;color:#616161">
            优先级
            <select v-model="createForm.priority" style="width:100%;margin-top:6px">
              <option value="">默认</option>
              <option v-for="p in priorities" :key="p.id" :value="p.name">{{ p.name }}</option>
            </select>
          </label>
          <label style="font-size:12px;color:#616161;grid-column:1/-1">
            标题 *
            <input v-model="createForm.summary" placeholder="请输入任务标题" style="width:100%;margin-top:6px" />
          </label>
          <label style="font-size:12px;color:#616161">
            经办人
            <select v-model="createForm.assignee" style="width:100%;margin-top:6px">
              <option value="">不指定</option>
              <option v-for="u in assignees" :key="u.name" :value="u.displayName">{{ u.displayName }}</option>
            </select>
          </label>
          <label style="font-size:12px;color:#616161">
            所属 Epic
            <select v-model="createForm.epicKey" style="width:100%;margin-top:6px">
              <option value="">不关联</option>
              <option v-for="k in epicOptions" :key="k" :value="k">{{ k }}</option>
            </select>
          </label>
          <label style="font-size:12px;color:#616161">
            截止日
            <input v-model="createForm.duedate" type="date" style="width:100%;margin-top:6px" />
          </label>
          <label style="font-size:12px;color:#616161">
            交付日
            <input v-model="createForm.deliveryDate" type="date" style="width:100%;margin-top:6px" />
          </label>
          <label style="font-size:12px;color:#616161;grid-column:1/-1">
            系统
            <select v-model="createForm.system" style="width:100%;margin-top:6px">
              <option value="">不指定</option>
              <option v-for="s in systemOptions" :key="s" :value="s">{{ s }}</option>
            </select>
          </label>
          <label style="font-size:12px;color:#616161;grid-column:1/-1">
            描述
            <textarea v-model="createForm.description" rows="3" placeholder="可选" style="width:100%;margin-top:6px;resize:vertical"></textarea>
          </label>
          <p v-if="createMsg" style="grid-column:1/-1;font-size:12px;color:#C50F1F;margin:0">{{ createMsg }}</p>
          <p style="grid-column:1/-1;font-size:11px;color:#BDBDBD;margin:0">创建成功后会自动关注该任务，便于跟踪进展。</p>
        </div>
        <div style="display:flex;justify-content:flex-end;gap:10px;padding:12px 20px;border-top:1px solid #E0E0E0">
          <button @click="createOpen = false" style="padding:5px 14px;border:none;background:transparent;cursor:pointer">取消</button>
          <button :disabled="createBusy" @click="submitCreate" style="padding:5px 14px;border:none;background:#0F6CBD;color:#FFFFFF;border-radius:4px;cursor:pointer">
            {{ createBusy ? '创建中…' : '创建并关注' }}
          </button>
        </div>
      </div>
    </div>

    <EditIssueDialog :issue="editing" @closed="onEdited" />
  </div>
</template>
