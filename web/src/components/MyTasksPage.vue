<script setup lang="ts">
import { ref, computed, inject, onMounted, type Ref } from 'vue'
import { apiClient, jqlSearchUrl } from '../api/client'
import type { Issue, JiraConfig } from '../types'
import MultiSelect from './MultiSelect.vue'
import DateRange from './DateRange.vue'
import EditIssueDialog from './EditIssueDialog.vue'
import { useTableSort } from '../composables/useTableSort'
import { useDateRange } from '../composables/useDateRange'

const issues = ref<Issue[]>([])
const user = ref('')
const projectsName = ref<Record<string, string>>({})
const loading = ref(false)
const error = ref('')

const filterProject = ref<string[]>([])
const filterType = ref<string[]>([])
const filterStatus = ref<string[]>([])
const onlyUndone = ref(true)
const onlyFocus = ref(false)
const searchText = ref('')
const focusSet = ref<Set<string>>(new Set())
const dateRange = useDateRange()

// 项目显示：中文名 (KEY)，无中文名时仅 KEY
function projectLabel(key: string): string {
  const name = projectsName.value[key]
  if (!name || key === '未关联项目') return key
  return `${name} (${key})`
}
const projectOptions = computed(() => [...new Set(issues.value.map(i => i.project || '未关联项目'))].sort().map(projectLabel))
const typeOptions = computed(() => [...new Set(issues.value.map(i => i.type))].filter(Boolean).sort())
const statusOptions = computed(() => [...new Set(issues.value.map(i => i.status))].filter(Boolean).sort())
const undoneCount = computed(() => issues.value.filter(i => i.statusCategory !== 'done').length)

// 展示日期：数字化需求（SDCDN）用交付日（缺失回退截止日），其他项目用截止日
function dateOf(i: Issue): string {
  return i.project === 'SDCDN' ? (i.deliveryDate || i.duedate || '') : (i.duedate || '')
}

const filteredIssues = computed(() => issues.value.filter(i =>
  matchesKpi(i) &&
  (!filterProject.value.length || filterProject.value.includes(projectLabel(i.project || '未关联项目'))) &&
  (!onlyUndone.value || i.statusCategory !== 'done') &&
  (!filterType.value.length || filterType.value.includes(i.type)) &&
  (!filterStatus.value.length || filterStatus.value.includes(i.status)) &&
  (!onlyFocus.value || focusSet.value.has(i.key)) &&
  dateRange.inRange(dateOf(i)) &&
  (!searchText.value || i.summary.toLowerCase().includes(searchText.value.toLowerCase()) || i.key.toLowerCase().includes(searchText.value.toLowerCase()))
))

const { sortKey, sortDir, sortBy, icon, sorted: sortedIssues } = useTableSort<Issue>(
  filteredIssues,
  (i, k) => k === 'focus' ? (focusSet.value.has(i.key) ? 1 : 0) : (i as any)[k]
)
// 用户选中的列排序（供树形视图复用，否则平铺/树形排序结果不一致）
function compareByColumn(a: Issue, b: Issue): number {
  if (!sortKey.value) return 0
  const av = (sortKey.value === 'focus' ? (focusSet.value.has(a.key) ? 1 : 0) : (a as any)[sortKey.value]) ?? ''
  const bv = (sortKey.value === 'focus' ? (focusSet.value.has(b.key) ? 1 : 0) : (b as any)[sortKey.value]) ?? ''
  const na = Number(av), nb = Number(bv)
  const dir = sortDir.value === 'asc' ? 1 : -1
  if (av !== '' && bv !== '' && !isNaN(na) && !isNaN(nb)) return (na - nb) * dir
  return String(av).localeCompare(String(bv), 'zh-CN') * dir
}

// 按项目分组（跨项目取「与我相关」任务）
const projectGroups = computed(() => {
  const m = new Map<string, Issue[]>()
  for (const i of sortedIssues.value) {
    const p = i.project || '未关联项目'
    if (!m.has(p)) m.set(p, [])
    m.get(p)!.push(i)
  }
  return [...m.entries()].sort((a, b) => b[1].length - a[1].length)
})

// —— 树型展示：项目 → Epic → 任务 → 子任务 ——
interface TreeRow { it: Issue; depth: number; expandable: boolean }
const collapsed = ref<Set<string>>(new Set())
function toggleNode(key: string) {
  const next = new Set(collapsed.value)
  if (next.has(key)) next.delete(key)
  else next.add(key)
  collapsed.value = next
}

const projectTrees = computed(() => {
  const out: { project: string; label: string; count: number; rows: TreeRow[] }[] = []
  for (const [project, items] of projectGroups.value) {
    const byKey = new Map<string, Issue>()
    for (const i of items) byKey.set(i.key, i)
    // 挂接关系：子任务挂父任务；任务挂 Epic；父任务不在结果集时挂 Epic 或作为顶层
    const childrenOf = new Map<string, Issue[]>()
    const roots: Issue[] = []
    for (const i of items) {
      const pk = i.parentKey
      if (pk && byKey.has(pk)) {
        if (!childrenOf.has(pk)) childrenOf.set(pk, [])
        childrenOf.get(pk)!.push(i)
        continue
      }
      const ek = i.epicKey
      if (ek && byKey.has(ek)) {
        if (!childrenOf.has(ek)) childrenOf.set(ek, [])
        childrenOf.get(ek)!.push(i)
        continue
      }
      roots.push(i)
    }
    const sortIssues = (arr: Issue[]) => [...arr].sort((a, b) => {
      const ca = childrenOf.get(a.key)?.length ?? 0
      const cb = childrenOf.get(b.key)?.length ?? 0
      if (ca !== cb) return cb - ca // 有子节点的（Epic/父任务）在前
      const byCol = compareByColumn(a, b)
      return byCol !== 0 ? byCol : a.key.localeCompare(b.key)
    })
    const rows: TreeRow[] = []
    const walk = (list: Issue[], depth: number) => {
      for (const it of sortIssues(list)) {
        const kids = childrenOf.get(it.key) || []
        rows.push({ it, depth, expandable: kids.length > 0 })
        if (kids.length && !collapsed.value.has(it.key)) walk(kids, depth + 1)
      }
    }
    walk(roots, 0)
    out.push({ project, label: projectLabel(project), count: items.length, rows })
  }
  return out
})

// 顶部 KPI：总数/已完成/未完结/逾期/完成率，逾期按展示日期（SDCDN 交付日，其他截止日）
const today = new Date().toLocaleDateString('sv-SE')
const kpi = computed(() => {
  const all = issues.value
  const done = all.filter(i => i.statusCategory === 'done').length
  const overdue = all.filter(i => {
    const d = dateOf(i)
    return i.statusCategory !== 'done' && d && d < today
  }).length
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
  const d = dateOf(i)
  return i.statusCategory !== 'done' && !!d && d < today
}

// 右上角「在 JIRA 查看」：按当前筛选拼 JQL
const config = inject<Ref<JiraConfig | null>>('config')
function quoteList(arr: string[]) { return arr.map(s => `"${s}"`).join(', ') }
function projectKeyFromLabel(label: string): string {
  const m = label.match(/\(([^)]+)\)$/)
  return m ? m[1] : label
}
const jqlUrl = computed(() => {
  const parts = ['(assignee = currentUser() OR reporter = currentUser())']
  if (kpiFilter.value === 'done') parts.push('statusCategory = done')
  else if (kpiFilter.value === 'undone' || onlyUndone.value) parts.push('statusCategory != done')
  if (kpiFilter.value === 'overdue') parts.push('(cf[10300] < startOfDay() OR duedate < startOfDay())')
  if (filterProject.value.length) parts.push(`project IN (${quoteList(filterProject.value.map(projectKeyFromLabel))})`)
  if (filterType.value.length) parts.push(`issuetype IN (${quoteList(filterType.value)})`)
  if (filterStatus.value.length) parts.push(`status IN (${quoteList(filterStatus.value)})`)
  if (dateRange.startDate) parts.push(`(cf[10300] >= "${dateRange.startDate}" OR duedate >= "${dateRange.startDate}")`)
  if (dateRange.endDate) parts.push(`(cf[10300] <= "${dateRange.endDate}" OR duedate <= "${dateRange.endDate}")`)
  if (searchText.value) parts.push(`text ~ "${searchText.value}"`)
  return jqlSearchUrl(parts.join(' AND '), config?.value?.baseUrl)
})

const hasFilter = computed(() => !!kpiFilter.value || onlyUndone.value !== true || filterProject.value.length > 0 || filterType.value.length > 0 || filterStatus.value.length > 0 || onlyFocus.value || !!dateRange.startDate || !!dateRange.endDate || searchText.value)
function clearFilters() {
  kpiFilter.value = ''
  onlyUndone.value = true
  filterProject.value = []
  filterType.value = []
  filterStatus.value = []
  onlyFocus.value = false
  dateRange.clear()
  searchText.value = ''
}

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
    const r = await apiClient.getMyIssues()
    user.value = r.user
    projectsName.value = r.projects || {}
    issues.value = r.issues
  } catch (e: any) {
    error.value = e.message
  } finally {
    loading.value = false
  }
}

onMounted(load)

const columns = [
  { k: 'key', t: 'Key', w: 110 },
  { k: 'summary', t: '标题', w: 0 },
  { k: 'type', t: '类型', w: 90 },
  { k: 'status', t: '状态', w: 130 },
  { k: 'assignee', t: '经办人', w: 110 },
  { k: 'epicKey', t: 'Epic', w: 110 },
  { k: 'duedate', t: '日期', w: 100 },
  { k: 'ops', t: '操作', w: 90 },
]

const editing = ref<Issue | null>(null)
function onEdited(updated: Issue | null) {
  editing.value = null
  if (!updated) return
  const idx = issues.value.findIndex(i => i.key === updated.key)
  if (idx >= 0) issues.value[idx] = { ...issues.value[idx], ...updated }
}
</script>

<template>
  <div style="padding:20px 24px">
    <div v-if="error" style="background:#fef2f2;color:#b91c1c;border:1px solid #fecaca;padding:10px 14px;border-radius:8px;margin-bottom:16px">{{ error }}</div>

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
        :style="{background: kpiFilter && kpiFilter===v.key ? '#e8f0fe' : (v.red ? '#fff0f0' : '#fff'), border:'1px solid ' + (kpiFilter && kpiFilter===v.key ? '#1a73e8' : (v.red ? '#fecaca' : '#e5e6eb')), borderRadius:10, padding:'14px 16px', cursor: v.key ? 'pointer' : 'default'}"
      >
        <div style="font-size:12px;color:#6b7280">{{ v.label }}</div>
        <div :style="{fontSize:24,fontWeight:600,marginTop:4,color: v.red ? '#b91c1c' : '#1f2329'}">{{ v.val }}</div>
      </div>
    </div>

    <div style="display:flex;align-items:center;gap:12px;margin-bottom:16px">
      <h2 style="margin:0;font-size:20px">我的任务</h2>
      <span style="color:#6b7280;font-size:14px">
        {{ user || '当前用户' }} 相关（经办或报告）· 未完结 <b style="color:#1f2329">{{ undoneCount }}</b> / 全部 {{ issues.length }} 条
      </span>
      <button :disabled="loading" @click="load" style="padding:4px 12px;border:1px solid #d1d5db;background:#fff;border-radius:6px;cursor:pointer;font-size:12px">
        {{ loading ? '同步中…' : '刷新' }}
      </button>
      <a :href="jqlUrl" target="_blank" title="在 JIRA 中按当前筛选查看" style="margin-left:auto;color:#1a73e8;font-size:13px;text-decoration:none;white-space:nowrap">在 JIRA 查看 ↗</a>
    </div>

    <div style="display:flex;gap:10px;flex-wrap:wrap;align-items:center;margin-bottom:14px;background:#fff;border:1px solid #e5e6eb;border-radius:8px;padding:10px 14px">
      <MultiSelect v-model="filterProject" :options="projectOptions" placeholder="全部项目" />
      <MultiSelect v-model="filterType" :options="typeOptions" placeholder="全部类型" />
      <MultiSelect v-model="filterStatus" :options="statusOptions" placeholder="全部状态" />
      <DateRange v-model:start="dateRange.startDate" v-model:end="dateRange.endDate" />
      <label style="font-size:13px;color:#374151;display:flex;align-items:center;gap:4px;cursor:pointer">
        <input type="checkbox" v-model="onlyUndone" />只看未完结
      </label>
      <label style="font-size:13px;color:#374151;display:flex;align-items:center;gap:4px;cursor:pointer">
        <input type="checkbox" v-model="onlyFocus" />只看关注
      </label>
      <input
        v-model="searchText"
        placeholder="搜索 Key 或标题…"
        style="flex:1;min-width:180px;padding:6px 10px;border:1px solid #d1d5db;border-radius:6px;font-size:13px"
      />
      <span v-if="hasFilter" style="font-size:12px;color:#9ca3af;cursor:pointer" @click="clearFilters">清除</span>
    </div>

    <div v-if="!projectTrees.length" style="color:#9ca3af;font-size:13px;background:#fff;border:1px solid #e5e6eb;border-radius:8px;padding:16px">
      {{ loading ? '加载中…' : '当前无匹配任务。' }}
    </div>
    <div v-for="grp in projectTrees" :key="grp.project" style="margin-bottom:18px">
      <h3 style="font-size:15px;margin:0 0 6px;color:#1a73e8">{{ grp.label }}<span style="color:#9ca3af;font-weight:400;font-size:12px;margin-left:8px">{{ grp.count }} 条</span></h3>
      <table style="width:100%;border-collapse:collapse;background:#fff;border:1px solid #e5e6eb;border-radius:8px;overflow:hidden;table-layout:fixed">
        <colgroup>
          <col v-for="col in columns" :key="col.k" :style="col.w ? { width: col.w + 'px' } : {}" />
        </colgroup>
        <thead style="background:#fafafa;color:#6b7280;font-size:12px">
          <tr>
            <th v-for="col in columns" :key="col.k"
              @click="sortBy(col.k)" style="text-align:left;padding:8px 10px;cursor:pointer;user-select:none;white-space:nowrap">
              {{ col.t }} <span style="color:#b0b6bf;font-size:10px">{{ icon(col.k) }}</span>
            </th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="row in grp.rows" :key="row.it.key" :style="{borderTop:'1px solid #f0f1f2', fontSize:13, background: row.depth ? '#fafbfc' : '#fff'}">
            <td :title="row.it.key" :style="{padding:'8px 10px', whiteSpace:'nowrap', overflow:'hidden', textOverflow:'ellipsis', paddingLeft:(10 + row.depth*20)+'px'}">
              <span v-if="row.expandable" @click="toggleNode(row.it.key)" style="cursor:pointer;display:inline-block;width:14px;color:#9ca3af;user-select:none">{{ collapsed.has(row.it.key) ? '▸' : '▾' }}</span>
              <span v-else style="display:inline-block;width:14px"></span>
              <a :href="apiClient.browseUrl(row.it.key)" target="_blank" style="color:#1a73e8;text-decoration:none">{{ row.it.key }}</a>
            </td>
            <td :title="row.it.summary" :style="{padding:'8px 10px', fontWeight: row.it.type==='Epic' ? 600 : 400, color: row.it.type==='Epic' ? '#1a73e8' : '#1f2329'}">{{ row.it.summary }}</td>
            <td :title="row.it.type" style="padding:8px 10px;white-space:nowrap">{{ row.it.type }}</td>
            <td :title="row.it.status" style="padding:8px 10px;white-space:nowrap;overflow:hidden;text-overflow:ellipsis">
              <span :style="{color: row.it.statusCategory==='done' ? '#15803d' : '#374151'}">{{ row.it.status }}</span>
            </td>
            <td :title="row.it.assignee || '-'" style="padding:8px 10px;white-space:nowrap;overflow:hidden;text-overflow:ellipsis">{{ row.it.assignee || '-' }}</td>
            <td :title="row.it.epicKey || '-'" style="padding:8px 10px;white-space:nowrap;overflow:hidden;text-overflow:ellipsis">{{ row.it.epicKey || '-' }}</td>
            <td :title="dateOf(row.it) || '-'" style="padding:8px 10px;white-space:nowrap">{{ dateOf(row.it) || '-' }}</td>
            <td style="padding:8px 10px;text-align:center;white-space:nowrap">
              <button @click="toggleFocus(row.it.key)" :title="focusSet.has(row.it.key) ? '取消关注' : '关注'" style="border:none;background:none;cursor:pointer;color:#d97706;font-size:14px">{{ focusSet.has(row.it.key) ? '★' : '☆' }}</button>
              <button @click="editing = row.it" title="详情 / 编辑并反传 JIRA" style="border:none;background:none;cursor:pointer;color:#1a73e8;font-size:14px;margin-left:6px">✎</button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <EditIssueDialog :issue="editing" @closed="onEdited" />
  </div>
</template>
