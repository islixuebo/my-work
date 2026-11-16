<script setup lang="ts">
import { ref, computed, inject, onMounted, type Ref } from 'vue'
import { apiClient, jqlSearchUrl } from '../api/client'
import type { HomeSummary, Issue, JiraConfig } from '../types'
import EditIssueDialog from './EditIssueDialog.vue'
import DateRange from './DateRange.vue'
import { useDateRange } from '../composables/useDateRange'
import { buildIssueTree, useTreeCollapse } from '../composables/useIssueTree'

const emit = defineEmits(['focusChanged'])

const summary = ref<HomeSummary | null>(null)
const loading = ref(false)
const error = ref('')
const dateRange = useDateRange()
const config = inject<Ref<JiraConfig | null>>('config')

// KPI 卡片点击筛选：再点同卡片取消（作用于下方两张表）
const kpiFilter = ref<'' | 'done' | 'undone' | 'overdue'>('')
function toggleKpi(key: string) {
  kpiFilter.value = kpiFilter.value === key ? '' : (key as typeof kpiFilter.value)
}
const today = new Date().toLocaleDateString('sv-SE')
function matchesKpi(statusCategory: string, date: string): boolean {
  if (!kpiFilter.value) return true
  if (kpiFilter.value === 'done') return statusCategory === 'done'
  if (kpiFilter.value === 'undone') return statusCategory !== 'done'
  return statusCategory !== 'done' && !!date && date < today
}

// 右上角「在 JIRA 查看」
const jqlUrl = computed(() => {
  const parts: string[] = ['(assignee = currentUser() OR reporter = currentUser())']
  if (kpiFilter.value === 'done') parts.push('statusCategory = done')
  else if (kpiFilter.value === 'undone') parts.push('statusCategory != done')
  else if (kpiFilter.value === 'overdue') { parts.push('statusCategory != done'); parts.push('duedate < startOfDay()') }
  if (dateRange.startDate) parts.push(`duedate >= "${dateRange.startDate}"`)
  if (dateRange.endDate) parts.push(`duedate <= "${dateRange.endDate}"`)
  return jqlSearchUrl(parts.join(' AND '), config?.value?.baseUrl)
})

async function load() {
  loading.value = true
  error.value = ''
  try {
    try { await apiClient.syncIssues() } catch { /* 同步失败降级用快照 */ }
    summary.value = await apiClient.getHomeSummary()
  } catch (e: any) {
    error.value = e.message
  } finally {
    loading.value = false
  }
}

async function removeFocus(key: string) {
  try {
    await apiClient.removeFocus(key)
    await load()
    emit('focusChanged')
  } catch (e: any) {
    error.value = '取消关注失败：' + e.message
  }
}

function pct(r: number | null) {
  return r == null ? '-' : (r * 100).toFixed(0) + '%'
}

const WEEKDAYS = ['周日', '周一', '周二', '周三', '周四', '周五', '周六']
function fmtDate(iso: string): string {
  if (!iso || iso.length < 10) return iso || ''
  const day = new Date(iso.slice(0, 10) + 'T00:00:00Z').getUTCDay()
  return `${iso.slice(0, 10)}（${WEEKDAYS[day]}）`
}

onMounted(load)

const editing = ref<Issue | null>(null)
function openEdit(t: { key: string; project: string; summary: string; type: string; status: string; statusCategory: string; assignee: string; duedate: string; epicKey: string }) {
  editing.value = {
    key: t.key, project: t.project, summary: t.summary, type: t.type || '', status: t.status,
    statusCategory: t.statusCategory, priority: '', assignee: t.assignee || '',
    duedate: t.duedate, epicKey: t.epicKey, sprintId: 0, system: ''
  }
}
function onEdited(updated: Issue | null) {
  editing.value = null
  if (!updated || !summary.value) return
  const ri = summary.value.relatedTasks.findIndex(t => t.key === updated.key)
  if (ri >= 0) summary.value.relatedTasks[ri] = { ...summary.value.relatedTasks[ri], ...updated }
  const fi = summary.value.focusTasks.findIndex(t => t.key === updated.key)
  if (fi >= 0) {
    const t = summary.value.focusTasks[fi]
    const overdue = t.duedate && t.statusCategory !== 'done' && t.duedate.slice(0, 10) < new Date().toLocaleDateString('sv-SE')
    summary.value.focusTasks[fi] = { ...t, ...updated, overdue: !!overdue }
  }
}

// 两张表按截止日做时间范围过滤（基线 KPI 数字本身不随范围/筛选变化）
const { collapsed, toggleNode } = useTreeCollapse()
const relatedRows = computed(() => buildIssueTree(
  (summary.value?.relatedTasks ?? []).filter(t => dateRange.inRange(t.duedate) && matchesKpi(t.statusCategory, t.duedate || '')),
  collapsed.value
))
const focusRows = computed(() => buildIssueTree(
  (summary.value?.focusTasks ?? []).filter(t => dateRange.inRange(t.duedate) && matchesKpi(t.statusCategory, t.duedate || '')),
  collapsed.value
))

const relatedColumns = [
  { k: 'key', t: 'Key', w: 110 },
  { k: 'project', t: '项目', w: 90 },
  { k: 'summary', t: '标题', w: 0 },
  { k: 'type', t: '类型', w: 90 },
  { k: 'status', t: '状态', w: 120 },
  { k: 'assignee', t: '经办人', w: 110 },
  { k: 'duedate', t: '截止日', w: 100 },
  { k: 'ops', t: '操作', w: 90 },
]
const focusColumns = [
  { k: 'key', t: 'Key', w: 110 },
  { k: 'summary', t: '标题', w: 0 },
  { k: 'type', t: '类型', w: 90 },
  { k: 'status', t: '状态', w: 120 },
  { k: 'assignee', t: '经办人', w: 110 },
  { k: 'duedate', t: '截止日', w: 110 },
  { k: 'sprintId', t: '所属Sprint', w: 90 },
  { k: 'op', t: '操作', w: 90 },
]
</script>

<template>
  <div style="padding:20px 24px">
    <div v-if="error" style="background:#FDF3F4;color:#C50F1F;border:1px solid #F1B9B9;padding:10px 14px;border-radius:8px;margin-bottom:16px">{{ error }}</div>

    <h2 style="margin-top:0;font-size:18px">首页总览</h2>

    <div v-if="summary?.currentSprint" style="color:#616161;font-size:13px;margin-bottom:16px;display:flex;align-items:center;gap:12px;flex-wrap:wrap">
      <span>
        当前周：<b style="color:#242424">{{ summary.currentSprint.name }}</b>
        （{{ fmtDate(summary.currentSprint.startDate) }} ~ {{ fmtDate(summary.currentSprint.endDate) }}）
      </span>
      <span style="margin-left:auto;display:inline-flex;align-items:center;gap:6px;font-size:12px;color:#616161">
        截止日范围 <DateRange v-model:start="dateRange.startDate" v-model:end="dateRange.endDate" />
      </span>
      <a :href="jqlUrl" target="_blank" title="在 JIRA 中按当前筛选查看" style="color:#0F6CBD;font-size:12px;text-decoration:none;white-space:nowrap">在 JIRA 查看 ↗</a>
    </div>

    <div v-if="summary?.kpi" style="display:grid;grid-template-columns:repeat(auto-fit,minmax(110px,1fr));gap:12px;margin-bottom:24px">
      <div
        v-for="(v, k) in [
          { label:'计划总数', val: summary!.kpi!.total, red:false, key:'' },
          { label:'完成数', val: summary!.kpi!.completed, red:false, key:'done' },
          { label:'未完成', val: summary!.kpi!.undone, red:false, key:'undone' },
          { label:'逾期数', val: summary!.kpi!.overdue, red: summary!.kpi!.overdue>0, key:'overdue' },
          { label:'完成率', val: pct(summary!.kpi!.completionRate), red:false, key:'' }
        ]"
        :key="k"
        :title="v.key ? '点击筛选下方任务，再点取消' : ''"
        @click="toggleKpi(v.key)"
        :style="{background: kpiFilter && kpiFilter===v.key ? '#F5F5F5' : (v.red ? '#FDF3F4' : '#FFFFFF'), border:'1px solid ' + (kpiFilter && kpiFilter===v.key ? '#0F6CBD' : (v.red ? '#F1B9B9' : '#E0E0E0')), borderRadius:8, padding:'14px 16px', cursor: v.key ? 'pointer' : 'default'}"
      >
        <div style="font-size:11px;color:#616161">{{ v.label }}</div>
        <div :style="{fontSize:20,fontWeight:600,marginTop:4,color: v.red ? '#C50F1F' : '#242424'}">{{ v.val }}</div>
      </div>
    </div>
    <div v-else style="background:#FFF8F0;color:#BC4B00;border:1px solid #E0E0E0;padding:10px 14px;border-radius:8px;margin-bottom:24px">
      当前周尚未生成基线，去「周计划」页点击「生成本周基线」后这里会显示统计。
    </div>

    <section style="margin-bottom:24px">
      <h3 style="font-size:14px;color:#0F6CBD">📋 与我相关（{{ relatedRows.length }}）<span style="color:#BDBDBD;font-weight:400;font-size:11px;margin-left:6px">按「配置管理 → 与我相关」的配置聚合</span></h3>
      <div v-if="!relatedRows.length" style="color:#BDBDBD;font-size:12px;background:#FFFFFF;border:1px solid #E0E0E0;border-radius:8px;padding:16px">
        暂无相关任务。去「配置管理」配置各项目的状态/报告人/经办人条件。
      </div>
      <table v-else style="width:100%;border-collapse:collapse;background:#FFFFFF;border:1px solid #E0E0E0;border-radius:8px;overflow:hidden;table-layout:fixed">
        <colgroup>
          <col v-for="col in relatedColumns" :key="col.k" :style="col.w ? { width: col.w + 'px' } : {}" />
        </colgroup>
        <thead style="background:#FAFAFA;color:#616161;font-size:12px">
          <tr>
            <th v-for="col in relatedColumns" :key="col.k" style="text-align:left;padding:8px 10px;white-space:nowrap">{{ col.t }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="row in relatedRows" :key="row.it.key" :style="{borderTop:'1px solid #F0F0F0', fontSize:11, background: row.depth ? '#F5F5F5' : '#FFFFFF'}">
            <td :title="row.it.key" :style="{padding:'8px 10px', whiteSpace:'nowrap', overflow:'hidden', textOverflow:'ellipsis', paddingLeft:(10 + row.depth*20)+'px'}">
              <span v-if="row.expandable" @click="toggleNode(row.it.key)" style="cursor:pointer;display:inline-block;width:14px;color:#BDBDBD;user-select:none">{{ collapsed.has(row.it.key) ? '▸' : '▾' }}</span>
              <span v-else style="display:inline-block;width:14px"></span>
              <a :href="apiClient.browseUrl(row.it.key)" target="_blank" style="color:#0F6CBD;text-decoration:none">{{ row.it.key }}</a>
            </td>
            <td :title="row.it.project" style="padding:8px 10px;white-space:nowrap">{{ row.it.project }}</td>
            <td :title="row.it.summary" :style="{padding:'8px 10px', fontWeight: row.it.type==='Epic' ? 600 : 400}">{{ row.it.summary }}</td>
            <td :title="row.it.type" style="padding:8px 10px;white-space:nowrap">{{ row.it.type }}</td>
            <td :title="row.it.status" style="padding:8px 10px;white-space:nowrap;overflow:hidden;text-overflow:ellipsis">
              <span :style="{color: row.it.statusCategory==='done' ? '#0E700E' : '#242424'}">{{ row.it.status }}</span>
            </td>
            <td :title="row.it.assignee || '-'" style="padding:8px 10px;white-space:nowrap;overflow:hidden;text-overflow:ellipsis">{{ row.it.assignee || '-' }}</td>
            <td :title="row.it.duedate || '-'" style="padding:8px 10px;white-space:nowrap">{{ row.it.duedate || '-' }}</td>
            <td style="padding:8px 10px;text-align:center">
              <button @click="openEdit(row.it)" title="详情 / 编辑并反传 JIRA" style="border:none;background:none;cursor:pointer;color:#0F6CBD;font-size:13px">✎</button>
            </td>
          </tr>
        </tbody>
      </table>
    </section>

    <section>
      <h3 style="font-size:14px;color:#0F6CBD">★ 重点关注（{{ focusRows.length }}）</h3>
      <div v-if="!focusRows.length" style="color:#BDBDBD;font-size:12px;background:#FFFFFF;border:1px solid #E0E0E0;border-radius:8px;padding:16px">
        暂无重点关注任务。去「周计划」页给任务打 ★，这里会聚合展示实时状态。
      </div>
      <table v-else style="width:100%;border-collapse:collapse;background:#FFFFFF;border:1px solid #E0E0E0;border-radius:8px;overflow:hidden;table-layout:fixed">
        <colgroup>
          <col v-for="col in focusColumns" :key="col.k" :style="col.w ? { width: col.w + 'px' } : {}" />
        </colgroup>
        <thead style="background:#FAFAFA;color:#616161;font-size:12px">
          <tr>
            <th v-for="col in focusColumns" :key="col.k" style="text-align:left;padding:8px 10px;white-space:nowrap">{{ col.t }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="row in focusRows" :key="row.it.key" :style="{borderTop:'1px solid #F0F0F0', fontSize:11, background: row.depth ? '#F5F5F5' : '#FFFFFF'}">
            <td :title="row.it.key" :style="{padding:'8px 10px', whiteSpace:'nowrap', overflow:'hidden', textOverflow:'ellipsis', paddingLeft:(10 + row.depth*20)+'px'}">
              <span v-if="row.expandable" @click="toggleNode(row.it.key)" style="cursor:pointer;display:inline-block;width:14px;color:#BDBDBD;user-select:none">{{ collapsed.has(row.it.key) ? '▸' : '▾' }}</span>
              <span v-else style="display:inline-block;width:14px"></span>
              <a :href="apiClient.browseUrl(row.it.key)" target="_blank" style="color:#0F6CBD;text-decoration:none">{{ row.it.key }}</a>
            </td>
            <td :title="row.it.summary" :style="{padding:'8px 10px', fontWeight: row.it.type==='Epic' ? 600 : 400}">{{ row.it.summary }}</td>
            <td :title="row.it.type" style="padding:8px 10px;white-space:nowrap">{{ row.it.type }}</td>
            <td :title="row.it.status" style="padding:8px 10px;white-space:nowrap;overflow:hidden;text-overflow:ellipsis">
              <span :style="{color: row.it.statusCategory==='done' ? '#0E700E' : '#242424'}">{{ row.it.status }}</span>
            </td>
            <td :title="row.it.assignee || '-'" style="padding:8px 10px;white-space:nowrap;overflow:hidden;text-overflow:ellipsis">{{ row.it.assignee || '-' }}</td>
            <td :title="row.it.duedate || '-'" :style="{padding:'8px 10px', whiteSpace:'nowrap', color: row.it.overdue ? '#C50F1F' : '#242424', fontWeight: row.it.overdue ? 600 : 400}">
              {{ row.it.duedate || '-' }}<span v-if="row.it.overdue" style="margin-left:4px;font-size:11px">已逾期</span>
            </td>
            <td :title="String(row.it.sprintId)" style="padding:8px 10px;white-space:nowrap">{{ row.it.sprintId }}</td>
            <td style="padding:8px 10px;text-align:center;white-space:nowrap">
              <button @click="removeFocus(row.it.key)" style="border:none;background:none;cursor:pointer;color:#D97706;font-size:13px" title="取消关注">★</button>
              <button @click="openEdit({ key: row.it.key, project: '', summary: row.it.summary, type: row.it.type, status: row.it.status, statusCategory: row.it.statusCategory, assignee: row.it.assignee || '', duedate: row.it.duedate, epicKey: '' })" title="详情 / 编辑并反传 JIRA" style="border:none;background:none;cursor:pointer;color:#0F6CBD;font-size:13px;margin-left:6px">✎</button>
            </td>
          </tr>
        </tbody>
      </table>
    </section>

    <EditIssueDialog :issue="editing" @closed="onEdited" />
  </div>
</template>
