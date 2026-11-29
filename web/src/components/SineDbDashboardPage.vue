<script setup lang="ts">
import { ref, computed, watch, onMounted } from 'vue'
import { apiClient } from '../api/client'
import MultiSelect from './MultiSelect.vue'
import type { SineDashboard, SineDbConfig } from '../types'

type Granularity = 'year' | 'half' | 'quarter' | 'month' | 'week' | 'day' | 'custom'
const GRANULARITIES: { key: Granularity; label: string }[] = [
  { key: 'year', label: '年' }, { key: 'half', label: '半年' }, { key: 'quarter', label: '季度' },
  { key: 'month', label: '月' }, { key: 'week', label: '周' }, { key: 'day', label: '日' },
]
const STORE_KEY = 'sinedb_time_view_v1'

function loadView(): { granularity: Granularity; start: string; end: string } {
  try {
    const raw = localStorage.getItem(STORE_KEY)
    if (raw) {
      const s = JSON.parse(raw)
      return { granularity: s.granularity || 'month', start: String(s.start || ''), end: String(s.end || '') }
    }
  } catch { /* ignore */ }
  return { granularity: 'month', start: '', end: '' }
}
const saved = loadView()
const granularity = ref<Granularity>(saved.granularity)
const start = ref(saved.start)
const end = ref(saved.end)
watch([granularity, start, end], () => {
  try {
    localStorage.setItem(STORE_KEY, JSON.stringify({ granularity: granularity.value, start: start.value, end: end.value }))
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
    const day = new Date(y, m, now.getDate())
    const offset = (day.getDay() + 6) % 7
    const from = new Date(y, m, day.getDate() - offset)
    const to = new Date(from.getFullYear(), from.getMonth(), from.getDate() + 6)
    return { start: ymd(from), end: ymd(to) }
  }
  return { start: ymd(now), end: ymd(now) }
}
if (!start.value || !end.value) {
  const r = rangeFor(saved.granularity === 'custom' ? 'month' : saved.granularity)
  start.value = r.start
  end.value = r.end
}

const dbConfig = ref<SineDbConfig | null>(null)
const data = ref<SineDashboard | null>(null)
const loading = ref(false)
const err = ref('')

async function loadConfig() {
  try { dbConfig.value = await apiClient.getSineDbConfig() }
  catch (e: any) { err.value = e.message || '读取 DB 配置失败' }
}
async function query() {
  if (!start.value || !end.value) { err.value = '请选择起止日期'; return }
  if (start.value > end.value) { err.value = '开始日期不能晚于结束日期'; return }
  loading.value = true
  err.value = ''
  try {
    const r = await apiClient.getSineDbStats(start.value, end.value)
    if (r.error) { err.value = r.error; data.value = null; return }
    data.value = r as SineDashboard
  } catch (e: any) { err.value = e.message || '查询失败'; data.value = null }
  finally { loading.value = false }
}
function applyGranularity(g: Granularity) {
  granularity.value = g
  const r = rangeFor(g)
  start.value = r.start
  end.value = r.end
  query()
}
function applyCustom() {
  granularity.value = 'custom'
  query()
}
function printPage() {
  window.print()
}

type ViewKey = 'rooms' | 'features' | 'matrix' | 'rw'
const view = ref<ViewKey>('rooms')
const views: { key: ViewKey; label: string }[] = [
  { key: 'rooms', label: '所室全景' }, { key: 'features', label: '功能全景' },
  { key: 'matrix', label: '所室 × 功能矩阵' }, { key: 'rw', label: '读写结构' },
]
const drill = ref<{ type: 'room' | 'feature' | 'cell'; name: string; sub?: string } | null>(null)
const d = computed(() => data.value)

function fmt(v: any): string {
  const n = Number(v)
  return Number.isFinite(n) ? n.toLocaleString('zh-CN') : '0'
}
function pct(v: any): string {
  const n = Number(v)
  return Number.isFinite(n) ? n.toFixed(1) + '%' : '0%'
}
function boldRoom(name: string): boolean {
  return name.includes('产品所') || name.includes('质量')
}
function barWidth(v: number, max: number): string {
  return max > 0 ? `${Math.max(2, (v / max) * 100)}%` : '0%'
}
function featureDisplay(f: { label: string; module: string }): string {
  return `${f.label}（${f.module}）`
}
const selectedRooms = ref<string[]>([])
const selectedFeatures = ref<string[]>([])
const roomOptions = computed(() => d.value?.matrix.rooms || [])
const featureOptions = computed(() => (d.value?.matrix.features || []).map(featureDisplay))
const roomRows = computed(() => {
  const all = d.value?.matrix.rooms || []
  return selectedRooms.value.length ? all.filter(r => selectedRooms.value.includes(r)) : all
})
const colRows = computed(() => {
  const all = d.value?.matrix.features || []
  if (!selectedFeatures.value.length) return all
  return all.filter(f => selectedFeatures.value.includes(featureDisplay(f)))
})
function cellValue(room: string, featureKey: string): number {
  const ri = (d.value?.matrix.rooms || []).indexOf(room)
  const ci = (d.value?.matrix.features || []).findIndex(f => f.key === featureKey)
  if (ri < 0 || ci < 0) return 0
  const v = d.value?.matrix.cells[ri]?.[ci]
  return Number.isFinite(v) ? Number(v) : 0
}
function cellColor(v: number): string {
  const max = Number(d.value?.matrix.max || 0)
  if (!v || max <= 0) return '#FFFFFF'
  const ratio = Math.log1p(v) / Math.log1p(max)
  return `rgba(15,108,189,${(0.08 + ratio * 0.72).toFixed(3)})`
}
function drillCell(room: string, feature: { key: string; label: string }) {
  drill.value = { type: 'cell', name: room, sub: feature.label }
}
const roomDetail = computed(() => d.value?.rooms.find(r => r.name === drill.value?.name) || null)
const featureDetail = computed(() => d.value?.features.find(f => f.key === drill.value?.name) || null)
</script>

<template>
  <div style="padding:20px;box-sizing:border-box">
    <div style="display:flex;align-items:center;gap:10px;flex-wrap:wrap;margin-bottom:12px" class="no-print">
      <h2 style="margin:0 12px 0 0;font-size:18px">SINE DB 访问统计</h2>
      <button v-for="g in GRANULARITIES" :key="g.key" @click="applyGranularity(g.key)"
        :style="{padding:'6px 10px',border:'1px solid '+(granularity===g.key?'#0F6CBD':'#D1D1D1'),borderRadius:4,background:granularity===g.key?'#EAF3FC':'#FFFFFF',color:granularity===g.key?'#0F6CBD':'#242424',fontSize:12,cursor:'pointer'}">
        {{ g.label }}
      </button>
      <input v-model="start" type="date" style="padding:6px;border:1px solid #D1D1D1;border-radius:4;font-size:12px" />
      <span style="color:#9E9E9E">至</span>
      <input v-model="end" type="date" style="padding:6px;border:1px solid #D1D1D1;border-radius:4;font-size:12px" />
      <button @click="applyCustom" :disabled="loading"
        style="padding:6px 12px;border:1px solid #0F6CBD;border-radius:4;background:#0F6CBD;color:#FFFFFF;font-size:12px;cursor:pointer">
        {{ loading ? '查询中…' : '查询统计' }}
      </button>
      <button @click="printPage" style="padding:6px 12px;border:1px solid #D1D1D1;border-radius:4;background:#FFFFFF;font-size:12px;cursor:pointer">打印 / PDF</button>
      <span v-if="d?.generatedAt" style="margin-left:auto;font-size:11px;color:#9E9E9E">生成于 {{ d.generatedAt }} · {{ d.timeRange }}</span>
    </div>

    <div v-if="dbConfig && !dbConfig.configured" style="padding:12px;background:#FFF4E5;border:1px solid #FFCC80;border-radius:6;color:#8A4B00;font-size:12px;margin-bottom:12px">
      未配置 DB 直连账号：请到「配置管理 → SINE DB 统计」填写地址/账号/密码并保存。原「SINE 访问统计」模块不受影响。
    </div>
    <div v-else-if="dbConfig" style="font-size:11px;color:#9E9E9E;margin-bottom:12px">
      数据源 {{ dbConfig.url }} · {{ dbConfig.user }} · 密码 {{ dbConfig.passwordMasked }}
    </div>
    <div v-if="err" style="padding:12px;background:#FFEBEE;border:1px solid #EF9A9A;border-radius:6;color:#B71C1C;font-size:12px;margin-bottom:12px">
      {{ err }}
    </div>

    <template v-if="d">
      <div style="display:grid;grid-template-columns:repeat(6,minmax(120px,1fr));gap:10px;margin-bottom:12px">
        <div v-for="k in [
          { label:'总访问量', value:fmt(d.kpi.totalVisits) },
          { label:'活跃用户', value:fmt(d.kpi.activeUsers) },
          { label:'覆盖所室', value:fmt(d.kpi.roomCount) },
          { label:'功能模块', value:fmt(d.kpi.featureCount) },
          { label:'查询占比', value:pct(d.kpi.queryPct) },
          { label:'通用型功能', value:fmt(d.kpi.universalCount) },
        ]" :key="k.label" style="background:#FFFFFF;border:1px solid #E0E0E0;border-radius:8;padding:12px">
          <div style="font-size:11px;color:#757575">{{ k.label }}</div>
          <div style="font-size:20px;font-weight:700;color:#0F6CBD;margin-top:4px">{{ k.value }}</div>
        </div>
      </div>
      <div style="padding:10px 14px;background:#EAF3FC;border-radius:6;font-size:12px;color:#242424;margin-bottom:12px">{{ d.kpi.conclusion }}</div>

      <div style="display:flex;gap:6px;flex-wrap:wrap;margin-bottom:12px" class="no-print">
        <button v-for="v in views" :key="v.key" @click="view=v.key"
          :style="{padding:'6px 12px',border:'1px solid '+(view===v.key?'#0F6CBD':'#D1D1D1'),borderRadius:4,background:view===v.key?'#EAF3FC':'#FFFFFF',color:view===v.key?'#0F6CBD':'#242424',fontSize:12,cursor:'pointer'}">
          {{ v.label }}
        </button>
      </div>

      <div style="display:flex;gap:12px;align-items:flex-start">
        <div style="flex:1;min-width:0">
          <section v-show="view==='rooms'" style="background:#FFFFFF;border:1px solid #E0E0E0;border-radius:8;padding:14px">
            <h3 style="margin:0 0 10px;font-size:14px">所室画像（按访问量）</h3>
            <table style="width:100%;border-collapse:collapse;font-size:12px">
              <thead><tr style="background:#F5F5F5;color:#616161">
                <th style="text-align:left;padding:7px">所室</th><th style="padding:7px">访问量</th><th style="padding:7px">用户</th>
                <th style="padding:7px">人均</th><th style="padding:7px">剔除头部</th><th style="padding:7px">主面子模块</th><th style="padding:7px">占比</th>
              </tr></thead>
              <tbody>
                <tr v-for="r in d.rooms" :key="r.name" @click="drill={type:'room',name:r.name}" style="cursor:pointer;border-top:1px solid #F0F0F0">
                  <td style="padding:7px"><b v-if="boldRoom(r.name)">{{ r.name }}</b><span v-else>{{ r.name }}</span></td>
                  <td style="padding:7px;text-align:right">{{ fmt(r.visits) }}</td>
                  <td style="padding:7px;text-align:right">{{ fmt(r.users) }}</td>
                  <td style="padding:7px;text-align:right">{{ fmt(Math.round(r.avg)) }}</td>
                  <td style="padding:7px;text-align:right">{{ fmt(Math.round(r.avgExTop1)) }}</td>
                  <td style="padding:7px">{{ r.topSub }}</td>
                  <td style="padding:7px;text-align:right">{{ pct(r.share) }}</td>
                </tr>
              </tbody>
            </table>
          </section>

          <section v-show="view==='features'" style="background:#FFFFFF;border:1px solid #E0E0E0;border-radius:8;padding:14px">
            <h3 style="margin:0 0 10px;font-size:14px">功能画像（按访问量）</h3>
            <table style="width:100%;border-collapse:collapse;font-size:12px">
              <thead><tr style="background:#F5F5F5;color:#616161">
                <th style="text-align:left;padding:7px">功能</th><th style="padding:7px">模块</th><th style="padding:7px">访问量</th>
                <th style="padding:7px">用户</th><th style="padding:7px">所室</th><th style="padding:7px">HHI</th><th style="padding:7px">主操作</th><th style="padding:7px">类型</th>
              </tr></thead>
              <tbody>
                <tr v-for="f in d.features" :key="f.key" @click="drill={type:'feature',name:f.key}" style="cursor:pointer;border-top:1px solid #F0F0F0">
                  <td style="padding:7px">{{ f.label }}</td><td style="padding:7px">{{ f.module }}</td>
                  <td style="padding:7px;text-align:right">{{ fmt(f.visits) }}</td>
                  <td style="padding:7px;text-align:right">{{ fmt(f.users) }}</td>
                  <td style="padding:7px;text-align:right">{{ fmt(f.roomCount) }}</td>
                  <td style="padding:7px;text-align:right">{{ f.hhi.toFixed(3) }}</td>
                  <td style="padding:7px">{{ f.mainOp }}</td><td style="padding:7px">{{ f.kind }}</td>
                </tr>
              </tbody>
            </table>
          </section>

          <section v-show="view==='matrix'" style="background:#FFFFFF;border:1px solid #E0E0E0;border-radius:8;padding:14px">
            <div style="display:flex;align-items:center;gap:8px;flex-wrap:wrap;margin-bottom:10px" class="no-print">
              <MultiSelect v-model="selectedRooms" :options="roomOptions" placeholder="筛选所室" />
              <MultiSelect v-model="selectedFeatures" :options="featureOptions" placeholder="筛选功能" />
              <span style="font-size:11px;color:#9E9E9E">{{ roomRows.length }}/{{ d.matrix.rooms.length }} 所室 · {{ colRows.length }}/{{ d.matrix.features.length }} 功能 · 色阶：对数刻度</span>
            </div>
            <div style="overflow:auto;max-height:620px">
              <table style="border-collapse:collapse;font-size:11px;white-space:nowrap">
                <thead><tr>
                  <th style="position:sticky;left:0;top:0;background:#F5F5F5;z-index:2;padding:6px">所室 \ 功能</th>
                  <th v-for="f in colRows" :key="f.key" style="position:sticky;top:0;background:#F5F5F5;z-index:1;padding:6px">{{ f.label }}</th>
                </tr></thead>
                <tbody>
                  <tr v-for="r in roomRows" :key="r">
                    <td style="position:sticky;left:0;background:#FFFFFF;padding:6px;font-weight:600">{{ r }}</td>
                    <td v-for="f in colRows" :key="f.key" @click="drillCell(r,f)"
                      :style="{padding:'6px',textAlign:'right',cursor:'pointer',background:cellColor(cellValue(r,f.key))}">
                      {{ fmt(cellValue(r, f.key)) }}
                    </td>
                  </tr>
                </tbody>
              </table>
            </div>
          </section>

          <section v-show="view==='rw'" style="background:#FFFFFF;border:1px solid #E0E0E0;border-radius:8;padding:14px">
            <h3 style="margin:0 0 10px;font-size:14px">操作大类</h3>
            <div style="display:flex;gap:8px;flex-wrap:wrap;margin-bottom:14px">
              <div v-for="c in d.readWrite.categories" :key="c.name" style="border:1px solid #E0E0E0;border-radius:6;padding:8px 12px;min-width:110px">
                <div style="font-size:11px;color:#757575">{{ c.name }}</div>
                <div style="font-size:15px;font-weight:600">{{ fmt(c.visits) }} · {{ pct(c.share) }}</div>
              </div>
            </div>
            <div style="display:grid;grid-template-columns:1fr 1fr;gap:12px">
              <div>
                <h4 style="margin:0 0 6px;font-size:13px">功能编辑占比 TOP</h4>
                <div v-for="r in d.readWrite.featureEditTop" :key="r.name" style="font-size:12px;margin-bottom:5px">
                  {{ r.name }}：{{ pct(r.editPct) }}
                  <div style="height:6px;background:#F0F0F0;border-radius:3px;margin-top:3px">
                    <div :style="{width:barWidth(r.editPct,100),height:'6px',background:'#0F6CBD',borderRadius:'3px'}"></div>
                  </div>
                </div>
              </div>
              <div>
                <h4 style="margin:0 0 6px;font-size:13px">所室编辑占比 TOP</h4>
                <div v-for="r in d.readWrite.roomEditTop" :key="r.name" style="font-size:12px;margin-bottom:5px">
                  {{ r.name }}：{{ pct(r.editPct) }}
                  <div style="height:6px;background:#F0F0F0;border-radius:3px;margin-top:3px">
                    <div :style="{width:barWidth(r.editPct,100),height:'6px',background:'#0F6CBD',borderRadius:'3px'}"></div>
                  </div>
                </div>
              </div>
            </div>
          </section>

          <section style="background:#FFFFFF;border:1px solid #E0E0E0;border-radius:8;padding:14px;margin-top:12px">
            <h3 style="margin:0 0 10px;font-size:14px">风险分析</h3>
            <div style="display:grid;grid-template-columns:repeat(auto-fill,minmax(230px,1fr));gap:10px">
              <div v-for="(r,i) in d.risks" :key="i" style="border-left:3px solid #FF9800;background:#FAFAFA;border-radius:4;padding:10px">
                <div style="font-size:12px;font-weight:600">{{ r.title }}</div>
                <div style="font-size:11px;color:#616161;margin-top:4px">{{ r.detail }}</div>
              </div>
            </div>
          </section>
        </div>

        <aside v-if="drill" style="width:260px;flex-shrink:0;background:#FFFFFF;border:1px solid #E0E0E0;border-radius:8;padding:14px">
          <div style="display:flex;justify-content:space-between;align-items:center;margin-bottom:8px">
            <b style="font-size:13px">下钻详情</b>
            <span @click="drill=null" style="cursor:pointer;color:#9E9E9E;font-size:12px">关闭</span>
          </div>
          <template v-if="drill.type==='room' && roomDetail">
            <div style="font-size:14px;font-weight:600;margin-bottom:8px">{{ roomDetail.name }}</div>
            <div style="font-size:12px;line-height:1.8">
              <div>访问量：{{ fmt(roomDetail.visits) }}（{{ pct(roomDetail.share) }}）</div>
              <div>活跃用户：{{ fmt(roomDetail.users) }}</div>
              <div>主面子模块：{{ roomDetail.topSub }}（{{ pct(roomDetail.topSubShare) }}）</div>
              <div>TOP1 用户：{{ roomDetail.topUser }}（{{ pct(roomDetail.topUserShare) }}）</div>
            </div>
          </template>
          <template v-else-if="drill.type==='feature' && featureDetail">
            <div style="font-size:14px;font-weight:600;margin-bottom:8px">{{ featureDetail.label }}</div>
            <div style="font-size:12px;line-height:1.8">
              <div>访问量：{{ fmt(featureDetail.visits) }}（{{ pct(featureDetail.share) }}）</div>
              <div>用户 / 所室：{{ fmt(featureDetail.users) }} / {{ fmt(featureDetail.roomCount) }}</div>
              <div>TOP 所室：{{ featureDetail.topRoom }}（{{ pct(featureDetail.topRoomShare) }}）</div>
              <div>类型：{{ featureDetail.kind }} · HHI {{ featureDetail.hhi.toFixed(3) }}</div>
            </div>
          </template>
          <template v-else>
            <div style="font-size:14px;font-weight:600">{{ drill.name }} × {{ drill.sub }}</div>
            <div style="font-size:24px;color:#0F6CBD;font-weight:700;margin-top:10px">{{ fmt(cellValue(drill.name, (d.matrix.features.find(f=>f.label===drill?.sub)||{key:''}).key)) }}</div>
          </template>
        </aside>
      </div>
    </template>
    <div v-else-if="!loading && !err" style="padding:40px;text-align:center;color:#9E9E9E;font-size:13px">
      请选择时间范围并点击「查询统计」，直接读取 MySQL 访问日志生成看板。
    </div>
  </div>
</template>

<style scoped>
@media print {
  .no-print { display: none !important; }
  section { break-inside: avoid; }
}
</style>
