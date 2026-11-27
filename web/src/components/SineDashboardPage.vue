<script setup lang="ts">
import { ref, computed, watch, onMounted } from 'vue'
import { apiClient } from '../api/client'
import type { SineDashboard, SineRoom, SineFeature, SineMatrixFeature } from '../types'

const RANGES = [
  { value: 'today', label: '今天' }, { value: 'yesterday', label: '昨天' },
  { value: '7d', label: '近 7 天' }, { value: '14d', label: '近 14 天' }, { value: '30d', label: '近 30 天' },
]
const range = ref('7d')
const data = ref<SineDashboard | null>(null)
const loading = ref(false)
const refreshing = ref(false)
const err = ref('')
const notRefreshed = ref(false)

// 时间粒度 / 自选区间（状态本地持久化）
type Granularity = 'year' | 'half' | 'quarter' | 'month' | 'week' | 'day' | 'custom'
const GRANULARITIES: { key: Granularity; label: string }[] = [
  { key: 'year', label: '年' }, { key: 'half', label: '半年' }, { key: 'quarter', label: '季度' },
  { key: 'month', label: '月' }, { key: 'week', label: '周' }, { key: 'day', label: '日' },
]
const TIME_VIEW_KEY = 'sine_time_view_v1'
const historyErr = ref('')
const aiRiskLoading = ref(false)
const aiRiskErr = ref('')
async function runAIRisk() {
  if (!data.value) return
  aiRiskLoading.value = true
  aiRiskErr.value = ''
  try {
    const r = await apiClient.sineAIRisk(data.value)
    if (r.error) { aiRiskErr.value = r.error; return }
    data.value.risks = r.risks
  } catch (e: any) { aiRiskErr.value = e.message }
  finally { aiRiskLoading.value = false }
}
function loadTimeView(): { granularity: Granularity; start: string; end: string } {
  try {
    const raw = localStorage.getItem(TIME_VIEW_KEY)
    if (raw) {
      const s = JSON.parse(raw)
      return { granularity: s.granularity || 'month', start: String(s.start || ''), end: String(s.end || '') }
    }
  } catch { /* ignore */ }
  return { granularity: 'month', start: '', end: '' }
}
const savedTimeView = loadTimeView()
const granularity = ref<Granularity>(savedTimeView.granularity)
const customStart = ref(savedTimeView.start)
const customEnd = ref(savedTimeView.end)
watch([granularity, customStart, customEnd], () => {
  try {
    localStorage.setItem(TIME_VIEW_KEY, JSON.stringify({
      granularity: granularity.value, start: customStart.value, end: customEnd.value
    }))
  } catch { /* ignore */ }
})
function ymd(dt: Date): string {
  const p = (n: number) => String(n).padStart(2, '0')
  return `${dt.getFullYear()}-${p(dt.getMonth() + 1)}-${p(dt.getDate())}`
}
function rangeFor(g: Granularity): { start: string; end: string } {
  const now = new Date(), y = now.getFullYear(), m = now.getMonth()
  const p = (n: number) => String(n).padStart(2, '0')
  const lastDay = (year: number, month: number) => new Date(year, month, 0).getDate()
  if (g === 'year') return { start: `${y}-01-01`, end: `${y}-12-31` }
  if (g === 'half') {
    const first = m < 6 ? 1 : 7, last = first + 5
    return { start: `${y}-${p(first)}-01`, end: `${y}-${p(last)}-${lastDay(y, last)}` }
  }
  if (g === 'quarter') {
    const first = Math.floor(m / 3) * 3 + 1, last = first + 2
    return { start: `${y}-${p(first)}-01`, end: `${y}-${p(last)}-${lastDay(y, last)}` }
  }
  if (g === 'month') return { start: `${y}-${p(m + 1)}-01`, end: `${y}-${p(m + 1)}-${lastDay(y, m + 1)}` }
  if (g === 'week') {
    const d = new Date(y, m, now.getDate())
    const offset = (d.getDay() + 6) % 7
    const start = new Date(y, m, d.getDate() - offset)
    const end = new Date(start.getFullYear(), start.getMonth(), start.getDate() + 6)
    return { start: ymd(start), end: ymd(end) }
  }
  return { start: ymd(now), end: ymd(now) }
}
async function loadHistory(start: string, end: string) {
  loading.value = true
  historyErr.value = ''
  try {
    const r = await apiClient.getSineHistory(start, end)
    if (r.not_refreshed) {
      notRefreshed.value = true
      data.value = null
      historyErr.value = '所选区间暂无每日快照数据（自每次刷新起按日积累）'
    } else {
      notRefreshed.value = false
      data.value = r as SineDashboard
    }
  } catch (e: any) { historyErr.value = e.message }
  finally { loading.value = false }
}
function applyGranularity(g: Granularity) {
  granularity.value = g
  const r = rangeFor(g)
  loadHistory(r.start, r.end)
}
function applyCustomRange() {
  if (!customStart.value || !customEnd.value) { historyErr.value = '请选择起止日期'; return }
  if (customStart.value > customEnd.value) { historyErr.value = '开始日期不能晚于结束日期'; return }
  granularity.value = 'custom'
  loadHistory(customStart.value, customEnd.value)
}

type ViewKey = 'rooms' | 'features' | 'matrix' | 'rw'
const view = ref<ViewKey>('rooms')
const views: { key: ViewKey; label: string }[] = [
  { key: 'rooms', label: '所室全景' }, { key: 'features', label: '功能全景' },
  { key: 'matrix', label: '所室 × 功能矩阵' }, { key: 'rw', label: '读写结构' },
]

// 所室视图指标
type RoomMetric = 'visits' | 'avg' | 'avgEx' | 'users'
const roomMetric = ref<RoomMetric>('visits')
const roomMetrics: { key: RoomMetric; label: string }[] = [
  { key: 'visits', label: '访问量' }, { key: 'avg', label: '人均访问' },
  { key: 'avgEx', label: '剔除头部后人均' }, { key: 'users', label: '活跃人数' },
]
// 功能视图指标
type FeatMetric = 'visits' | 'users' | 'rooms'
const featMetric = ref<FeatMetric>('visits')
const featMetrics: { key: FeatMetric; label: string }[] = [
  { key: 'visits', label: '访问量' }, { key: 'users', label: '用户数' }, { key: 'rooms', label: '覆盖所室数' },
]

// 矩阵行列下拉多选（状态本地持久化）/ 放大 / 缩放
const MATRIX_VIEW_KEY = 'sine_matrix_view_v1'
function loadMatrixView(): { rooms: string[]; features: string[] } {
  try {
    const raw = localStorage.getItem(MATRIX_VIEW_KEY)
    if (raw) {
      const s = JSON.parse(raw)
      return {
        rooms: Array.isArray(s.rooms) ? s.rooms : [],
        features: Array.isArray(s.features) ? s.features : [],
      }
    }
  } catch { /* ignore */ }
  return { rooms: [], features: [] }
}
const savedMatrixView = loadMatrixView()
const selectedRooms = ref<string[]>(savedMatrixView.rooms)
const selectedFeatures = ref<string[]>(savedMatrixView.features)
const roomDropdownOpen = ref(false)
const featureDropdownOpen = ref(false)
const roomOptionQuery = ref('')
const featureOptionQuery = ref('')
watch([selectedRooms, selectedFeatures], () => {
  try {
    localStorage.setItem(MATRIX_VIEW_KEY, JSON.stringify({
      rooms: selectedRooms.value, features: selectedFeatures.value
    }))
  } catch { /* ignore */ }
}, { deep: true })
function toggleRoom(name: string) {
  const i = selectedRooms.value.indexOf(name)
  if (i >= 0) selectedRooms.value.splice(i, 1)
  else selectedRooms.value.push(name)
}
function toggleFeature(key: string) {
  const i = selectedFeatures.value.indexOf(key)
  if (i >= 0) selectedFeatures.value.splice(i, 1)
  else selectedFeatures.value.push(key)
}
function resetMatrixFilters() {
  selectedRooms.value = []
  selectedFeatures.value = []
  roomOptionQuery.value = ''
  featureOptionQuery.value = ''
}
const roomOptions = computed(() => {
  const q = roomOptionQuery.value.trim().toLowerCase()
  return (d.value?.matrix.rooms || []).filter(n => !q || n.toLowerCase().includes(q))
})
const featureOptions = computed(() => {
  const q = featureOptionQuery.value.trim().toLowerCase()
  return (d.value?.matrix.features || []).filter(c =>
    !q || c.label.toLowerCase().includes(q) || c.module.toLowerCase().includes(q))
})
const zoomOpen = ref(false)
const zoom = ref(100)
const zoomLevels = [60, 80, 100, 120, 160, 240]

// 下钻选择
const drill = ref<{ type: 'room' | 'feature' | 'cell'; name: string; sub?: string } | null>(null)

// 排序
const roomSort = ref<'value' | 'name'>('value')
const featSort = ref<'value' | 'name'>('value')

const d = computed(() => data.value!)

function fmt(v: any): string {
  const n = Number(v)
  return Number.isFinite(n) ? n.toLocaleString('zh-CN') : '0'
}
function pct1(v: any): string {
  const n = Number(v)
  return Number.isFinite(n) ? n.toFixed(1) + '%' : '0%'
}
function roomValue(r: SineRoom): number {
  switch (roomMetric.value) {
    case 'avg': return r.avg
    case 'avgEx': return r.avgExTop1
    case 'users': return r.users
    default: return r.visits
  }
}
function featValue(f: SineFeature): number {
  switch (featMetric.value) {
    case 'users': return f.users
    case 'rooms': return f.roomCount
    default: return f.visits
  }
}
const sortedRooms = computed(() => {
  const list = [...(d.value?.rooms || [])]
  if (roomSort.value === 'name') list.sort((a, b) => a.name.localeCompare(b.name, 'zh-CN'))
  else list.sort((a, b) => roomValue(b) - roomValue(a))
  return list
})
const sortedFeatures = computed(() => {
  const list = [...(d.value?.features || [])]
  if (featSort.value === 'name') list.sort((a, b) => a.label.localeCompare(b.label, 'zh-CN'))
  else list.sort((a, b) => featValue(b) - featValue(a))
  return list
})
const maxRoomValue = computed(() => Math.max(1, ...sortedRooms.value.map(roomValue)))
const maxFeatValue = computed(() => Math.max(1, ...sortedFeatures.value.map(featValue)))

// 矩阵默认全量，按行（所室）/列（功能）多选筛选
const matrixRows = computed(() => (d.value?.matrix.rooms || []).filter(
  n => !selectedRooms.value.length || selectedRooms.value.includes(n)))
const matrixCols = computed(() => (d.value?.matrix.features || []).filter(
  c => !selectedFeatures.value.length || selectedFeatures.value.includes(c.key)))
const matrixIndex = computed(() => {
  const ri = new Map((d.value?.matrix.rooms || []).map((n, i) => [n, i]))
  const ci = new Map((d.value?.matrix.features || []).map((f, i) => [f.key, i]))
  return { ri, ci }
})
function cellValue(room: string, col: SineMatrixFeature): number {
  const mi = matrixIndex.value
  const r = mi.ri.get(room), c = mi.ci.get(col.key)
  if (r === undefined || c === undefined) return 0
  return d.value?.matrix.cells[r]?.[c] || 0
}
// 对数色阶：log(1+v)/log(1+max)
function cellColor(v: number): string {
  const max = d.value?.matrix.max || 0
  if (v <= 0 || max <= 0) return '#F7F7F7'
  const ratio = Math.log1p(v) / Math.log1p(max)
  const light = Math.round(100 - ratio * 72)
  return `hsl(207, 88%, ${light}%)`
}
function cellText(v: number): string {
  return v > 0 && ratioLog(v) > 0.32 ? '#FFFFFF' : '#242424'
}
function ratioLog(v: number): number {
  const max = d.value?.matrix.max || 0
  return max > 0 ? Math.log1p(v) / Math.log1p(max) : 0
}

function drillRoom(r: SineRoom) { drill.value = { type: 'room', name: r.name } }
function drillFeature(f: SineFeature) { drill.value = { type: 'feature', name: f.label, sub: f.key } }
function drillCell(room: string, col: SineMatrixFeature) {
  const v = cellValue(room, col)
  if (v <= 0) return
  drill.value = { type: 'cell', name: room, sub: col.label }
}
const drillRoomData = computed(() => d.value?.rooms.find(r => r.name === drill.value?.name) || null)
const drillFeatureData = computed(() => d.value?.features.find(f => f.key === drill.value?.sub) || null)

async function load() {
  loading.value = true
  err.value = ''
  try {
    const r = await apiClient.getSineStats()
    if (r && (r as any).not_refreshed) {
      notRefreshed.value = true
      data.value = null
    } else {
      notRefreshed.value = false
      data.value = r as SineDashboard
    }
  } catch (e: any) { err.value = e.message }
  finally { loading.value = false }
}
async function refresh() {
  refreshing.value = true
  err.value = ''
  try {
    data.value = await apiClient.refreshSineStats(range.value)
    notRefreshed.value = false
    drill.value = null
  } catch (e: any) { err.value = e.message }
  finally { refreshing.value = false }
}
function onRangeChange() {
  // 时间范围仅影响下次刷新
}
function doPrint() { window.print() }
function openZoom() { zoomOpen.value = true; zoom.value = 100 }
function onKeydown(e: KeyboardEvent) { if (e.key === 'Escape' && zoomOpen.value) zoomOpen.value = false }
onMounted(() => { load(); window.addEventListener('keydown', onKeydown) })
</script>

<template>
  <div style="padding:20px 24px" class="sine-page">
    <div style="display:flex;align-items:center;justify-content:space-between;margin-bottom:16px;flex-wrap:wrap;gap:10px">
      <div>
        <h2 style="margin:0;font-size:18px">SINE 访问统计</h2>
        <p style="margin:6px 0 0;font-size:12px;color:#616161">按所室 / 功能 / 操作类型的多维度分析 · 数据来自 SINE 管理端访问日志</p>
      </div>
      <div style="display:flex;align-items:center;gap:10px" class="no-print">
        <select v-model="range" @change="onRangeChange" style="padding:6px 10px;border:1px solid #D1D1D1;border-radius:4px;font-size:12px">
          <option v-for="r in RANGES" :key="r.value" :value="r.value">{{ r.label }}</option>
        </select>
        <button @click="refresh" :disabled="refreshing" style="padding:6px 16px;border:none;border-radius:4px;background:#0F6CBD;color:#FFF;cursor:pointer;font-size:12px">
          {{ refreshing ? '拉取中…' : '刷新数据' }}
        </button>
        <button @click="doPrint" style="padding:6px 14px;border:1px solid #D1D1D1;border-radius:4px;background:#FFF;cursor:pointer;font-size:12px">打印 / PDF</button>
      </div>
    </div>

    <div v-if="loading" style="padding:40px;text-align:center;color:#9CA3AF;font-size:13px">加载中…</div>
    <div v-else-if="err" style="padding:16px;background:#FEF2F2;border:1px solid #FECACA;border-radius:8px;color:#C50F1F;font-size:13px">{{ err }}</div>
    <div v-else-if="notRefreshed || !data" style="padding:40px;text-align:center;background:#FFF;border:1px solid #E0E0E0;border-radius:8px">
      <div style="font-size:14px;color:#616161;margin-bottom:12px">尚无统计数据</div>
      <div style="font-size:12px;color:#9CA3AF">{{ historyErr || '请先在「配置管理 → SINE 访问统计」填写凭证，再点右上角「刷新数据」。' }}</div>
    </div>

    <template v-else>
      <!-- 更新时间条 -->
      <div style="font-size:11px;color:#9CA3AF;margin-bottom:10px">
        统计范围：{{ RANGES.find(r => r.value === d.timeRange)?.label || d.timeRange }} ·
        生成时间：{{ d.generatedAt || '—' }} ·
        {{ fmt(d.meta.rawModules) }} 模块 / {{ fmt(d.meta.rawSubModules) }} 子模块 / {{ fmt(d.meta.detailRows) }} 条明细 / {{ fmt(d.meta.unknownUsers) }} 未知部门用户
      </div>

      <!-- 时间粒度 / 自选区间 -->
      <div style="display:flex;align-items:center;gap:6px;margin-bottom:12px;flex-wrap:wrap" class="no-print">
        <span style="font-size:12px;color:#616161">时间粒度：</span>
        <button v-for="g in GRANULARITIES" :key="g.key" @click="applyGranularity(g.key)"
          :style="{ padding:'4px 10px',border:'1px solid '+(granularity===g.key?'#0F6CBD':'#D1D1D1'),background:granularity===g.key?'#EFF6FC':'#FFF',color:granularity===g.key?'#0F6CBD':'#616161',borderRadius:4,cursor:'pointer',fontSize:11 }">
          {{ g.label }}
        </button>
        <input type="date" v-model="customStart" style="padding:3px 6px;border:1px solid #D1D1D1;border-radius:4px;font-size:11px" />
        <span style="font-size:11px;color:#9CA3AF">至</span>
        <input type="date" v-model="customEnd" style="padding:3px 6px;border:1px solid #D1D1D1;border-radius:4px;font-size:11px" />
        <button @click="applyCustomRange" style="padding:4px 10px;border:1px solid #0F6CBD;background:#FFF;color:#0F6CBD;border-radius:4px;cursor:pointer;font-size:11px">自选区间查询</button>
        <button @click="load(); historyErr=''" style="padding:4px 10px;border:1px solid #D1D1D1;background:#FFF;color:#616161;border-radius:4px;cursor:pointer;font-size:11px">最新缓存</button>
      </div>
      <div v-if="historyErr" style="padding:10px 14px;margin-bottom:12px;background:#FFF7E6;border:1px solid #FFD591;border-radius:6px;color:#AD6800;font-size:12px">{{ historyErr }}</div>

      <!-- 6 KPI + 一句话结论 -->
      <div style="display:grid;grid-template-columns:repeat(6,1fr);gap:12px;margin-bottom:14px">
        <div v-for="k in [
          { label:'总访问量', value: fmt(data.kpi.totalVisits) },
          { label:'活跃用户', value: fmt(data.kpi.activeUsers) },
          { label:'覆盖所室', value: fmt(data.kpi.roomCount) },
          { label:'功能模块', value: fmt(data.kpi.featureCount) },
          { label:'查询占比', value: pct1(data.kpi.queryPct) },
          { label:'通用型功能', value: fmt(data.kpi.universalCount) },
        ]" :key="k.label" style="background:#FFF;border:1px solid #E0E0E0;border-radius:8px;padding:14px 16px">
          <div style="font-size:11px;color:#616161">{{ k.label }}</div>
          <div style="font-size:24px;font-weight:700;color:#0F6CBD;margin-top:4px">{{ k.value }}</div>
        </div>
      </div>
      <div style="background:#EFF6FC;border:1px solid #C7E0F4;border-radius:8px;padding:12px 16px;margin-bottom:16px;font-size:13px;color:#1F4E79;line-height:1.6">
        <b>一句话结论：</b>{{ data.kpi.conclusion }}
      </div>

      <!-- 视图切换 -->
      <div style="display:flex;gap:4px;border-bottom:1px solid #E0E0E0;margin-bottom:16px" class="no-print">
        <button v-for="v in views" :key="v.key" @click="view = v.key"
          :style="{ padding:'9px 16px',border:'none',background:'transparent',cursor:'pointer',fontSize:12,
            color: view===v.key?'#0F6CBD':'#616161',fontWeight:view===v.key?600:400,
            borderBottom:'2px solid '+(view===v.key?'#0F6CBD':'transparent') }">
          {{ v.label }}
        </button>
      </div>

      <!-- 视图一：所室全景 -->
      <section v-show="view==='rooms'" class="view-block">
        <div style="display:flex;align-items:center;gap:8px;margin-bottom:12px;flex-wrap:wrap" class="no-print">
          <span style="font-size:12px;color:#616161">指标：</span>
          <button v-for="m in roomMetrics" :key="m.key" @click="roomMetric=m.key"
            :style="{ padding:'4px 10px',border:'1px solid '+(roomMetric===m.key?'#0F6CBD':'#D1D1D1'),background:roomMetric===m.key?'#EFF6FC':'#FFF',color:roomMetric===m.key?'#0F6CBD':'#616161',borderRadius:4,cursor:'pointer',fontSize:11 }">
            {{ m.label }}
          </button>
          <span style="margin-left:auto;font-size:11px;color:#9CA3AF">点击行下钻 · 产品所/质量所整名加粗</span>
        </div>
        <div style="background:#FFF;border:1px solid #E0E0E0;border-radius:8px;padding:16px">
          <div v-for="(r, i) in sortedRooms" :key="r.name" @click="drillRoom(r)"
            style="display:flex;align-items:center;gap:10px;padding:6px 8px;border-radius:4px;cursor:pointer"
            :style="{ background: drill?.type==='room'&&drill.name===r.name?'#EFF6FC':'transparent' }">
            <span style="width:22px;font-size:11px;color:#9CA3AF;text-align:right">{{ i+1 }}</span>
            <span style="width:150px;font-size:12px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap" :style="{ fontWeight:r.bold?700:400 }">{{ r.name }}</span>
            <div style="flex:1;background:#F0F0F0;border-radius:3px;height:16px;position:relative">
              <div :style="{ width:(roomValue(r)/maxRoomValue*100)+'%',height:'100%',background:'#0F6CBD',borderRadius:3,opacity:0.85 }"></div>
            </div>
            <span style="width:90px;text-align:right;font-size:12px;font-weight:600">{{ roomMetric==='users'?fmt(r.users):roomMetric==='avg'?fmt(r.avg):roomMetric==='avgEx'?fmt(r.avgExTop1):fmt(r.visits) }}</span>
            <span style="width:64px;text-align:right;font-size:11px;color:#9CA3AF">{{ pct1(r.share) }}</span>
          </div>
        </div>
      </section>

      <!-- 视图二：功能全景 -->
      <section v-show="view==='features'" class="view-block">
        <div style="display:flex;align-items:center;gap:8px;margin-bottom:12px;flex-wrap:wrap" class="no-print">
          <span style="font-size:12px;color:#616161">指标：</span>
          <button v-for="m in featMetrics" :key="m.key" @click="featMetric=m.key"
            :style="{ padding:'4px 10px',border:'1px solid '+(featMetric===m.key?'#0F6CBD':'#D1D1D1'),background:featMetric===m.key?'#EFF6FC':'#FFF',color:featMetric===m.key?'#0F6CBD':'#616161',borderRadius:4,cursor:'pointer',fontSize:11 }">
            {{ m.label }}
          </button>
          <span style="margin-left:auto;font-size:11px;color:#9CA3AF">
            <span style="color:#0E700E">■</span> 通用型　<span style="color:#BC4B00">■</span> 专用型　<span style="color:#616161">■</span> 混合型
          </span>
        </div>
        <div style="background:#FFF;border:1px solid #E0E0E0;border-radius:8px;padding:16px">
          <div v-for="(f, i) in sortedFeatures" :key="f.key" @click="drillFeature(f)"
            style="display:flex;align-items:center;gap:10px;padding:6px 8px;border-radius:4px;cursor:pointer"
            :style="{ background: drill?.type==='feature'&&drill.sub===f.key?'#EFF6FC':'transparent' }">
            <span style="width:22px;font-size:11px;color:#9CA3AF;text-align:right">{{ i+1 }}</span>
            <span :style="{ width:70,height:16,borderRadius:3,background:f.kind==='通用型'?'#16A34A':f.kind==='专用型'?'#EA580C':'#9CA3AF',fontSize:10,color:'#FFF',textAlign:'center',lineHeight:'16px',flexShrink:0 }">{{ f.kind }}</span>
            <span style="width:130px;font-size:12px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap">{{ f.label }}</span>
            <div style="flex:1;background:#F0F0F0;border-radius:3px;height:16px">
              <div :style="{ width:(featValue(f)/maxFeatValue*100)+'%',height:'100%',background:'#0F6CBD',borderRadius:3,opacity:0.85 }"></div>
            </div>
            <span style="width:80px;text-align:right;font-size:12px;font-weight:600">{{ fmt(featValue(f)) }}</span>
            <span style="width:60px;text-align:right;font-size:11px;color:#9CA3AF">HHI {{ f.hhi.toFixed(2) }}</span>
          </div>
        </div>
      </section>

      <!-- 视图三：矩阵 -->
      <section v-show="view==='matrix'" class="view-block">
        <div style="display:flex;align-items:center;gap:8px;margin-bottom:12px;flex-wrap:wrap" class="no-print">
          <span style="font-size:12px;color:#616161">所室筛选：</span>
          <div style="position:relative">
            <button @click="roomDropdownOpen=!roomDropdownOpen; featureDropdownOpen=false"
              style="padding:4px 10px;border:1px solid #D1D1D1;background:#FFF;border-radius:4px;cursor:pointer;font-size:11px">
              {{ selectedRooms.length ? '已选 ' + selectedRooms.length + ' 个所室' : '全部所室' }} ▾
            </button>
            <div v-if="roomDropdownOpen" style="position:absolute;top:100%;left:0;z-index:20;background:#FFF;border:1px solid #E0E0E0;border-radius:6px;padding:8px;width:220px;max-height:280px;overflow:auto;box-shadow:0 6px 20px rgba(0,0,0,.12)">
              <input v-model="roomOptionQuery" placeholder="搜索所室"
                style="width:100%;box-sizing:border-box;padding:4px 8px;border:1px solid #D1D1D1;border-radius:4px;font-size:12px;margin-bottom:6px" />
              <label v-for="n in roomOptions" :key="n" style="display:flex;align-items:center;gap:6px;padding:3px 2px;font-size:12px;cursor:pointer">
                <input type="checkbox" :checked="selectedRooms.includes(n)" @change="toggleRoom(n)" /> {{ n }}
              </label>
              <div v-if="!roomOptions.length" style="font-size:11px;color:#9CA3AF">无匹配所室</div>
            </div>
          </div>
          <span style="font-size:12px;color:#616161">功能筛选：</span>
          <div style="position:relative">
            <button @click="featureDropdownOpen=!featureDropdownOpen; roomDropdownOpen=false"
              style="padding:4px 10px;border:1px solid #D1D1D1;background:#FFF;border-radius:4px;cursor:pointer;font-size:11px">
              {{ selectedFeatures.length ? '已选 ' + selectedFeatures.length + ' 个功能' : '全部功能' }} ▾
            </button>
            <div v-if="featureDropdownOpen" style="position:absolute;top:100%;left:0;z-index:20;background:#FFF;border:1px solid #E0E0E0;border-radius:6px;padding:8px;width:240px;max-height:280px;overflow:auto;box-shadow:0 6px 20px rgba(0,0,0,.12)">
              <input v-model="featureOptionQuery" placeholder="搜索功能 / 模块"
                style="width:100%;box-sizing:border-box;padding:4px 8px;border:1px solid #D1D1D1;border-radius:4px;font-size:12px;margin-bottom:6px" />
              <label v-for="c in featureOptions" :key="c.key" style="display:flex;align-items:center;gap:6px;padding:3px 2px;font-size:12px;cursor:pointer">
                <input type="checkbox" :checked="selectedFeatures.includes(c.key)" @change="toggleFeature(c.key)" /> {{ c.label }}
              </label>
              <div v-if="!featureOptions.length" style="font-size:11px;color:#9CA3AF">无匹配功能</div>
            </div>
          </div>
          <button @click="resetMatrixFilters" style="padding:4px 12px;border:1px solid #D1D1D1;background:#FFF;color:#616161;border-radius:4px;cursor:pointer;font-size:11px">重置筛选</button>
          <button @click="openZoom" style="padding:4px 12px;border:1px solid #0F6CBD;background:#FFF;color:#0F6CBD;border-radius:4px;cursor:pointer;font-size:11px">放大</button>
          <span style="font-size:11px;color:#9CA3AF">
            {{ matrixRows.length }}/{{ d.matrix.rooms.length }} 所室 · {{ matrixCols.length }}/{{ d.matrix.features.length }} 功能 · 色阶：对数刻度 · 点格子下钻
          </span>
        </div>
        <div style="background:#FFF;border:1px solid #E0E0E0;border-radius:8px;padding:12px;overflow:auto">
          <table style="border-collapse:collapse;font-size:11px;white-space:nowrap">
            <thead><tr>
              <th style="padding:6px;background:#F5F5F5;position:sticky;left:0;z-index:1">所室＼功能</th>
              <th v-for="c in matrixCols" :key="c.key" style="padding:6px;background:#F5F5F5;max-width:90px">{{ c.label }}</th>
            </tr></thead>
            <tbody>
              <tr v-for="r in matrixRows" :key="r">
                <td style="padding:6px;background:#F5F5F5;position:sticky;left:0;z-index:1;font-weight:600">{{ r }}</td>
                <td v-for="c in matrixCols" :key="c.key" @click="drillCell(r,c)"
                  :style="{ padding:'6px',textAlign:'center',background:cellColor(cellValue(r,c)),color:cellText(cellValue(r,c)),cursor:cellValue(r,c)>0?'pointer':'default' }">
                  {{ cellValue(r,c)>0?fmt(cellValue(r,c)):'·' }}
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </section>

      <!-- 视图四：读写结构 -->
      <section v-show="view==='rw'" class="view-block">
        <div style="display:grid;grid-template-columns:1fr 1fr;gap:16px">
          <div style="background:#FFF;border:1px solid #E0E0E0;border-radius:8px;padding:16px">
            <h4 style="margin:0 0 12px;font-size:13px">全站操作大类</h4>
            <div v-for="c in data.opCategories" :key="c.name" style="margin-bottom:10px">
              <div style="display:flex;justify-content:space-between;font-size:12px;margin-bottom:4px">
                <span>{{ c.name }}</span><span style="color:#616161">{{ fmt(c.visits) }} · {{ pct1(c.share) }}</span>
              </div>
              <div style="background:#F0F0F0;border-radius:3px;height:14px">
                <div :style="{ width:c.share+'%',height:'100%',background:c.name==='查询'?'#0F6CBD':'#EA580C',borderRadius:3 }"></div>
              </div>
            </div>
          </div>
          <div style="display:flex;flex-direction:column;gap:16px">
            <div style="background:#FFF;border:1px solid #E0E0E0;border-radius:8px;padding:16px">
              <h4 style="margin:0 0 10px;font-size:13px">功能编辑占比 TOP</h4>
              <div v-for="(e,i) in data.readWrite.featureEditTop" :key="e.name" style="display:flex;justify-content:space-between;font-size:12px;padding:4px 0;border-bottom:1px solid #F5F5F5">
                <span>{{ i+1 }}. {{ e.name }}</span><span style="color:#EA580C">{{ pct1(e.editPct) }}</span>
              </div>
            </div>
            <div style="background:#FFF;border:1px solid #E0E0E0;border-radius:8px;padding:16px">
              <h4 style="margin:0 0 10px;font-size:13px">所室编辑占比 TOP</h4>
              <div v-for="(e,i) in data.readWrite.roomEditTop" :key="e.name" style="display:flex;justify-content:space-between;font-size:12px;padding:4px 0;border-bottom:1px solid #F5F5F5">
                <span>{{ i+1 }}. {{ e.name }}</span><span style="color:#EA580C">{{ pct1(e.editPct) }}</span>
              </div>
            </div>
          </div>
        </div>
      </section>

      <!-- 下钻面板 -->
      <div v-if="drill" style="margin-top:16px;background:#FFF;border:1px solid #E0E0E0;border-radius:8px;padding:16px" class="drill-panel">
        <div style="display:flex;align-items:center;justify-content:space-between;margin-bottom:12px">
          <h4 style="margin:0;font-size:14px">下钻明细 · {{ drill.type==='room'?'所室':drill.type==='feature'?'功能':`${drill.name} × ${drill.sub}` }}</h4>
          <button @click="drill=null" class="no-print" style="border:none;background:none;color:#9CA3AF;cursor:pointer;font-size:16px">×</button>
        </div>

        <template v-if="drill.type==='room' && drillRoomData">
          <div style="display:grid;grid-template-columns:repeat(4,1fr);gap:10px;margin-bottom:14px">
            <div style="background:#F8FAFC;border-radius:6px;padding:10px"><div style="font-size:11px;color:#616161">访问量</div><div style="font-size:18px;font-weight:700">{{ fmt(drillRoomData.visits) }}</div></div>
            <div style="background:#F8FAFC;border-radius:6px;padding:10px"><div style="font-size:11px;color:#616161">用户数</div><div style="font-size:18px;font-weight:700">{{ fmt(drillRoomData.users) }}</div></div>
            <div style="background:#F8FAFC;border-radius:6px;padding:10px"><div style="font-size:11px;color:#616161">人均 / 剔除头部</div><div style="font-size:16px;font-weight:700">{{ fmt(drillRoomData.avg) }} / {{ fmt(drillRoomData.avgExTop1) }}</div></div>
            <div style="background:#F8FAFC;border-radius:6px;padding:10px"><div style="font-size:11px;color:#616161">编辑占比</div><div style="font-size:18px;font-weight:700">{{ pct1(drillRoomData.editPct) }}</div></div>
          </div>
          <div style="display:grid;grid-template-columns:1fr 1fr 1fr;gap:16px;font-size:12px">
            <div><b>模块分布</b><div v-for="n in drillRoomData.modules" :key="n.name" style="display:flex;justify-content:space-between;padding:3px 0"><span>{{ n.name }}</span><span>{{ fmt(n.value) }}</span></div></div>
            <div><b>子模块 TOP</b><div v-for="n in drillRoomData.topSubs" :key="n.name" style="display:flex;justify-content:space-between;padding:3px 0"><span>{{ n.name }}</span><span>{{ fmt(n.value) }}</span></div></div>
            <div><b>活跃用户 TOP</b><div v-for="n in drillRoomData.topUsers" :key="n.name" style="display:flex;justify-content:space-between;padding:3px 0"><span>{{ n.name }}</span><span>{{ fmt(n.value) }}</span></div></div>
          </div>
        </template>

        <template v-else-if="drill.type==='feature' && drillFeatureData">
          <div style="display:grid;grid-template-columns:repeat(4,1fr);gap:10px;margin-bottom:14px">
            <div style="background:#F8FAFC;border-radius:6px;padding:10px"><div style="font-size:11px;color:#616161">访问量</div><div style="font-size:18px;font-weight:700">{{ fmt(drillFeatureData.visits) }}</div></div>
            <div style="background:#F8FAFC;border-radius:6px;padding:10px"><div style="font-size:11px;color:#616161">用户 / 覆盖所室</div><div style="font-size:16px;font-weight:700">{{ fmt(drillFeatureData.users) }} / {{ fmt(drillFeatureData.roomCount) }}</div></div>
            <div style="background:#F8FAFC;border-radius:6px;padding:10px"><div style="font-size:11px;color:#616161">TOP 所室（占比）</div><div style="font-size:14px;font-weight:700">{{ drillFeatureData.topRoom }} {{ pct1(drillFeatureData.topRoomShare) }}</div></div>
            <div style="background:#F8FAFC;border-radius:6px;padding:10px"><div style="font-size:11px;color:#616161">查询 / 编辑</div><div style="font-size:16px;font-weight:700">{{ pct1(drillFeatureData.queryPct) }} / {{ pct1(drillFeatureData.editPct) }}</div></div>
          </div>
          <div style="font-size:12px;color:#616161">
            类型：<b>{{ drillFeatureData.kind }}</b> · HHI {{ drillFeatureData.hhi.toFixed(2) }} · 主要操作 {{ drillFeatureData.mainOp }} ·
            TOP1 用户 {{ drillFeatureData.topUser }}（{{ pct1(drillFeatureData.topUserShare) }}）
          </div>
        </template>

        <template v-else-if="drill.type==='cell'">
          <div style="font-size:13px">
            所室 <b>{{ drill.name }}</b> 在功能 <b>{{ drill.sub }}</b> 的访问量：
            <span style="font-size:20px;font-weight:700;color:#0F6CBD">{{ fmt(cellValue(drill.name, matrixCols.find(c=>c.label===drill?.sub) || {key:'',label:'',module:''})) }}</span>
          </div>
          <div style="font-size:12px;color:#616161;margin-top:8px">该格子的详细操作需在 SINE 管理端按账号 / 功能筛选查看。</div>
        </template>
      </div>

      <!-- 风险分析（AI） -->
      <div style="margin-top:16px;background:#FFF;border:1px solid #E0E0E0;border-radius:8px;padding:16px">
        <div style="display:flex;align-items:center;justify-content:space-between;margin-bottom:12px">
          <h4 style="margin:0;font-size:14px">风险分析（AI）</h4>
          <button @click="runAIRisk" :disabled="aiRiskLoading" class="no-print"
            style="padding:4px 12px;border:1px solid #0F6CBD;background:#FFF;color:#0F6CBD;border-radius:4px;cursor:pointer;font-size:11px">
            {{ aiRiskLoading ? '分析中…' : 'AI 分析' }}
          </button>
        </div>
        <div v-if="aiRiskErr" style="padding:8px 12px;margin-bottom:10px;background:#FFF7E6;border:1px solid #FFD591;border-radius:6px;color:#AD6800;font-size:12px">{{ aiRiskErr }}</div>
        <div style="display:grid;grid-template-columns:repeat(auto-fit,minmax(260px,1fr));gap:12px">
          <div v-for="r in data.risks" :key="r.title" style="border-left:3px solid;border-radius:4px;padding:10px 12px;background:#FAFAFA"
            :style="{ borderLeftColor: r.level==='high'?'#C50F1F':r.level==='mid'?'#EA580C':r.level==='low'?'#0E700E':'#0F6CBD' }">
            <div style="font-size:12px;font-weight:600;margin-bottom:4px">{{ r.title }}</div>
            <div style="font-size:11px;color:#616161;line-height:1.5">{{ r.detail }}</div>
          </div>
        </div>
      </div>
    </template>

    <!-- 矩阵放大全屏 -->
    <div v-if="zoomOpen" class="zoom-overlay no-print" @click.self="zoomOpen=false">
      <div style="background:#FFF;border-radius:10px;width:96vw;height:94vh;display:flex;flex-direction:column;padding:16px;box-shadow:0 12px 48px rgba(0,0,0,.3)">
        <div style="display:flex;align-items:center;gap:10px;margin-bottom:12px">
          <h3 style="margin:0;font-size:15px">所室 × 功能矩阵（{{ matrixRows.length }} × {{ matrixCols.length }}）</h3>
          <div style="margin-left:auto;display:flex;align-items:center;gap:6px">
            <button v-for="z in zoomLevels" :key="z" @click="zoom=z"
              :style="{ padding:'4px 8px',border:'1px solid '+(zoom===z?'#0F6CBD':'#D1D1D1'),background:zoom===z?'#EFF6FC':'#FFF',color:zoom===z?'#0F6CBD':'#616161',borderRadius:4,cursor:'pointer',fontSize:11 }">{{ z }}%</button>
            <button @click="zoomOpen=false" style="margin-left:8px;padding:4px 12px;border:1px solid #D1D1D1;background:#FFF;border-radius:4px;cursor:pointer;font-size:12px">关闭 (Esc)</button>
          </div>
        </div>
        <div style="flex:1;overflow:auto;border:1px solid #E0E0E0;border-radius:6px">
          <table style="border-collapse:collapse;font-size:11px;white-space:nowrap;transform-origin:top left" :style="{ zoom: zoom/100 }">
            <thead><tr>
              <th style="padding:5px;background:#F5F5F5;position:sticky;left:0;top:0;z-index:2">所室＼功能</th>
              <th v-for="c in matrixCols" :key="c.key" style="padding:5px;background:#F5F5F5;position:sticky;top:0;z-index:1">{{ c.label }}</th>
            </tr></thead>
            <tbody>
              <tr v-for="r in matrixRows" :key="r">
                <td style="padding:5px;background:#F5F5F5;position:sticky;left:0;z-index:1;font-weight:600">{{ r }}</td>
                <td v-for="c in matrixCols" :key="c.key" @click="drillCell(r,c)"
                  :style="{ padding:'5px',textAlign:'center',background:cellColor(cellValue(r,c)),color:cellText(cellValue(r,c)),cursor:'pointer' }">
                  {{ cellValue(r,c)>0?fmt(cellValue(r,c)):'·' }}
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.zoom-overlay { position: fixed; inset: 0; background: rgba(0,0,0,.5); display: flex; align-items: center; justify-content: center; z-index: 100; }
.drill-panel { border-color: #C7E0F4 !important; }
@media print {
  .no-print { display: none !important; }
  .view-block { display: block !important; }
  .sine-page { padding: 0 !important; }
  .zoom-overlay { display: none !important; }
}
</style>
