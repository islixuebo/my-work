<script setup lang="ts">
import { ref, computed, inject, onMounted, type Ref } from 'vue'
import { apiClient, jqlSearchUrl } from '../api/client'
import type { Issue, JiraConfig, Release } from '../types'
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
const filterSystem = ref<string[]>([])
const onlyFocus = ref(false)
const onlyUndone = ref(true)
const searchText = ref('')
const focusSet = ref<Set<string>>(new Set())
const dateRange = useDateRange()

const typeOptions = computed(() => [...new Set(issues.value.map(i => i.type))].filter(Boolean).sort())
const statusOptions = computed(() => [...new Set(issues.value.map(i => i.status))].filter(Boolean).sort())
const systemOptions = computed(() => [...new Set(issues.value.map(i => i.system))].filter(Boolean).sort())
const undoneCount = computed(() => issues.value.filter(i => i.statusCategory !== 'done').length)

const editing = ref<Issue | null>(null)
function onEdited(updated: Issue | null) {
  editing.value = null
  if (!updated) return
  const idx = issues.value.findIndex(i => i.key === updated.key)
  if (idx >= 0) issues.value[idx] = { ...issues.value[idx], ...updated }
}

const filteredIssues = computed(() => issues.value.filter(i =>
  matchesKpi(i) &&
  (!onlyUndone.value || i.statusCategory !== 'done') &&
  (!filterType.value.length || filterType.value.includes(i.type)) &&
  (!filterStatus.value.length || filterStatus.value.includes(i.status)) &&
  (!filterSystem.value.length || filterSystem.value.includes(i.system)) &&
  (!onlyFocus.value || focusSet.value.has(i.key)) &&
  dateRange.inRange(i.deliveryDate || i.duedate) &&
  (!searchText.value || i.summary.toLowerCase().includes(searchText.value.toLowerCase()) || i.key.toLowerCase().includes(searchText.value.toLowerCase()))
))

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

// 顶部 KPI：总数/已完成/未完结/逾期/完成率，逾期按交付日（缺失回退截止日）
const today = new Date().toLocaleDateString('sv-SE')
const kpi = computed(() => {
  const all = issues.value
  const done = all.filter(i => i.statusCategory === 'done').length
  const overdue = all.filter(i => {
    const d = i.deliveryDate || i.duedate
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
  const d = i.deliveryDate || i.duedate
  return i.statusCategory !== 'done' && !!d && d < today
}

// 右上角「在 JIRA 查看」：按当前筛选拼 JQL
const config = inject<Ref<JiraConfig | null>>('config')
function quoteList(arr: string[]) { return arr.map(s => `"${s}"`).join(', ') }
const jqlUrl = computed(() => {
  const parts = ['project = SDCDN']
  if (kpiFilter.value === 'done') parts.push('statusCategory = done')
  else if (kpiFilter.value === 'undone' || onlyUndone.value) parts.push('statusCategory != done')
  if (kpiFilter.value === 'overdue') parts.push('(cf[10300] < startOfDay() OR duedate < startOfDay())')
  if (filterType.value.length) parts.push(`issuetype IN (${quoteList(filterType.value)})`)
  if (filterStatus.value.length) parts.push(`status IN (${quoteList(filterStatus.value)})`)
  if (filterSystem.value.length) parts.push(`cf[10348] IN (${quoteList(filterSystem.value)})`)
  if (dateRange.startDate) parts.push(`(cf[10300] >= "${dateRange.startDate}" OR duedate >= "${dateRange.startDate}")`)
  if (dateRange.endDate) parts.push(`(cf[10300] <= "${dateRange.endDate}" OR duedate <= "${dateRange.endDate}")`)
  if (searchText.value) parts.push(`text ~ "${searchText.value}"`)
  return jqlSearchUrl(parts.join(' AND '), config?.value?.baseUrl)
})

const hasFilter = computed(() => !!kpiFilter.value || onlyUndone.value !== true || filterType.value.length > 0 || filterStatus.value.length > 0 || filterSystem.value.length > 0 || onlyFocus.value || !!dateRange.startDate || !!dateRange.endDate || searchText.value)
function clearFilters() {
  kpiFilter.value = ''
  onlyUndone.value = true
  filterType.value = []
  filterStatus.value = []
  filterSystem.value = []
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
    const r = await apiClient.aiEpicSummary('SDCDN', k === '未关联数字化项目' ? '' : k)
    if (r.error === 'not_configured') aiSummaries.value = { ...aiSummaries.value, [k]: { error: '请先在「配置管理」页配置 DeepSeek' } }
    else if (r.error) aiSummaries.value = { ...aiSummaries.value, [k]: { error: r.message || r.error } }
    else aiSummaries.value = { ...aiSummaries.value, [k]: { text: r.summary || '（无摘要）' } }
  } catch (e: any) {
    aiSummaries.value = { ...aiSummaries.value, [k]: { error: '生成失败：' + e.message } }
  }
}

async function load() {
  loading.value = true
  error.value = ''
  try {
    try { await apiClient.syncIssues() } catch { /* 同步失败降级用快照 */ }
    try { focusSet.value = new Set(await apiClient.listFocus()) } catch { /* ignore */ }
    issues.value = await apiClient.getRequirements()
  } catch (e: any) {
    error.value = e.message
  } finally {
    loading.value = false
  }
}

onMounted(load)

// —— 发布版本（仅已完成需求，回写 JIRA fixVersions）——
const releaseOpen = ref(false)
const releaseVersion = ref('')
const releaseSelected = ref<string[]>([])
const releaseBusy = ref(false)
const releaseMsg = ref('')
const releaseRecords = ref<Release[]>([])
const completedIssues = computed(() => issues.value.filter(i => i.statusCategory === 'done'))
const unversionedIssues = computed(() => completedIssues.value.filter(i => !i.version))
function todayStr() {
  const d = new Date()
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
}

async function loadReleaseRecords() {
  try {
    releaseRecords.value = (await apiClient.listReleases('SDCDN', 10)).records
  } catch { /* ignore */ }
}

function openRelease() {
  releaseMsg.value = ''
  releaseVersion.value = todayStr()
  releaseSelected.value = unversionedIssues.value.map(i => i.key)
  releaseOpen.value = true
  loadReleaseRecords()
}

async function submitRelease() {
  const version = releaseVersion.value.trim()
  if (!version) { releaseMsg.value = '请输入版本号'; return }
  if (!releaseSelected.value.length) { releaseMsg.value = '请至少选择一条已完成需求'; return }
  releaseBusy.value = true
  releaseMsg.value = ''
  try {
    const r = await apiClient.publishRelease({ project: 'SDCDN', version, issueKeys: releaseSelected.value })
    if (!r.ok) {
      releaseMsg.value = r.error || '发布失败'
      if (r.failed?.length) releaseMsg.value += '：' + r.failed.join('；')
      return
    }
    releaseOpen.value = false
    releaseVersion.value = ''
    await load()
  } catch (e: any) {
    releaseMsg.value = '发布失败：' + e.message
  } finally {
    releaseBusy.value = false
  }
}

const columns = [
  { k: 'key', t: 'Key', w: 110 },
  { k: 'summary', t: '标题', w: 0 },
  { k: 'system', t: '系统', w: 110 },
  { k: 'type', t: '类型', w: 90 },
  { k: 'status', t: '状态', w: 130 },
  { k: 'assignee', t: '经办人', w: 110 },
  { k: 'deliveryDate', t: '交付日', w: 100 },
  { k: 'version', t: '版本', w: 110 },
  { k: 'ops', t: '操作', w: 90 },
]
</script>

<template>
  <div style="padding:20px 24px">
    <div v-if="error" style="background:#FDF3F4;color:#C50F1F;border:1px solid #F1B9B9;padding:10px 14px;border-radius:8px;margin-bottom:16px">{{ error }}</div>

    <div style="display:grid;grid-template-columns:repeat(auto-fit,minmax(110px,1fr));gap:12px;margin-bottom:16px">
      <div
        v-for="(v, k) in [
          { label:'需求总数', val: kpi.total, red:false, key:'' },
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

    <div style="display:flex;align-items:center;gap:12px;margin-bottom:14px">
      <h2 style="margin:0;font-size:18px">数字化需求</h2>
      <span style="color:#616161;font-size:12px">
        SDCDN 项目 · 未完结 <b style="color:#242424">{{ undoneCount }}</b> / 全部 {{ issues.length }} 条
      </span>
      <button :disabled="loading" @click="load" style="padding:3px 10px;border:1px solid #D1D1D1;background:#FFFFFF;border-radius:4px;cursor:pointer;font-size:11px">
        {{ loading ? '同步中…' : '刷新' }}
      </button>
      <button @click="openRelease" style="padding:5px 14px;border:none;background:#0F6CBD;color:#FFFFFF;border-radius:4px;cursor:pointer">发布版本</button>
      <a :href="jqlUrl" target="_blank" title="在 JIRA 中按当前筛选查看" style="margin-left:auto;color:#0F6CBD;font-size:12px;text-decoration:none;white-space:nowrap">在 JIRA 查看 ↗</a>
    </div>

    <div style="display:flex;gap:10px;flex-wrap:wrap;align-items:center;margin-bottom:14px;background:#FFFFFF;border:1px solid #E0E0E0;border-radius:8px;padding:10px 14px">
      <MultiSelect v-model="filterSystem" :options="systemOptions" placeholder="全部系统" />
      <MultiSelect v-model="filterType" :options="typeOptions" placeholder="全部类型" />
      <MultiSelect v-model="filterStatus" :options="statusOptions" placeholder="全部状态" />
      <DateRange v-model:start="dateRange.startDate" v-model:end="dateRange.endDate" />
      <label style="font-size:12px;color:#242424;display:flex;align-items:center;gap:4px;cursor:pointer">
        <input type="checkbox" v-model="onlyUndone" />只看未完结
      </label>
      <label style="font-size:12px;color:#242424;display:flex;align-items:center;gap:4px;cursor:pointer">
        <input type="checkbox" v-model="onlyFocus" />只看关注
      </label>
      <input
        v-model="searchText"
        placeholder="搜索 Key 或标题…"
        style="flex:1;min-width:180px;padding:6px 10px;border:1px solid #D1D1D1;border-radius:4px;font-size:12px"
      />
      <span v-if="hasFilter" style="font-size:11px;color:#BDBDBD;cursor:pointer;white-space:nowrap" @click="clearFilters">清除</span>
    </div>

    <div v-if="!epicGroups.length" style="color:#BDBDBD;font-size:12px;background:#FFFFFF;border:1px solid #E0E0E0;border-radius:8px;padding:16px">
      {{ loading ? '加载中…' : '当前无匹配需求。' }}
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
            <td :title="row.it.system || '-'" style="padding:8px 10px;white-space:nowrap;overflow:hidden;text-overflow:ellipsis">{{ row.it.system || '-' }}</td>
            <td :title="row.it.type" style="padding:8px 10px;white-space:nowrap">{{ row.it.type }}</td>
            <td :title="row.it.status" style="padding:8px 10px;white-space:nowrap;overflow:hidden;text-overflow:ellipsis">
              <span :style="{color: row.it.statusCategory==='done' ? '#0E700E' : '#242424'}">{{ row.it.status }}</span>
            </td>
            <td :title="row.it.assignee || '-'" style="padding:8px 10px;white-space:nowrap;overflow:hidden;text-overflow:ellipsis">{{ row.it.assignee || '-' }}</td>
            <td :title="row.it.deliveryDate || '-'" style="padding:8px 10px;white-space:nowrap">{{ row.it.deliveryDate || '-' }}</td>
            <td :title="row.it.version || '-'" style="padding:8px 10px;white-space:nowrap;overflow:hidden;text-overflow:ellipsis;color:#0F6CBD">{{ row.it.version || '-' }}</td>
            <td style="padding:8px 10px;text-align:center;white-space:nowrap">
              <button @click="toggleFocus(row.it.key)" :title="focusSet.has(row.it.key) ? '取消关注' : '关注'" style="border:none;background:none;cursor:pointer;color:#D97706;font-size:13px">{{ focusSet.has(row.it.key) ? '★' : '☆' }}</button>
              <button @click="editing = row.it" title="详情 / 编辑并反传 JIRA" style="border:none;background:none;cursor:pointer;color:#0F6CBD;font-size:13px;margin-left:6px">✎</button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <div v-if="releaseOpen" style="position:fixed;inset:0;background:rgba(0,0,0,.4);display:flex;align-items:center;justify-content:center;z-index:50">
      <div style="width:min(760px,92vw);max-height:88vh;overflow:auto;background:#FFFFFF;border-radius:8px;box-shadow:0 8px 16px rgba(0,0,0,.14),0 0 2px rgba(0,0,0,.12);display:flex;flex-direction:column">
        <div style="display:flex;align-items:center;justify-content:space-between;padding:16px 20px;border-bottom:1px solid #E0E0E0">
          <h3 style="margin:0;font-size:14px;font-weight:600;color:#0F6CBD">发布版本</h3>
          <button @click="releaseOpen = false" style="border:none;background:none;cursor:pointer;color:#BDBDBD;font-size:14px">✕</button>
        </div>
        <div style="padding:16px 20px">
          <div style="display:flex;align-items:center;gap:12px;margin-bottom:12px">
            <label style="font-size:12px;color:#616161">版本号</label>
            <input v-model="releaseVersion" placeholder="如：25H2 / WK2548" style="flex:1" />
          </div>
          <div style="display:flex;align-items:center;justify-content:space-between;margin-bottom:6px">
            <span style="font-size:12px;color:#616161">已完成需求（默认勾选无版本号项 {{ unversionedIssues.length }} 条 / 共 {{ completedIssues.length }} 条）</span>
            <span>
              <button @click="releaseSelected = completedIssues.map(i => i.key)" style="border:none;background:none;color:#0F6CBD;cursor:pointer;font-size:12px">全选</button>
              <button @click="releaseSelected = []" style="border:none;background:none;color:#616161;cursor:pointer;font-size:12px;margin-left:8px">取消全选</button>
            </span>
          </div>
          <div style="max-height:300px;overflow:auto;border:1px solid #E0E0E0;border-radius:8px">
            <table style="width:100%;border-collapse:collapse">
              <thead style="background:#FAFAFA;color:#616161;font-size:12px;position:sticky;top:0">
                <tr>
                  <th style="width:46px;text-align:center;padding:6px 10px"></th>
                  <th style="text-align:left;padding:6px 10px">Key</th>
                  <th style="text-align:left;padding:6px 10px">标题</th>
                  <th style="text-align:left;padding:6px 10px">系统</th>
                  <th style="text-align:left;padding:6px 10px">当前版本</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="i in completedIssues" :key="i.key" style="border-top:1px solid #F0F0F0">
                  <td style="text-align:center;padding:6px 10px"><input type="checkbox" :value="i.key" v-model="releaseSelected" /></td>
                  <td style="padding:6px 10px;white-space:nowrap;color:#0F6CBD">{{ i.key }}</td>
                  <td :title="i.summary" style="padding:6px 10px;white-space:nowrap;overflow:hidden;text-overflow:ellipsis;max-width:340px">{{ i.summary }}</td>
                  <td style="padding:6px 10px;white-space:nowrap">{{ i.system || '-' }}</td>
                  <td style="padding:6px 10px;white-space:nowrap">{{ i.version || '-' }}</td>
                </tr>
                <tr v-if="!completedIssues.length"><td colspan="5" style="padding:16px;text-align:center;color:#BDBDBD">暂无已完成需求</td></tr>
              </tbody>
            </table>
          </div>
          <p v-if="releaseMsg" style="font-size:12px;color:#C50F1F;margin:8px 0 0">{{ releaseMsg }}</p>

          <div v-if="releaseRecords.length" style="margin-top:16px;border-top:1px solid #E0E0E0;padding-top:12px">
            <div style="font-size:12px;color:#616161;margin-bottom:6px">最近发布</div>
            <div v-for="r in releaseRecords" :key="r.id" style="display:flex;gap:12px;font-size:12px;padding:4px 0;color:#242424">
              <span style="color:#0F6CBD;font-weight:600">{{ r.version }}</span>
              <span>{{ r.count }} 条</span>
              <span style="color:#BDBDBD">{{ new Date(r.releasedAt).toLocaleString('zh-CN', { hour12: false }) }}</span>
              <span style="color:#BDBDBD;overflow:hidden;text-overflow:ellipsis;white-space:nowrap">{{ r.issueKeys.join('、') }}</span>
            </div>
          </div>
        </div>
        <div style="display:flex;justify-content:flex-end;gap:10px;padding:12px 20px;border-top:1px solid #E0E0E0">
          <button @click="releaseOpen = false" style="padding:5px 14px;border:none;background:transparent;cursor:pointer">取消</button>
          <button :disabled="releaseBusy" @click="submitRelease" style="padding:5px 14px;border:none;background:#0F6CBD;color:#FFFFFF;border-radius:4px;cursor:pointer">
            {{ releaseBusy ? '发布中…' : '确认发布' }}
          </button>
        </div>
      </div>
    </div>

    <EditIssueDialog :issue="editing" @closed="onEdited" />
  </div>
</template>
