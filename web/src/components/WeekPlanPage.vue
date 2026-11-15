<script setup lang="ts">
import { ref, onMounted, computed } from 'vue'
import { apiClient } from '../api/client'
import type { Sprint, Issue, MovedIssue, ReconcileResult, JiraConfig } from '../types'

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

// 数字化项目：当前 Sprint 全部任务 + 过滤器
const issues = ref<Issue[]>([])
const filterType = ref('')
const filterStatus = ref('')
const onlyFocus = ref(false)
const searchText = ref('')

const typeOptions = computed(() => [...new Set(issues.value.map(i => i.type))].filter(Boolean).sort())
const statusOptions = computed(() => [...new Set(issues.value.map(i => i.status))].filter(Boolean).sort())

const filteredIssues = computed(() => issues.value.filter(i =>
  (!filterType.value || i.type === filterType.value) &&
  (!filterStatus.value || i.status === filterStatus.value) &&
  (!onlyFocus.value || focusSet.value.has(i.key)) &&
  (!searchText.value || i.summary.toLowerCase().includes(searchText.value.toLowerCase()) || i.key.toLowerCase().includes(searchText.value.toLowerCase()))
))

const epicGroups = computed(() => {
  const m = new Map<string, Issue[]>()
  for (const i of filteredIssues.value) {
    const epic = i.epicKey || '未关联数字化项目'
    if (!m.has(epic)) m.set(epic, [])
    m.get(epic)!.push(i)
  }
  return [...m.entries()]
    .map(([epic, items]) => ({ epic, items }))
    .sort((a, b) => b.items.length - a.items.length)
})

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
    try {
      issues.value = await apiClient.getIssues(selectedId.value)
    } catch { /* issues 拉取失败不阻塞核对展示 */ }
  } catch (e: any) {
    error.value = e.message
  } finally {
    loading.value = false
  }
}

async function genBaseline() {
  if (selectedId.value == null) return
  genBusy.value = true
  error.value = ''
  try {
    await apiClient.createBaseline(selectedId.value)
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

async function copyReport() {
  try {
    await navigator.clipboard.writeText(report.value)
    reportMsg.value = '已复制到剪贴板'
  } catch {
    reportMsg.value = '复制失败，请手动选择文本复制'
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
  return all.filter(i => focusSet.value.has(i.key))
})

type Grp = { label: string; items: (Issue | MovedIssue)[] }
const groups = computed<Grp[]>(() => {
  if (!result.value) return []
  const r = result.value
  return [
    { label: '已完成', items: r.completed },
    { label: '未完成', items: r.undone },
    { label: '移走（原周→现周）', items: r.moved },
    { label: '新增', items: r.added },
    { label: '逾期', items: r.overdue }
  ]
})

function keyOf(it: Issue | MovedIssue): string { return it.key }
function summaryOf(it: Issue | MovedIssue): string { return it.summary }
function dueOf(it: Issue | MovedIssue): string { return (it as Issue).duedate || '-' }
function movedOf(it: Issue | MovedIssue): string {
  const m = it as MovedIssue
  return m.fromSprint !== undefined ? `${m.fromSprint} → ${m.toSprint}` : ''
}
</script>

<template>
  <div style="max-width:1180px;margin:0 auto;padding:24px">
    <div v-if="error" style="background:#fef2f2;color:#b91c1c;border:1px solid #fecaca;padding:10px 14px;border-radius:8px;margin-bottom:16px">{{ error }}</div>

    <div style="display:flex;align-items:center;gap:12px;flex-wrap:wrap;margin-bottom:16px">
      <label style="font-size:14px;color:#374151">Sprint：</label>
      <select
        :value="selectedId ?? ''"
        @change="selectedId = +(($event.target as HTMLSelectElement).value); load()"
        style="padding:7px 10px;border:1px solid #d1d5db;border-radius:6px;font-size:14px;min-width:280px"
      >
        <option v-for="s in sprints" :key="s.id" :value="s.id">
          {{ s.name }}（{{ fmtDate(s.startDate) }}~{{ fmtDate(s.endDate) }}）{{ s.isCurrent ? ' · 本周' : '' }}
        </option>
      </select>
      <button :disabled="genBusy" @click="genBaseline" style="padding:7px 16px;border:none;background:#1a73e8;color:#fff;border-radius:6px;cursor:pointer">
        {{ genBusy ? '生成中…' : '生成本周基线' }}
      </button>
      <button :disabled="loading" @click="load" style="padding:7px 16px;border:1px solid #d1d5db;background:#fff;border-radius:6px;cursor:pointer">
        {{ loading ? '刷新中…' : '刷新核对' }}
      </button>
      <button :disabled="!hasBaseline || reportBusy" @click="genReport" style="padding:7px 16px;border:none;background:#7c3aed;color:#fff;border-radius:6px;cursor:pointer">
        {{ reportBusy ? '生成中…' : '生成周报' }}
      </button>
    </div>

    <div v-if="!hasBaseline" style="background:#fffbeb;color:#b45309;border:1px solid #fde68a;padding:10px 14px;border-radius:8px;margin-bottom:16px">
      尚未生成本周基线，请点击「生成本周基线」锁定周初计划。
    </div>

    <div v-if="result" style="display:grid;grid-template-columns:repeat(auto-fit,minmax(110px,1fr));gap:12px;margin-bottom:20px">
      <div
        v-for="(v, k) in [
          { label:'计划总数', val: result.kpi.total },
          { label:'完成数', val: result.kpi.completed },
          { label:'未完成', val: result.kpi.undone },
          { label:'逾期数', val: result.kpi.overdue },
          { label:'移走数', val: result.kpi.moved },
          { label:'新增数', val: result.kpi.added },
          { label:'完成率', val: pct(result.kpi.completionRate) }
        ]"
        :key="k"
        :style="{background: v.label==='逾期数' && Number(v.val)>0 ? '#fff0f0':'#fff', border:'1px solid #e5e6eb', borderRadius:10, padding:'14px 16px'}"
      >
        <div style="font-size:12px;color:#6b7280">{{ v.label }}</div>
        <div :style="{fontSize:24,fontWeight:600,marginTop:4,color: v.label==='逾期数' && Number(v.val)>0 ? '#b91c1c':'#1f2329'}">{{ v.val }}</div>
      </div>
    </div>

    <section v-if="report || reportMsg || reportBusy" style="margin-bottom:22px">
      <div style="display:flex;align-items:center;gap:12px">
        <h3 style="font-size:16px;margin:0">AI 周报<span v-if="reportModel" style="font-size:12px;color:#9ca3af;font-weight:400;margin-left:8px">{{ reportModel }}</span></h3>
        <button v-if="report" @click="copyReport" style="padding:4px 12px;border:1px solid #7c3aed;background:#fff;color:#7c3aed;border-radius:6px;cursor:pointer;font-size:12px">复制</button>
      </div>
      <pre v-if="report" style="white-space:pre-wrap;word-break:break-word;background:#fff;border:1px solid #d8b4fe;border-radius:8px;padding:16px;font-size:13px;line-height:1.7;margin:10px 0 0">{{ report }}</pre>
      <p v-if="reportBusy" style="color:#7c3aed;font-size:13px">DeepSeek 正在生成周报，请稍候…</p>
      <p v-if="reportMsg && !report" :style="{fontSize:13,color:reportMsg.startsWith('已复制')?'#15803d':'#b45309'}">{{ reportMsg }}</p>
      <p v-else-if="reportMsg" :style="{fontSize:12,color:'#9ca3af'}">{{ reportMsg }}</p>
    </section>

    <section v-if="focusKeys.length" style="margin-bottom:22px">
      <h3 style="font-size:16px">★ 重点关注（{{ focusKeys.length }}）</h3>
      <table style="width:100%;border-collapse:collapse;background:#fff;border:1px solid #fcd34d;border-radius:8px;overflow:hidden">
        <tbody>
          <tr v-for="it in focusKeys" :key="it.key" style="border-top:1px solid #f0f1f2;font-size:13px;background:#fffbeb">
            <td style="padding:8px 10px"><a :href="apiClient.browseUrl(it.key, browseBase)" target="_blank" style="color:#1a73e8;text-decoration:none">{{ it.key }}</a></td>
            <td style="padding:8px 10px">{{ it.summary }}</td>
            <td style="padding:8px 10px">{{ it.duedate || '-' }}</td>
            <td style="padding:8px 10px"><button @click="toggleFocus(it.key)" style="border:none;background:none;cursor:pointer;color:#d97706;font-size:14px">★</button></td>
          </tr>
        </tbody>
      </table>
    </section>

    <section v-for="grp in groups" :key="grp.label" style="margin-bottom:22px">
      <h3 style="font-size:16px">{{ grp.label }}（{{ grp.items.length }}）</h3>
      <div v-if="grp.items.length===0" style="color:#9ca3af;font-size:13px">无</div>
      <table v-else style="width:100%;border-collapse:collapse;background:#fff;border:1px solid #e5e6eb;border-radius:8px;overflow:hidden">
        <thead style="background:#fafafa;color:#6b7280;font-size:12px">
          <tr>
            <th style="text-align:left;padding:8px 10px">Key</th>
            <th style="text-align:left;padding:8px 10px">标题</th>
            <th style="text-align:left;padding:8px 10px">截止日</th>
            <th style="text-align:left;padding:8px 10px">移动</th>
            <th style="text-align:left;padding:8px 10px">关注</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="it in grp.items" :key="keyOf(it)" style="border-top:1px solid #f0f1f2;font-size:13px">
            <td style="padding:8px 10px"><a :href="apiClient.browseUrl(keyOf(it), browseBase)" target="_blank" style="color:#1a73e8;text-decoration:none">{{ keyOf(it) }}</a></td>
            <td style="padding:8px 10px">{{ summaryOf(it) }}</td>
            <td style="padding:8px 10px">{{ dueOf(it) }}</td>
            <td style="padding:8px 10px"><span v-if="movedOf(it)" style="color:#b45309">{{ movedOf(it) }}</span></td>
            <td style="padding:8px 10px">
              <button @click="toggleFocus(keyOf(it))" style="border:none;background:none;cursor:pointer;color:#d97706;font-size:14px">
                {{ focusSet.has(keyOf(it)) ? '★' : '☆' }}
              </button>
            </td>
          </tr>
        </tbody>
      </table>
    </section>

    <section style="margin-bottom:22px">
      <h3 style="font-size:16px">数字化项目（{{ epicGroups.length }} 个项目 / {{ filteredIssues.length }} 条任务）</h3>

      <div style="display:flex;gap:10px;flex-wrap:wrap;align-items:center;margin-bottom:14px;background:#fff;border:1px solid #e5e6eb;border-radius:8px;padding:10px 14px">
        <select v-model="filterType" style="padding:6px 10px;border:1px solid #d1d5db;border-radius:6px;font-size:13px">
          <option value="">全部类型</option>
          <option v-for="t in typeOptions" :key="t" :value="t">{{ t }}</option>
        </select>
        <select v-model="filterStatus" style="padding:6px 10px;border:1px solid #d1d5db;border-radius:6px;font-size:13px">
          <option value="">全部状态</option>
          <option v-for="s in statusOptions" :key="s" :value="s">{{ s }}</option>
        </select>
        <label style="font-size:13px;color:#374151;display:flex;align-items:center;gap:4px;cursor:pointer">
          <input type="checkbox" v-model="onlyFocus" />只看关注
        </label>
        <input
          v-model="searchText"
          placeholder="搜索 Key 或标题…"
          style="flex:1;min-width:180px;padding:6px 10px;border:1px solid #d1d5db;border-radius:6px;font-size:13px"
        />
        <span v-if="filterType || filterStatus || onlyFocus || searchText" style="font-size:12px;color:#9ca3af;cursor:pointer" @click="filterType='';filterStatus='';onlyFocus=false;searchText=''">清除</span>
      </div>

      <div v-if="!epicGroups.length" style="color:#9ca3af;font-size:13px;background:#fff;border:1px solid #e5e6eb;border-radius:8px;padding:16px">
        当前周无匹配任务。
      </div>
      <div v-for="grp in epicGroups" :key="grp.epic" style="margin-bottom:18px">
        <h4 style="font-size:14px;margin:0 0 6px;color:#1a73e8">{{ grp.epic }}<span style="color:#9ca3af;font-weight:400;font-size:12px;margin-left:8px">{{ grp.items.length }} 条</span></h4>
        <table style="width:100%;border-collapse:collapse;background:#fff;border:1px solid #e5e6eb;border-radius:8px;overflow:hidden">
          <thead style="background:#fafafa;color:#6b7280;font-size:12px">
            <tr>
              <th style="text-align:left;padding:8px 10px">Key</th>
              <th style="text-align:left;padding:8px 10px">标题</th>
              <th style="text-align:left;padding:8px 10px">类型</th>
              <th style="text-align:left;padding:8px 10px">状态</th>
              <th style="text-align:left;padding:8px 10px">截止日</th>
              <th style="text-align:left;padding:8px 10px">关注</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="it in grp.items" :key="it.key" style="border-top:1px solid #f0f1f2;font-size:13px">
              <td style="padding:8px 10px"><a :href="apiClient.browseUrl(it.key, browseBase)" target="_blank" style="color:#1a73e8;text-decoration:none">{{ it.key }}</a></td>
              <td style="padding:8px 10px">{{ it.summary }}</td>
              <td style="padding:8px 10px">{{ it.type }}</td>
              <td style="padding:8px 10px">
                <span :style="{color: it.statusCategory==='done' ? '#15803d' : '#374151'}">{{ it.status }}</span>
              </td>
              <td style="padding:8px 10px">{{ it.duedate || '-' }}</td>
              <td style="padding:8px 10px">
                <button @click="toggleFocus(it.key)" style="border:none;background:none;cursor:pointer;color:#d97706;font-size:14px">
                  {{ focusSet.has(it.key) ? '★' : '☆' }}
                </button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </section>
  </div>
</template>
