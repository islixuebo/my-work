<script setup lang="ts">
import { ref, onMounted, computed } from 'vue'
import { apiClient } from '../api/client'
import type { Sprint, Issue, MovedIssue, ReconcileResult, JiraConfig } from '../types'
import EditIssueDialog from './EditIssueDialog.vue'
import DateRange from './DateRange.vue'
import { jqlSearchUrl } from '../api/client'
import { useDateRange } from '../composables/useDateRange'
import { buildIssueTree, useTreeCollapse } from '../composables/useIssueTree'

const props = defineProps<{ config: JiraConfig | null }>()

const sprints = ref<Sprint[]>([])
const selectedId = ref<number | null>(null)
const result = ref<ReconcileResult | null>(null)
const focusSet = ref<Set<string>>(new Set())
const loading = ref(false)
const error = ref('')
const hasBaseline = ref(false)
const genBusy = ref(false)
const report = ref('')
const reportBusy = ref(false)
const reportMsg = ref('')
const reportModel = ref('')
const dateRange = useDateRange()

const currentSprint = computed(() => sprints.value.find(s => s.isCurrent) || sprints.value[0])
const browseBase = computed(() => props.config?.browseUrl)

onMounted(async () => {
  try {
    sprints.value = await apiClient.getSprints()
    try { focusSet.value = new Set(await apiClient.listFocus()) } catch { /* ignore */ }
    if (currentSprint.value) {
      selectedId.value = currentSprint.value.id
      await load()
    }
  } catch (e: any) {
    error.value = '加载 Sprint 失败：' + e.message
  }
})

async function load() {
  if (selectedId.value == null) return
  loading.value = true
  error.value = ''
  report.value = ''
  reportMsg.value = ''
  risk.value = ''
  riskMsg.value = ''
  try {
    try { await apiClient.syncIssues() } catch { /* 同步失败降级用快照 */ }
    const b = await apiClient.getBaseline(selectedId.value)
    hasBaseline.value = !!b
    const r = await apiClient.reconcile(selectedId.value)
    if (r.error === 'no_baseline') {
      result.value = null
      hasBaseline.value = false
    } else {
      result.value = r
    }
  } catch (e: any) {
    error.value = e.message
  } finally {
    loading.value = false
  }
}

async function genBaseline() {
  if (selectedId.value == null || genBusy.value) return
  if (hasBaseline.value && !window.confirm('当前 Sprint 已有基线，重新生成会替换为最新基线（旧基线不再保留），确认继续？')) return
  genBusy.value = true
  error.value = ''
  try {
    await apiClient.createBaseline(selectedId.value)
    report.value = ''
    reportMsg.value = ''
    risk.value = ''
    riskMsg.value = ''
    await load()
  } catch (e: any) {
    error.value = '生成基线失败：' + e.message
  } finally {
    genBusy.value = false
  }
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

async function genReport() {
  if (selectedId.value == null) return
  reportBusy.value = true
  reportMsg.value = ''
  report.value = ''
  try {
    const r = await apiClient.generateReport(selectedId.value)
    if (r.error === 'no_baseline') {
      reportMsg.value = '请先生成本周基线'
    } else if (r.error === 'not_configured') {
      reportMsg.value = '请先在「设置」页配置 DeepSeek'
    } else if (r.error) {
      reportMsg.value = '生成失败：' + r.error
    } else {
      report.value = r.report || ''
      reportModel.value = r.model || ''
    }
  } catch (e: any) {
    reportMsg.value = '生成失败：' + e.message
  } finally {
    reportBusy.value = false
  }
}

async function saveReport() {
  if (!report.value) return
  try {
    await apiClient.saveAIOutput({
      feature: '周报', title: currentSprint.value?.name || `Sprint ${selectedId.value}`,
      content: report.value, model: reportModel.value, refType: 'sprint', refId: String(selectedId.value)
    })
    reportMsg.value = '已保存到 AI 生成历史'
  } catch (e: any) { reportMsg.value = '保存失败：' + e.message }
}

async function saveRisk() {
  if (!risk.value) return
  try {
    await apiClient.saveAIOutput({
      feature: '风险分析', title: currentSprint.value?.name || `Sprint ${selectedId.value}`,
      content: risk.value, model: reportModel.value, refType: 'sprint', refId: String(selectedId.value)
    })
    riskMsg.value = '已保存到 AI 生成历史'
  } catch (e: any) { riskMsg.value = '保存失败：' + e.message }
}

async function copyReport() {
  try {
    await navigator.clipboard.writeText(report.value)
    reportMsg.value = '已复制到剪贴板'
  } catch {
    reportMsg.value = '复制失败，请手动选择文本复制'
  }
}

// —— AI 风险分析 ——
const risk = ref('')
const riskBusy = ref(false)
const riskMsg = ref('')
async function genRisk() {
  if (selectedId.value == null) return
  riskBusy.value = true
  riskMsg.value = ''
  risk.value = ''
  try {
    const r = await apiClient.aiRiskAnalysis(selectedId.value)
    if (r.error === 'no_baseline') riskMsg.value = '请先生成本周基线'
    else if (r.error === 'not_configured') riskMsg.value = '请先在「配置管理」页配置 DeepSeek'
    else if (r.error) riskMsg.value = '分析失败：' + r.error
    else risk.value = r.analysis || ''
  } catch (e: any) {
    riskMsg.value = '分析失败：' + e.message
  } finally {
    riskBusy.value = false
  }
}

function pct(r: number | null) {
  return r == null ? '-' : (r * 100).toFixed(0) + '%'
}

const WEEKDAYS = ['周日', '周一', '周二', '周三', '周四', '周五', '周六']
// ISO 时间戳 → "yyyy-MM-dd（周几）"；按 UTC 解析日期部分，避免时区偏移错位。
function fmtDate(iso: string): string {
  if (!iso || iso.length < 10) return iso || ''
  const day = new Date(iso.slice(0, 10) + 'T00:00:00Z').getUTCDay()
  return `${iso.slice(0, 10)}（${WEEKDAYS[day]}）`
}

// 重点关注的 issue（来自已完成/未完成/新增/逾期，均为 Issue）
const focusKeys = computed<Issue[]>(() => {
  if (!result.value) return []
  const all = [...result.value.completed, ...result.value.undone, ...result.value.added, ...result.value.overdue]
  return all.filter(i => focusSet.value.has(i.key) && dateRange.inRange(i.duedate))
})
const { collapsed, toggleNode } = useTreeCollapse()
const focusTree = computed(() => buildIssueTree(focusKeys.value, collapsed.value))

type Grp = { label: string; items: (Issue | MovedIssue)[]; rows: ReturnType<typeof buildIssueTree<Issue | MovedIssue>> }
const groups = computed<Grp[]>(() => {
  if (!result.value) return []
  const r = result.value
  const f = (items: (Issue | MovedIssue)[]) => {
    const filtered = items.filter(i => dateRange.inRange((i as Issue).duedate || ''))
    return { items: filtered, rows: buildIssueTree(filtered, collapsed.value) }
  }
  const list: Grp[] = [
    { label: '已完成', ...f(r.completed) },
    { label: '未完成', ...f(r.undone) },
    { label: '移走（原周→现周）', ...f(r.moved) },
    { label: '新增', ...f(r.added) },
    { label: '逾期', ...f(r.overdue) }
  ]
  return kpiFilter.value ? list.filter(g => g.label === kpiFilter.value) : list
})

function keyOf(it: Issue | MovedIssue): string { return it.key }
function summaryOf(it: Issue | MovedIssue): string { return it.summary }
function typeOf(it: Issue | MovedIssue): string { return (it as Issue).type || '' }
function statusOf(it: Issue | MovedIssue): string { return (it as Issue).status || '-' }
function statusCategoryOf(it: Issue | MovedIssue): string { return (it as Issue).statusCategory || '' }
function assigneeOf(it: Issue | MovedIssue): string { return (it as Issue).assignee || '-' }
function dueOf(it: Issue | MovedIssue): string { return (it as Issue).duedate || '-' }
function movedOf(it: Issue | MovedIssue): string {
  const m = it as MovedIssue
  return m.fromSprint !== undefined ? `${m.fromSprint} → ${m.toSprint}` : ''
}

// KPI 卡片点击筛选：高亮并只显示对应分组，再点取消
const kpiFilter = ref('')
function toggleKpi(key: string) {
  if (!key) return
  kpiFilter.value = kpiFilter.value === key ? '' : key
}

// 在 JIRA 中按当前筛选查看（当前 Sprint + 截止日范围）
const jqlUrl = computed(() => {
  if (selectedId.value == null) return ''
  const parts = [`project = SDCDIGI`, `sprint = ${selectedId.value}`]
  if (dateRange.startDate) parts.push(`duedate >= "${dateRange.startDate}"`)
  if (dateRange.endDate) parts.push(`duedate <= "${dateRange.endDate}"`)
  return jqlSearchUrl(parts.join(' AND '), props.config?.baseUrl)
})

const focusColumns = [
  { k: 'key', t: 'Key', w: 110 },
  { k: 'summary', t: '标题', w: 0 },
  { k: 'type', t: '类型', w: 90 },
  { k: 'status', t: '状态', w: 130 },
  { k: 'assignee', t: '经办人', w: 110 },
  { k: 'duedate', t: '截止日', w: 110 },
  { k: 'ops', t: '操作', w: 90 },
]
const groupColumns = [
  { k: 'key', t: 'Key', w: 110 },
  { k: 'summary', t: '标题', w: 0 },
  { k: 'type', t: '类型', w: 90 },
  { k: 'status', t: '状态', w: 130 },
  { k: 'assignee', t: '经办人', w: 110 },
  { k: 'duedate', t: '截止日', w: 110 },
  { k: 'moved', t: '移动', w: 120 },
  { k: 'ops', t: '操作', w: 90 },
]

// 编辑任务（弹窗只提交有变化的字段）
const editing = ref<Issue | null>(null)
function openEdit(it: Issue | MovedIssue) {
  const i = it as Issue
  editing.value = {
    key: i.key, project: i.project || '', summary: i.summary, type: i.type || '',
    status: i.status || '', statusCategory: i.statusCategory || '', priority: i.priority || '',
    assignee: i.assignee || '', duedate: i.duedate || '',
    epicKey: i.epicKey || '', sprintId: i.sprintId || 0, system: i.system || ''
  }
}
async function onEdited(updated: Issue | null) {
  editing.value = null
  if (!updated) return
  await load() // 核对结果是基线与快照的差异视图，编辑后整体重算
}
</script>

<template>
  <div style="padding:20px 24px">
    <div v-if="error" style="background:#FDF3F4;color:#C50F1F;border:1px solid #F1B9B9;padding:10px 14px;border-radius:8px;margin-bottom:16px">{{ error }}</div>

    <div style="display:flex;align-items:center;gap:12px;flex-wrap:wrap;background:#FFFFFF;border:1px solid #E0E0E0;border-radius:8px;padding:10px 14px;margin-bottom:16px">
      <label style="font-size:13px;color:#242424">Sprint：</label>
      <select
        :value="selectedId ?? ''"
        @change="selectedId = +(($event.target as HTMLSelectElement).value); load()"
        style="padding:7px 10px;border:1px solid #D1D1D1;border-radius:4px;font-size:13px;min-width:280px"
      >
        <option v-for="s in sprints" :key="s.id" :value="s.id">
          {{ s.name }}（{{ fmtDate(s.startDate) }}~{{ fmtDate(s.endDate) }}）{{ s.isCurrent ? ' · 本周' : '' }}
        </option>
      </select>
      <button :disabled="genBusy" @click="genBaseline" style="padding:5px 14px;border:none;background:#0F6CBD;color:#FFFFFF;border-radius:4px;cursor:pointer">
        {{ genBusy ? '生成中…' : '生成本周基线' }}
      </button>
      <button :disabled="loading" @click="load" style="padding:5px 14px;border:1px solid #D1D1D1;background:#FFFFFF;border-radius:4px;cursor:pointer">
        {{ loading ? '刷新中…' : '刷新核对' }}
      </button>
      <button :disabled="!hasBaseline || reportBusy" @click="genReport" style="padding:5px 14px;border:1px solid #6264A7;background:#FFFFFF;color:#6264A7;border-radius:4px;cursor:pointer">
        {{ reportBusy ? '生成中…' : '生成周报' }}
      </button>
      <button :disabled="!hasBaseline || riskBusy" @click="genRisk" style="padding:5px 14px;border:1px solid #6264A7;background:#FFFFFF;color:#6264A7;border-radius:4px;cursor:pointer">
        {{ riskBusy ? '分析中…' : 'AI 风险分析' }}
      </button>
      <span style="margin-left:auto;display:inline-flex;align-items:center;gap:6px;font-size:12px;color:#616161">
        截止日范围 <DateRange v-model:start="dateRange.startDate" v-model:end="dateRange.endDate" />
      </span>
      <a :href="jqlUrl" target="_blank" title="在 JIRA 中按当前筛选查看" style="color:#0F6CBD;font-size:12px;text-decoration:none;white-space:nowrap">在 JIRA 查看 ↗</a>
    </div>

    <div v-if="!hasBaseline" style="background:#FFF8F0;color:#BC4B00;border:1px solid #E0E0E0;padding:10px 14px;border-radius:8px;margin-bottom:16px">
      尚未生成本周基线，请点击「生成本周基线」锁定周初计划。
    </div>

    <div v-if="result" style="display:grid;grid-template-columns:repeat(auto-fit,minmax(110px,1fr));gap:12px;margin-bottom:20px">
      <div
        v-for="(v, k) in [
          { label:'计划总数', val: result.kpi.total, key:'' },
          { label:'完成数', val: result.kpi.completed, key:'已完成' },
          { label:'未完成', val: result.kpi.undone, key:'未完成' },
          { label:'逾期数', val: result.kpi.overdue, key:'逾期' },
          { label:'移走数', val: result.kpi.moved, key:'移走（原周→现周）' },
          { label:'新增数', val: result.kpi.added, key:'新增' },
          { label:'完成率', val: pct(result.kpi.completionRate), key:'' }
        ]"
        :key="k"
        :title="v.key ? '点击筛选，再点取消' : ''"
        @click="toggleKpi(v.key)"
        :style="{background: kpiFilter && kpiFilter===v.key ? '#F5F5F5' : (v.label==='逾期数' && Number(v.val)>0 ? '#FDF3F4':'#FFFFFF'), border:'1px solid ' + (kpiFilter && kpiFilter===v.key ? '#0F6CBD' : '#E0E0E0'), borderRadius:8, padding:'14px 16px', cursor: v.key ? 'pointer' : 'default'}"
      >
        <div style="font-size:11px;color:#616161">{{ v.label }}</div>
        <div :style="{fontSize:20,fontWeight:600,marginTop:4,color: v.label==='逾期数' && Number(v.val)>0 ? '#C50F1F':'#242424'}">{{ v.val }}</div>
      </div>
    </div>

    <section v-if="report || reportMsg || reportBusy" style="margin-bottom:22px">
      <div style="display:flex;align-items:center;gap:12px">
        <h3 style="font-size:14px;color:#0F6CBD;margin:0">AI 周报<span v-if="reportModel" style="font-size:11px;color:#BDBDBD;font-weight:400;margin-left:8px">{{ reportModel }}</span></h3>
        <button v-if="report" @click="copyReport" style="padding:3px 10px;border:1px solid #6264A7;background:#FFFFFF;color:#6264A7;border-radius:4px;cursor:pointer;font-size:13px">复制</button>
        <button v-if="report" @click="saveReport" style="padding:3px 10px;border:none;background:#0F6CBD;color:#FFFFFF;border-radius:4px;cursor:pointer;font-size:12px">保存历史</button>
      </div>
      <pre v-if="report" style="white-space:pre-wrap;word-break:break-word;background:#FFFFFF;border:1px solid #B6B3DC;border-radius:8px;padding:16px;font-size:12px;line-height:1.7;margin:10px 0 0">{{ report }}</pre>
      <p v-if="reportBusy" style="color:#6264A7;font-size:12px">DeepSeek 正在生成周报，请稍候…</p>
      <p v-if="reportMsg && !report" :style="{fontSize:12,color:reportMsg.startsWith('已复制')?'#0E700E':'#BC4B00'}">{{ reportMsg }}</p>
      <p v-else-if="reportMsg" :style="{fontSize:11,color:'#BDBDBD'}">{{ reportMsg }}</p>
    </section>

    <section v-if="risk || riskMsg || riskBusy" style="margin-bottom:22px">
      <div style="display:flex;align-items:center;gap:10px">
        <h3 style="font-size:14px;color:#0F6CBD;margin:0">AI 风险分析</h3>
        <button v-if="risk" @click="saveRisk" style="padding:3px 10px;border:none;background:#0F6CBD;color:#FFFFFF;border-radius:4px;cursor:pointer;font-size:12px">保存历史</button>
      </div>
      <pre v-if="risk" style="white-space:pre-wrap;word-break:break-word;background:#FFFFFF;border:1px solid #B6B3DC;border-radius:8px;padding:16px;font-size:12px;line-height:1.7;margin:10px 0 0">{{ risk }}</pre>
      <p v-if="riskBusy" style="color:#6264A7;font-size:12px">DeepSeek 正在分析风险，请稍候…</p>
      <p v-if="riskMsg && !risk" style="font-size:12px;color:#BC4B00">{{ riskMsg }}</p>
    </section>

    <section v-if="focusKeys.length" style="margin-bottom:22px">
      <h3 style="font-size:14px;color:#0F6CBD">★ 重点关注（{{ focusKeys.length }}）</h3>
      <table style="width:100%;border-collapse:collapse;background:#FFFFFF;border:1px solid #E0E0E0;border-radius:8px;overflow:hidden;table-layout:fixed">
        <colgroup>
          <col v-for="col in focusColumns" :key="col.k" :style="col.w ? { width: col.w + 'px' } : {}" />
        </colgroup>
        <thead style="background:#FAFAFA;color:#616161;font-size:12px">
          <tr>
            <th v-for="col in focusColumns" :key="col.k" style="text-align:left;padding:6px 12px;white-space:nowrap">{{ col.t }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="row in focusTree" :key="row.it.key" :style="{borderTop:'1px solid #F0F0F0', fontSize:11, background: row.depth ? '#FFF8F0' : '#FFF8F0'}">
            <td :title="row.it.key" :style="{padding:'8px 10px', whiteSpace:'nowrap', overflow:'hidden', textOverflow:'ellipsis', paddingLeft:(10 + row.depth*20)+'px'}">
              <span v-if="row.expandable" @click="toggleNode(row.it.key)" style="cursor:pointer;display:inline-block;width:14px;color:#BDBDBD;user-select:none">{{ collapsed.has(row.it.key) ? '▸' : '▾' }}</span>
              <span v-else style="display:inline-block;width:14px"></span>
              <a :href="apiClient.browseUrl(row.it.key, browseBase)" target="_blank" style="color:#0F6CBD;text-decoration:none">{{ row.it.key }}</a>
            </td>
            <td :title="row.it.summary" :style="{padding:'8px 10px', fontWeight: row.it.type==='Epic' ? 600 : 400}">{{ row.it.summary }}</td>
            <td :title="row.it.type" style="padding:8px 10px;white-space:nowrap">{{ row.it.type }}</td>
            <td :title="row.it.status || '-'" style="padding:8px 10px;white-space:nowrap;overflow:hidden;text-overflow:ellipsis">
              <span :style="{color: row.it.statusCategory === 'done' ? '#0E700E' : '#242424'}">{{ row.it.status || '-' }}</span>
            </td>
            <td :title="row.it.assignee || '-'" style="padding:8px 10px;white-space:nowrap;overflow:hidden;text-overflow:ellipsis">{{ row.it.assignee || '-' }}</td>
            <td :title="row.it.duedate || '-'" style="padding:8px 10px;white-space:nowrap">{{ row.it.duedate || '-' }}</td>
            <td style="padding:8px 10px;text-align:center;white-space:nowrap">
              <button @click="toggleFocus(row.it.key)" :title="focusSet.has(row.it.key) ? '取消关注' : '关注'" style="border:none;background:none;cursor:pointer;color:#D97706;font-size:13px">★</button>
              <button @click="openEdit(row.it)" title="详情 / 编辑并反传 JIRA" style="border:none;background:none;cursor:pointer;color:#0F6CBD;font-size:13px;margin-left:6px">✎</button>
            </td>
          </tr>
        </tbody>
      </table>
    </section>

    <section v-for="grp in groups" :key="grp.label" style="margin-bottom:22px">
      <h3 style="font-size:14px;color:#0F6CBD">{{ grp.label }}（{{ grp.items.length }}）</h3>
      <div v-if="grp.items.length===0" style="color:#BDBDBD;font-size:12px">无</div>
      <table v-else style="width:100%;border-collapse:collapse;background:#FFFFFF;border:1px solid #E0E0E0;border-radius:8px;overflow:hidden;table-layout:fixed">
        <colgroup>
          <col v-for="col in groupColumns" :key="col.k" :style="col.w ? { width: col.w + 'px' } : {}" />
        </colgroup>
        <thead style="background:#FAFAFA;color:#616161;font-size:11px">
          <tr>
            <th v-for="col in groupColumns" :key="col.k" style="text-align:left;padding:8px 10px;white-space:nowrap">{{ col.t }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="row in grp.rows" :key="keyOf(row.it)" :style="{borderTop:'1px solid #F0F0F0', fontSize:11, background: row.depth ? '#F5F5F5' : '#FFFFFF'}">
            <td :title="keyOf(row.it)" :style="{padding:'8px 10px', whiteSpace:'nowrap', overflow:'hidden', textOverflow:'ellipsis', paddingLeft:(10 + row.depth*20)+'px'}">
              <span v-if="row.expandable" @click="toggleNode(keyOf(row.it))" style="cursor:pointer;display:inline-block;width:14px;color:#BDBDBD;user-select:none">{{ collapsed.has(keyOf(row.it)) ? '▸' : '▾' }}</span>
              <span v-else style="display:inline-block;width:14px"></span>
              <a :href="apiClient.browseUrl(keyOf(row.it), browseBase)" target="_blank" style="color:#0F6CBD;text-decoration:none">{{ keyOf(row.it) }}</a>
            </td>
            <td :title="summaryOf(row.it)" :style="{padding:'8px 10px', fontWeight: typeOf(row.it)==='Epic' ? 600 : 400}">{{ summaryOf(row.it) }}</td>
            <td :title="typeOf(row.it)" style="padding:8px 10px;white-space:nowrap">{{ typeOf(row.it) }}</td>
            <td :title="statusOf(row.it)" style="padding:8px 10px;white-space:nowrap;overflow:hidden;text-overflow:ellipsis">
              <span :style="{color: statusCategoryOf(row.it) === 'done' ? '#0E700E' : '#242424'}">{{ statusOf(row.it) }}</span>
            </td>
            <td :title="assigneeOf(row.it)" style="padding:8px 10px;white-space:nowrap;overflow:hidden;text-overflow:ellipsis">{{ assigneeOf(row.it) }}</td>
            <td :title="dueOf(row.it)" style="padding:8px 10px;white-space:nowrap">{{ dueOf(row.it) }}</td>
            <td :title="movedOf(row.it) || ''" style="padding:8px 10px;white-space:nowrap"><span v-if="movedOf(row.it)" style="color:#BC4B00">{{ movedOf(row.it) }}</span></td>
            <td style="padding:8px 10px;text-align:center;white-space:nowrap">
              <button @click="toggleFocus(keyOf(row.it))" :title="focusSet.has(keyOf(row.it)) ? '取消关注' : '关注'" style="border:none;background:none;cursor:pointer;color:#D97706;font-size:13px">{{ focusSet.has(keyOf(row.it)) ? '★' : '☆' }}</button>
              <button @click="openEdit(row.it)" title="详情 / 编辑并反传 JIRA" style="border:none;background:none;cursor:pointer;color:#0F6CBD;font-size:13px;margin-left:6px">✎</button>
            </td>
          </tr>
        </tbody>
      </table>
    </section>

    <EditIssueDialog :issue="editing" @closed="onEdited" />
  </div>
</template>
