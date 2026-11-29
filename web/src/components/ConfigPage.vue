<script setup lang="ts">
import { ref, watch, inject, onMounted, computed } from 'vue'
import { apiClient } from '../api/client'
import type { JiraConfig, RelatedProject, AIBalanceInfo, AICallLog, AIPrice, AIOutput, CredOptions } from '../types'
import MultiSelect from './MultiSelect.vue'

const props = defineProps<{ config: JiraConfig | null }>()
const emit = defineEmits(['saved'])
const refreshConfig = inject<() => Promise<void>>('refreshConfig')

const form = ref({ baseUrl: '', pat: '', browseBaseUrl: '' })
const msg = ref('')
const msgType = ref<'ok' | 'err'>('ok')
const busy = ref(false)

const aiForm = ref({ baseUrl: '', apiKey: '', model: '' })
const aiMasked = ref('')
const aiConfigured = ref(false)
const aiMsg = ref('')
const aiMsgType = ref<'ok' | 'err'>('ok')
const aiBusy = ref(false)
const aiModels = ref<string[]>([])
const modelsLoading = ref(false)

async function loadModels(auto = false) {
  if (!aiForm.value.apiKey && !aiConfigured.value) {
    if (!auto) setAiMsg('请先填写 API Key 再获取模型列表', 'err')
    return
  }
  modelsLoading.value = true
  if (!auto) setAiMsg('', 'ok')
  try {
    const r = await apiClient.listAIModels({ baseUrl: aiForm.value.baseUrl, apiKey: aiForm.value.apiKey })
    if (r.ok && r.models?.length) {
      aiModels.value = r.models
      if (!auto) setAiMsg(`已获取 ${r.models.length} 个模型`, 'ok')
    } else if (!r.ok) {
      if (!auto) setAiMsg('获取模型失败：' + (r.error || '未知错误'), 'err')
    }
  } catch (e: any) {
    if (!auto) setAiMsg('获取模型失败：' + e.message, 'err')
  } finally {
    modelsLoading.value = false
  }
}

// —— API 账户余额 ——
const balance = ref<{ ok: boolean; error?: string; infos: AIBalanceInfo[] } | null>(null)
const balanceBusy = ref(false)
async function loadBalance() {
  balanceBusy.value = true
  try {
    balance.value = await apiClient.aiBalance()
  } catch (e: any) {
    balance.value = { ok: false, infos: [], error: e.message }
  } finally {
    balanceBusy.value = false
  }
}

// —— 系统 AI 调用日志 ——
const callLogs = ref<AICallLog[]>([])
const logsLoading = ref(false)
const logStats = computed(() => ({
  count: callLogs.value.length,
  tokens: callLogs.value.reduce((s, l) => s + l.totalTokens, 0),
  cost: callLogs.value.reduce((s, l) => s + l.cost, 0),
}))
async function loadCallLogs() {
  logsLoading.value = true
  try {
    callLogs.value = (await apiClient.aiCallLogs()).logs
  } catch { /* ignore */ } finally {
    logsLoading.value = false
  }
}

// 可维护模型单价（元/百万 token）
const pricing = ref<Record<string, AIPrice>>({})
const pricingDefault = ref<AIPrice>({ input: 2, cachedInput: 0.5, output: 8 })
const pricingMsg = ref('')
async function loadPricing() {
  try {
    const r = await apiClient.getAIPricing()
    pricing.value = { ...r.prices }
    pricingDefault.value = r.default
  } catch { /* ignore */ }
}
async function savePricing() {
  pricingMsg.value = ''
  try {
    await apiClient.saveAIPricing(pricing.value)
    pricingMsg.value = '已保存'
  } catch (e: any) { pricingMsg.value = '保存失败：' + e.message }
}
function addPricingRow() {
  const key = `新模型${Object.keys(pricing.value).length + 1}`
  pricing.value = { ...pricing.value, [key]: { ...pricingDefault.value } }
}
function removePricingRow(key: string) {
  const next = { ...pricing.value }
  delete next[key]
  pricing.value = next
}

// AI 生成历史
const aiOutputs = ref<AIOutput[]>([])
async function loadAIOutputs() {
  try { aiOutputs.value = (await apiClient.listAIOutputs({ limit: 30 })).outputs } catch { /* ignore */ }
}
async function deleteAIOutput(id: string) {
  try { await apiClient.deleteAIOutput(id); await loadAIOutputs() } catch { /* ignore */ }
}
function fmtTime(s: string) {
  const d = new Date(s)
  return isNaN(d.getTime()) ? s : d.toLocaleString('zh-CN', { hour12: false })
}

onMounted(async () => {
  loadBalance()
  loadCallLogs()
  loadPricing()
  loadAIOutputs()
  try {
    const cfg = await apiClient.getAIConfig()
    aiForm.value.baseUrl = cfg.baseUrl
    aiForm.value.model = cfg.model
    aiMasked.value = cfg.apiKeyMasked
    aiConfigured.value = cfg.configured
    if (cfg.configured) loadModels(true) // 已配置时自动拉取官方模型列表
  } catch { /* ignore */ }
  try {
    related.value = (await apiClient.getRelatedConfig()).projects
  } catch { /* ignore */ }
  try { projectNames.value = (await apiClient.getProjectList()).projects } catch { /* ignore */ }
  try { excluded.value = (await apiClient.getExcludedProjects()).projects } catch { /* ignore */ }
  await loadSineConfig()
  await loadSineDbConfig()
  await loadCredOpts()
})

// —— 项目排除配置 ——
const projectNames = ref<Record<string, string>>({})
const excluded = ref<string[]>([])
const excludeMsg = ref('')
const excludeMsgType = ref<'ok' | 'err'>('ok')
const excludeBusy = ref(false)

// 项目中文名（缺失时仅显示 KEY），同「我的任务」页口径
function projectLabel(key: string): string {
  const name = projectNames.value[key]
  if (!name) return key
  return `${name} (${key})`
}
function projectKeyFromLabel(label: string): string {
  const m = label.match(/\(([^)]+)\)$/)
  return m ? m[1] : label
}
const allProjectOptions = computed(() => Object.keys(projectNames.value).sort().map(projectLabel))
const excludedLabels = computed({
  get: () => excluded.value.map(projectLabel),
  set: (labels: string[]) => { excluded.value = labels.map(projectKeyFromLabel) }
})

async function saveExcluded() {
  excludeBusy.value = true
  excludeMsg.value = ''
  try {
    await apiClient.updateExcludedProjects(excluded.value)
    setExcludeMsg(`保存成功，排除 ${excluded.value.length} 个项目，「我的任务」已按新配置生效`, 'ok')
  } catch (e: any) {
    setExcludeMsg('保存失败：' + e.message, 'err')
  } finally {
    excludeBusy.value = false
  }
}

function setExcludeMsg(text: string, type: 'ok' | 'err') {
  excludeMsg.value = text
  excludeMsgType.value = type
}

// —— 与我相关配置 ——
const related = ref<RelatedProject[]>([])
const relatedMsg = ref('')
const relatedMsgType = ref<'ok' | 'err'>('ok')
const relatedBusy = ref(false)

function addRelatedRow() {
  related.value.push({ project: '', statuses: [], reporter: '', assignee: '' })
}
function removeRelatedRow(idx: number) {
  related.value.splice(idx, 1)
}
// statuses 以逗号分隔文本编辑
function statusesText(v: RelatedProject): string {
  return (v.statuses || []).join('，')
}
function setStatusesText(v: RelatedProject, text: string) {
  v.statuses = text.split(/[，,]/).map(s => s.trim()).filter(Boolean)
}

async function saveRelated() {
  relatedBusy.value = true
  relatedMsg.value = ''
  try {
    const valid = related.value.filter(p => p.project.trim())
    for (const p of valid) p.project = p.project.trim().toUpperCase()
    await apiClient.updateRelatedConfig(valid)
    related.value = valid
    setRelatedMsg('保存成功，首页与数字化项目页的「与我相关」已按新配置生效', 'ok')
  } catch (e: any) {
    setRelatedMsg('保存失败：' + e.message, 'err')
  } finally {
    relatedBusy.value = false
  }
}

function setRelatedMsg(text: string, type: 'ok' | 'err') {
  relatedMsg.value = text
  relatedMsgType.value = type
}

watch(
  () => props.config,
  (cfg) => {
    if (cfg) {
      form.value.baseUrl = cfg.baseUrl
      form.value.browseBaseUrl = cfg.browseBaseUrl || ''
      // pat 不回填（脱敏且留空表示不改）
    }
  },
  { immediate: true }
)

function setMsg(text: string, type: 'ok' | 'err') {
  msg.value = text
  msgType.value = type
}

async function test() {
  busy.value = true
  setMsg('', 'ok')
  try {
    const r = await apiClient.testConfig({ baseUrl: form.value.baseUrl, pat: form.value.pat })
    if (r.ok) setMsg(`连接成功：${r.displayName || 'JIRA 账户'}`, 'ok')
    else setMsg(`连接失败：${r.error || '未知错误'}`, 'err')
  } catch (e: any) {
    setMsg('连接失败：' + e.message, 'err')
  } finally {
    busy.value = false
  }
}

async function save() {
  busy.value = true
  setMsg('', 'ok')
  try {
    await apiClient.updateConfig({
      baseUrl: form.value.baseUrl,
      pat: form.value.pat,
      browseBaseUrl: form.value.browseBaseUrl
    })
    form.value.pat = ''
    await refreshConfig?.()
    setMsg('保存成功，配置已即时生效（无需重启）', 'ok')
    emit('saved')
  } catch (e: any) {
    setMsg('保存失败：' + e.message, 'err')
  } finally {
    busy.value = false
  }
}

function setAiMsg(text: string, type: 'ok' | 'err') {
  aiMsg.value = text
  aiMsgType.value = type
}

async function testAI() {
  aiBusy.value = true
  setAiMsg('', 'ok')
  try {
    const r = await apiClient.testAIConfig(aiForm.value)
    if (r.ok) setAiMsg(`连接成功：模型回复「${(r.reply || '').slice(0, 60)}」`, 'ok')
    else setAiMsg(`连接失败：${r.error || '未知错误'}`, 'err')
  } catch (e: any) {
    setAiMsg('连接失败：' + e.message, 'err')
  } finally {
    aiBusy.value = false
  }
}

async function saveAI() {
  aiBusy.value = true
  setAiMsg('', 'ok')
  try {
    const cfg = await apiClient.updateAIConfig(aiForm.value)
    aiForm.value.apiKey = ''
    aiMasked.value = cfg.apiKeyMasked
    aiConfigured.value = cfg.configured
    setAiMsg('保存成功', 'ok')
  } catch (e: any) {
    setAiMsg('保存失败：' + e.message, 'err')
  } finally {
    aiBusy.value = false
  }
}

// —— 样式复用 ——
const card = 'background:#FFFFFF;border:1px solid #E0E0E0;border-radius:8px;padding:22px 24px'
const cardTitle = 'margin:0;font-size:14px;font-weight:600'
const cardDesc = 'margin:6px 0 0;font-size:11px;color:#BDBDBD'
const field = 'display:block;font-size:12px;color:#616161'
const input = 'display:block;width:100%;margin-top:6px;padding:8px 10px;border:1px solid #D1D1D1;border-radius:4px;font-size:12px;box-sizing:border-box'
const btnTest = 'padding:5px 14px;border:1px solid #0F6CBD;background:#FFFFFF;color:#0F6CBD;border-radius:4px;cursor:pointer;font-size:12px'
const btnSave = 'padding:5px 14px;border:none;background:#0F6CBD;color:#FFFFFF;border-radius:4px;cursor:pointer;font-size:12px'

// —— SINE 访问统计凭证配置 ——
const SINE_DEFAULT_BASE_URL = 'https://idisplayvision.tcl.com'
const sineForm = ref({ baseUrl: SINE_DEFAULT_BASE_URL, loginPath: '/sine/manager/api/auth/login', username: '', password: '', token: '' })
const sineConfigured = ref(false)
const sineMasked = ref({ password: '', token: '' })
const sineMsg = ref('')
const sineMsgType = ref<'ok' | 'err'>('ok')
const sineBusy = ref(false)
async function loadSineConfig() {
  try {
    const cfg = await apiClient.getSineConfig()
    sineForm.value.baseUrl = cfg.baseUrl || SINE_DEFAULT_BASE_URL
    sineForm.value.loginPath = cfg.loginPath || '/sine/manager/api/auth/login'
    sineForm.value.username = cfg.username
    sineConfigured.value = cfg.configured
    sineMasked.value = { password: cfg.passwordMasked, token: cfg.tokenMasked }
  } catch { /* ignore */ }
}
async function saveSineSilent() {
  return apiClient.updateSineConfig({
    baseUrl: sineForm.value.baseUrl, loginPath: sineForm.value.loginPath,
    username: sineForm.value.username, password: sineForm.value.password, token: sineForm.value.token
  })
}
async function saveSineConfig() {
  sineMsg.value = ''
  if (!sineForm.value.baseUrl.trim()) { setSineMsg('服务地址不能为空', 'err'); return }
  sineBusy.value = true
  try {
    const r = await saveSineSilent()
    sineConfigured.value = r.configured
    sineForm.value.password = ''
    sineForm.value.token = ''
    await loadSineConfig()
    setSineMsg('已保存，凭证已加密存储', 'ok')
  } catch (e: any) { setSineMsg('保存失败：' + e.message, 'err') }
  finally { sineBusy.value = false }
}
async function testSineConfig() {
  sineMsg.value = ''
  if (!sineForm.value.baseUrl.trim()) { setSineMsg('请先填写服务地址', 'err'); return }
  sineBusy.value = true
  try {
    // 测试用当前表单凭证：先落库（密码留空保留原值），再测连接
    const saved = await saveSineSilent()
    sineConfigured.value = saved.configured
    const r = await apiClient.testSineConfig()
    if (saved.configured) {
      sineForm.value.password = ''
      sineForm.value.token = ''
      await loadSineConfig()
    }
    if (r.ok) setSineMsg(`连接成功：${r.modules} 个模块 / ${r.subModules} 个子模块`, 'ok')
    else setSineMsg('连接失败：' + (r.error || '未知错误'), 'err')
  } catch (e: any) { setSineMsg('连接失败：' + e.message, 'err') }
  finally { sineBusy.value = false }
}
function setSineMsg(text: string, type: 'ok' | 'err') {
  sineMsg.value = text
  sineMsgType.value = type
}

// —— SINE DB 直连统计凭证配置 ——
const sineDbForm = ref({ url: '', user: '', password: '' })
const sineDbConfigured = ref(false)
const sineDbMasked = ref('')
const sineDbMsg = ref('')
const sineDbMsgType = ref<'ok' | 'err'>('ok')
const sineDbBusy = ref(false)
async function loadSineDbConfig() {
  try {
    const cfg = await apiClient.getSineDbConfig()
    sineDbForm.value.url = cfg.url
    sineDbForm.value.user = cfg.user
    sineDbConfigured.value = cfg.configured
    sineDbMasked.value = cfg.passwordMasked
  } catch { /* ignore */ }
}
async function saveSineDbConfig() {
  sineDbMsg.value = ''
  if (!sineDbForm.value.url.trim() || !sineDbForm.value.user.trim()) {
    setSineDbMsg('数据库地址和账号不能为空', 'err'); return
  }
  sineDbBusy.value = true
  try {
    const r = await apiClient.updateSineDbConfig({
      url: sineDbForm.value.url, user: sineDbForm.value.user, password: sineDbForm.value.password
    })
    sineDbConfigured.value = r.configured
    sineDbForm.value.password = ''
    await loadSineDbConfig()
    setSineDbMsg('已保存，凭证已加密存储；可到「SINE DB 访问统计」页查询验证', 'ok')
  } catch (e: any) { setSineDbMsg('保存失败：' + e.message, 'err') }
  finally { sineDbBusy.value = false }
}
function setSineDbMsg(text: string, type: 'ok' | 'err') {
  sineDbMsg.value = text
  sineDbMsgType.value = type
}

// —— Tab 页签 ——
type TabKey = 'jira' | 'ai' | 'related' | 'exclude' | 'credopts' | 'sine' | 'sinedb'
const activeTab = ref<TabKey>('jira')
const tabs: { key: TabKey; label: string; ok: () => boolean }[] = [
  { key: 'jira', label: 'JIRA 数据源', ok: () => !!props.config?.configured },
  { key: 'ai', label: 'DeepSeek AI', ok: () => aiConfigured.value },
  { key: 'sine', label: 'SINE 访问统计', ok: () => sineConfigured.value },
  { key: 'sinedb', label: 'SINE DB 统计', ok: () => sineDbConfigured.value },
  { key: 'related', label: '与我相关', ok: () => related.value.length > 0 },
  { key: 'exclude', label: '项目排除', ok: () => excluded.value.length > 0 },
  { key: 'credopts', label: '账号字段选项', ok: () => credOptLoaded.value },
]

// —— 账号密码管理的字段选项字典 ——
const credOpts = ref<CredOptions>({ categories: [], accountTypes: [] })
const credOptLoaded = ref(false)
const credOptMsg = ref('')
const credOptMsgType = ref<'ok' | 'err'>('ok')
const credOptBusy = ref(false)
const credOptFields = [
  { key: 'categories' as const, label: '归属（个人/公司等）' },
  { key: 'accountTypes' as const, label: '账号类型（邮箱/数据库/系统/其他等）' },
]
async function loadCredOpts() {
  try {
    credOpts.value = await apiClient.getCredOptions()
    credOptLoaded.value = true
  } catch { /* ignore */ }
}
function parseLines(s: string): string[] {
  return s.split(/[\n,，]/).map(x => x.trim()).filter(Boolean)
}
function optLines(key: keyof CredOptions): string {
  return (credOpts.value[key] || []).join('\n')
}
function setOptLines(key: keyof CredOptions, text: string) {
  credOpts.value[key] = parseLines(text)
}
async function saveCredOpts() {
  credOptBusy.value = true
  credOptMsg.value = ''
  try {
    await apiClient.saveCredOptions(credOpts.value)
    credOptMsg.value = '已保存，账号密码管理页的字段候选项已更新'
    credOptMsgType.value = 'ok'
  } catch (e: any) {
    credOptMsg.value = '保存失败：' + e.message
    credOptMsgType.value = 'err'
  } finally {
    credOptBusy.value = false
  }
}
function tabBtn(t: (typeof tabs)[number]) {
  const active = activeTab.value === t.key
  return {
    padding: '10px 18px', border: 'none', background: 'transparent', cursor: 'pointer',
    fontSize:13, display: 'inline-flex', alignItems: 'center', gap: 6,
    color: active ? '#0F6CBD' : '#616161',
    fontWeight: active ? 600 : 400,
    borderBottom: '2px solid ' + (active ? '#0F6CBD' : 'transparent'),
    marginBottom: '-1px'
  }
}
const dot = (ok: boolean) => ({ width: 7, height: 7, borderRadius: 999, background: ok ? '#0E700E' : '#BC4B00', flexShrink: 0 })
function badge(ok: boolean) {
  return {
    display: 'inline-flex', alignItems: 'center', gap: 4,
    padding: '2px 10px', borderRadius: 999, fontSize:11,
    background: ok ? '#F0FDF4' : '#FFF8F0', color: ok ? '#0E700E' : '#BC4B00',
    border: ok ? '1px solid #BBF7D0' : '1px solid #F8D8C0'
  }
}
function msgStyle(type: 'ok' | 'err') {
  return { marginTop: '14px', fontSize:12, color: type === 'ok' ? '#0E700E' : '#C50F1F' }
}
</script>

<template>
  <div style="padding:20px 24px">
    <div style="margin-bottom:16px">
      <h2 style="margin:0;font-size:18px">配置管理</h2>
      <p style="margin:6px 0 0;font-size:12px;color:#616161">JIRA 数据源、AI 周报与「与我相关」匹配规则的集中配置，保存后即时生效（无需重启）。</p>
    </div>

    <!-- Tab 页签 -->
    <div style="background:#FFFFFF;border:1px solid #E0E0E0;border-bottom:none;border-radius:8px 10px 0 0;padding:0 12px;display:flex;gap:2px">
      <button v-for="t in tabs" :key="t.key" @click="activeTab = t.key" :style="tabBtn(t)">
        {{ t.label }}
        <span :style="dot(t.ok())" :title="t.ok() ? '已配置' : '未配置'" />
      </button>
    </div>

    <div style="border:1px solid #E0E0E0;border-radius:0 10px 10px 10px;padding:22px 24px;background:#FFFFFF;min-height:420px">
      <!-- JIRA 配置 -->
      <section v-if="activeTab==='jira'">
        <div style="display:flex;align-items:center;justify-content:space-between;margin-bottom:16px">
          <h3 :style="cardTitle">JIRA 数据源</h3>
          <span :style="badge(!!config?.configured)">{{ config?.configured ? '已配置' : '未配置' }}</span>
        </div>
        <p v-if="config?.configured" :style="cardDesc">
          当前 PAT：<code style="background:#F5F5F5;padding:1px 6px;border-radius:4px">{{ config.patMasked }}</code>（密码框留空表示不修改）
        </p>
        <p v-else style="color:#BC4B00;font-size:11px;margin:0 0 12px">尚未配置 PAT，请填写并「测试连接」确认后保存。</p>

        <div style="display:flex;flex-direction:column;gap:14px;margin-top:14px">
          <label :style="field">
            JIRA 地址
            <input v-model="form.baseUrl" placeholder="https://idv-jira.tcl.com" :style="input" />
          </label>
          <label :style="field">
            PAT（Personal Access Token）
            <input v-model="form.pat" type="password" placeholder="留空保留原值" :style="input" />
          </label>
          <label :style="field">
            浏览链接前缀（可选）
            <input v-model="form.browseBaseUrl" placeholder="留空 = JIRA 地址 + /browse" :style="input" />
          </label>
        </div>

        <div style="margin-top:20px;display:flex;gap:10px">
          <button :disabled="busy" @click="test" :style="btnTest">测试连接</button>
          <button :disabled="busy" @click="save" :style="btnSave">保存</button>
        </div>
        <p v-if="msg" :style="msgStyle(msgType)">{{ msg }}</p>
      </section>

      <!-- SINE 访问统计配置 -->
      <section v-else-if="activeTab==='sine'">
        <div style="display:flex;align-items:center;justify-content:space-between;margin-bottom:16px">
          <h3 :style="cardTitle">SINE 访问统计</h3>
          <span :style="badge(sineConfigured)">{{ sineConfigured ? '已配置' : '未配置' }}</span>
        </div>
        <p :style="cardDesc">
          凭证加密存储于本地；浏览器登录 SINE 后从请求中复制 sine_prod_session_id 填入。密码/Cookie 留空表示保留原值。
        </p>
        <div style="display:flex;flex-direction:column;gap:14px;margin-top:14px;max-width:560px">
          <label :style="field">
            服务地址
            <input v-model="sineForm.baseUrl" placeholder="http://10.x.x.x:8080" :style="input" />
          </label>
          <label :style="field">
            登录接口路径
            <input v-model="sineForm.loginPath" :style="input" />
          </label>
          <label :style="field">
            登录账号
            <input v-model="sineForm.username" :style="input" />
          </label>
          <label :style="field">
            密码 <span v-if="sineMasked.password" style="color:#BDBDBD">（当前：{{ sineMasked.password }}）</span>
            <input v-model="sineForm.password" type="password" placeholder="留空保留原值" :style="input" />
          </label>
          <label :style="field">
            会话 Cookie（可选，填 sine_prod_session_id 的值；填了则优先使用，跳过登录）
            <span v-if="sineMasked.token" style="color:#BDBDBD">当前：{{ sineMasked.token }}</span>
            <input v-model="sineForm.token" type="password" placeholder="留空保留原值" :style="input" />
          </label>
        </div>
        <div style="margin-top:20px;display:flex;gap:10px">
          <button :disabled="sineBusy" @click="testSineConfig" :style="btnTest">测试连接</button>
          <button :disabled="sineBusy" @click="saveSineConfig" :style="btnSave">保存</button>
        </div>
        <p v-if="sineMsg" :style="msgStyle(sineMsgType)">{{ sineMsg }}</p>
      </section>

      <!-- SINE DB 直连统计配置 -->
      <section v-else-if="activeTab==='sinedb'">
        <div style="display:flex;align-items:center;justify-content:space-between;margin-bottom:16px">
          <h3 :style="cardTitle">SINE DB 统计</h3>
          <span :style="badge(sineDbConfigured)">{{ sineDbConfigured ? '已配置' : '未配置' }}</span>
        </div>
        <p :style="cardDesc">
          直连只读 MySQL 访问日志。凭证加密存储于本地 MongoDB，不写入 .config.yaml / .env；密码留空表示保留原值。
        </p>
        <div style="display:flex;flex-direction:column;gap:14px;margin-top:14px;max-width:560px">
          <label :style="field">
            数据库地址（host:port）
            <input v-model="sineDbForm.url" placeholder="host:port" :style="input" />
          </label>
          <label :style="field">
            只读账号
            <input v-model="sineDbForm.user" :style="input" />
          </label>
          <label :style="field">
            密码 <span v-if="sineDbMasked" style="color:#BDBDBD">（当前：{{ sineDbMasked }}）</span>
            <input v-model="sineDbForm.password" type="password" placeholder="留空保留原值" :style="input" />
          </label>
        </div>
        <div style="margin-top:20px;display:flex;gap:10px">
          <button :disabled="sineDbBusy" @click="saveSineDbConfig" :style="btnSave">保存</button>
        </div>
        <p v-if="sineDbMsg" :style="msgStyle(sineDbMsgType)">{{ sineDbMsg }}</p>
      </section>

      <!-- DeepSeek AI 配置 -->
      <section v-else-if="activeTab==='ai'">
        <div style="display:flex;align-items:center;justify-content:space-between;margin-bottom:16px">
          <h3 :style="cardTitle">DeepSeek AI</h3>
          <span :style="badge(aiConfigured)">{{ aiConfigured ? '已配置' : '未配置' }}</span>
        </div>
        <p v-if="aiConfigured" :style="cardDesc">
          当前 API Key：<code style="background:#F5F5F5;padding:1px 6px;border-radius:4px">{{ aiMasked }}</code>（密码框留空表示不修改）
        </p>
        <p v-else style="color:#BC4B00;font-size:11px;margin:0 0 12px">尚未配置 API Key，填写后可生成周报。</p>

        <div style="display:flex;flex-direction:column;gap:14px;margin-top:14px">
          <label :style="field">
            API 地址
            <input v-model="aiForm.baseUrl" placeholder="https://api.deepseek.com" :style="input" />
          </label>
          <label :style="field">
            API Key
            <input v-model="aiForm.apiKey" type="password" placeholder="sk-...（留空保留原值）" :style="input" />
          </label>
          <label :style="field">
            模型
            <span style="display:flex;gap:8px;margin-top:6px">
              <select v-model="aiForm.model" style="flex:1;min-width:0">
                <option v-if="!aiModels.length" :value="aiForm.model">{{ aiForm.model || '加载中…' }}</option>
                <option v-if="aiForm.model && aiModels.length && !aiModels.includes(aiForm.model)" :value="aiForm.model">{{ aiForm.model }}（当前）</option>
                <option v-for="m in aiModels" :key="m" :value="m">{{ m }}</option>
              </select>
              <button :disabled="modelsLoading" @click="loadModels()" style="padding:3px 10px;border:1px solid #0F6CBD;background:#FFFFFF;color:#0F6CBD;border-radius:4px;cursor:pointer;white-space:nowrap">
                {{ modelsLoading ? '获取中…' : '获取模型' }}
              </button>
            </span>
            <span v-if="aiModels.length" style="display:block;margin-top:6px;font-size:11px;color:#BDBDBD">官方可用：{{ aiModels.join('、') }}</span>
          </label>
        </div>

        <div style="margin-top:20px;display:flex;gap:10px">
          <button :disabled="aiBusy" @click="testAI" :style="btnTest">测试连接</button>
          <button :disabled="aiBusy" @click="saveAI" :style="btnSave">保存</button>
        </div>
        <p v-if="aiMsg" :style="msgStyle(aiMsgType)">{{ aiMsg }}</p>

        <div style="margin-top:20px;border-top:1px solid #E0E0E0;padding-top:16px">
          <div style="display:flex;align-items:center;gap:10px;margin-bottom:10px">
            <h4 style="margin:0;font-size:14px">账户余额</h4>
            <button :disabled="balanceBusy" @click="loadBalance" style="padding:3px 10px;border:1px solid #D1D1D1;background:#FFFFFF;border-radius:4px;cursor:pointer">刷新余额</button>
          </div>
          <div v-if="balance?.ok && balance.infos.length" style="display:flex;gap:12px;flex-wrap:wrap">
            <div v-for="(b, i) in balance.infos" :key="i" style="background:#FFFFFF;border:1px solid #E0E0E0;border-radius:8px;padding:12px 16px;min-width:180px">
              <div style="font-size:11px;color:#616161">{{ b.currency || '余额' }}</div>
              <div style="font-size:20px;font-weight:600;margin-top:4px">{{ Number(b.total_balance || 0).toFixed(2) }}</div>
              <div style="font-size:11px;color:#616161;margin-top:4px">赠送 {{ Number(b.granted_balance || 0).toFixed(2) }} · 充值 {{ Number(b.topped_up_balance || 0).toFixed(2) }}</div>
            </div>
          </div>
          <p v-else :style="{fontSize:13,color: balance?.error ? '#C50F1F' : '#616161',margin:0}">
            {{ balanceBusy ? '查询中…' : (balance?.error || '暂无余额信息') }}
          </p>
        </div>

        <div style="margin-top:20px;border-top:1px solid #E0E0E0;padding-top:16px">
          <div style="display:flex;align-items:center;gap:10px;margin-bottom:10px">
            <h4 style="margin:0;font-size:14px">调用记录与 Token 使用</h4>
            <button :disabled="logsLoading" @click="loadCallLogs" style="padding:3px 10px;border:1px solid #D1D1D1;background:#FFFFFF;border-radius:4px;cursor:pointer">刷新</button>
          </div>
          <div style="display:flex;gap:12px;flex-wrap:wrap;margin-bottom:12px">
            <div style="background:#FFFFFF;border:1px solid #E0E0E0;border-radius:8px;padding:10px 16px;min-width:130px">
              <div style="font-size:11px;color:#616161">调用次数</div>
              <div style="font-size:20px;font-weight:600;margin-top:4px">{{ logStats.count }}</div>
            </div>
            <div style="background:#FFFFFF;border:1px solid #E0E0E0;border-radius:8px;padding:10px 16px;min-width:130px">
              <div style="font-size:11px;color:#616161">Token 合计</div>
              <div style="font-size:20px;font-weight:600;margin-top:4px">{{ logStats.tokens.toLocaleString() }}</div>
            </div>
            <div style="background:#FFFFFF;border:1px solid #E0E0E0;border-radius:8px;padding:10px 16px;min-width:130px">
              <div style="font-size:11px;color:#616161">估算费用（元）</div>
              <div style="font-size:20px;font-weight:600;margin-top:4px">{{ logStats.cost.toFixed(4) }}</div>
            </div>
          </div>
          <div style="overflow-x:auto;background:#FFFFFF;border:1px solid #E0E0E0;border-radius:8px">
            <table style="width:100%;border-collapse:collapse">
              <thead style="background:#FAFAFA;color:#616161;font-size:12px">
                <tr>
                  <th style="text-align:left;padding:6px 12px;white-space:nowrap">时间</th>
                  <th style="text-align:left;padding:6px 12px;white-space:nowrap">功能</th>
                  <th style="text-align:left;padding:6px 12px;white-space:nowrap">模型</th>
                  <th style="text-align:left;padding:6px 12px;white-space:nowrap">输入 token</th>
                  <th style="text-align:left;padding:6px 12px;white-space:nowrap">输出 token</th>
                  <th style="text-align:left;padding:6px 12px;white-space:nowrap">缓存 token</th>
                  <th style="text-align:left;padding:6px 12px;white-space:nowrap">费用（元）</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="l in callLogs" :key="l.id" style="border-top:1px solid #F0F0F0">
                  <td style="padding:8px 12px;white-space:nowrap" :title="fmtTime(l.time)">{{ fmtTime(l.time) }}</td>
                  <td style="padding:8px 12px;white-space:nowrap">{{ l.feature }}</td>
                  <td style="padding:8px 12px;white-space:nowrap">{{ l.model }}</td>
                  <td style="padding:8px 12px;white-space:nowrap">{{ l.promptTokens.toLocaleString() }}</td>
                  <td style="padding:8px 12px;white-space:nowrap">{{ l.completionTokens.toLocaleString() }}</td>
                  <td style="padding:8px 12px;white-space:nowrap">{{ l.cachedTokens.toLocaleString() }}</td>
                  <td style="padding:8px 12px;white-space:nowrap">{{ l.cost.toFixed(4) }}</td>
                </tr>
                <tr v-if="!callLogs.length"><td colspan="7" style="padding:14px;text-align:center;color:#BDBDBD">{{ logsLoading ? '加载中…' : '暂无调用记录' }}</td></tr>
              </tbody>
            </table>
          </div>
          <p style="font-size:11px;color:#BDBDBD;margin:6px 0 0">费用按下方「模型单价」估算（元/百万 token），未配置的模型使用默认价，仅供参考。</p>
        </div>

        <div style="margin-top:20px;border-top:1px solid #E0E0E0;padding-top:16px">
          <div style="display:flex;align-items:center;gap:10px;margin-bottom:10px">
            <h4 style="margin:0;font-size:14px">模型单价（元 / 百万 token）</h4>
            <button @click="addPricingRow" style="padding:3px 10px;border:1px solid #D1D1D1;background:#FFFFFF;border-radius:4px;cursor:pointer">添加模型</button>
            <button @click="savePricing" style="padding:3px 10px;border:none;background:#0F6CBD;color:#FFFFFF;border-radius:4px;cursor:pointer">保存单价</button>
            <span v-if="pricingMsg" style="font-size:11px;color:#616161">{{ pricingMsg }}</span>
          </div>
          <div style="overflow-x:auto;background:#FFFFFF;border:1px solid #E0E0E0;border-radius:8px">
            <table style="width:100%;border-collapse:collapse">
              <thead style="background:#FAFAFA;color:#616161;font-size:12px">
                <tr>
                  <th style="text-align:left;padding:6px 12px">模型</th>
                  <th style="text-align:left;padding:6px 12px">输入</th>
                  <th style="text-align:left;padding:6px 12px">缓存输入</th>
                  <th style="text-align:left;padding:6px 12px">输出</th>
                  <th style="text-align:left;padding:6px 12px"></th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="(p, model) in pricing" :key="model" style="border-top:1px solid #F0F0F0">
                  <td style="padding:6px 12px"><input :value="model" @change="(e:any)=>{ const k=(e.target as HTMLInputElement).value; const next={...pricing}; const v=next[model]; delete next[model]; next[k]=v; pricing=next }" style="width:160px;padding:4px 6px;border:1px solid #D1D1D1;border-radius:4px;font-size:12px" /></td>
                  <td style="padding:6px 12px"><input v-model.number="p.input" type="number" step="0.01" min="0" style="width:80px;padding:4px 6px;border:1px solid #D1D1D1;border-radius:4px;font-size:12px" /></td>
                  <td style="padding:6px 12px"><input v-model.number="p.cachedInput" type="number" step="0.01" min="0" style="width:80px;padding:4px 6px;border:1px solid #D1D1D1;border-radius:4px;font-size:12px" /></td>
                  <td style="padding:6px 12px"><input v-model.number="p.output" type="number" step="0.01" min="0" style="width:80px;padding:4px 6px;border:1px solid #D1D1D1;border-radius:4px;font-size:12px" /></td>
                  <td style="padding:6px 12px"><button @click="removePricingRow(model)" style="border:none;background:none;color:#C50F1F;cursor:pointer;font-size:12px">删除</button></td>
                </tr>
                <tr v-if="!Object.keys(pricing).length"><td colspan="5" style="padding:14px;text-align:center;color:#BDBDBD">暂无单价配置，使用内置价表</td></tr>
              </tbody>
            </table>
          </div>
        </div>

        <div style="margin-top:20px;border-top:1px solid #E0E0E0;padding-top:16px">
          <div style="display:flex;align-items:center;gap:10px;margin-bottom:10px">
            <h4 style="margin:0;font-size:14px">AI 生成历史</h4>
            <button @click="loadAIOutputs" style="padding:3px 10px;border:1px solid #D1D1D1;background:#FFFFFF;border-radius:4px;cursor:pointer">刷新</button>
            <span style="font-size:11px;color:#BDBDBD">最近 30 条</span>
          </div>
          <div style="overflow-x:auto;background:#FFFFFF;border:1px solid #E0E0E0;border-radius:8px">
            <table style="width:100%;border-collapse:collapse">
              <thead style="background:#FAFAFA;color:#616161;font-size:12px">
                <tr>
                  <th style="text-align:left;padding:6px 12px">时间</th>
                  <th style="text-align:left;padding:6px 12px">功能</th>
                  <th style="text-align:left;padding:6px 12px">标题</th>
                  <th style="text-align:left;padding:6px 12px">预览</th>
                  <th style="text-align:left;padding:6px 12px"></th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="o in aiOutputs" :key="o.id" style="border-top:1px solid #F0F0F0">
                  <td style="padding:8px 12px;white-space:nowrap">{{ fmtTime(o.createdAt) }}</td>
                  <td style="padding:8px 12px;white-space:nowrap">{{ o.feature }}</td>
                  <td style="padding:8px 12px;white-space:nowrap">{{ o.title || '-' }}</td>
                  <td style="padding:8px 12px;max-width:400px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap" :title="o.content">{{ o.content.slice(0, 80) }}</td>
                  <td style="padding:8px 12px"><button @click="deleteAIOutput(o.id)" style="border:none;background:none;color:#C50F1F;cursor:pointer;font-size:12px">删除</button></td>
                </tr>
                <tr v-if="!aiOutputs.length"><td colspan="5" style="padding:14px;text-align:center;color:#BDBDBD">暂无生成历史</td></tr>
              </tbody>
            </table>
          </div>
        </div>
      </section>

      <!-- 与我相关 -->
      <section v-else-if="activeTab==='related'">
        <div style="display:flex;align-items:center;justify-content:space-between;margin-bottom:6px">
          <h3 :style="cardTitle">与我相关</h3>
          <span :style="badge(related.length > 0)">{{ related.length ? `${related.length} 个项目` : '未配置' }}</span>
        </div>
        <p :style="cardDesc">
          定义各项目哪些任务算「与我相关」（首页清单与数字化项目页的默认过滤）。状态 / 报告人 / 经办人任一条件命中即算相关，留空表示不启用该条件。
        </p>

        <div v-if="related.length" style="margin-top:16px;overflow-x:auto">
          <table style="width:100%;border-collapse:collapse;border:1px solid #E0E0E0;border-radius:8px;overflow:hidden;min-width:760px">
            <thead style="background:#FAFAFA;color:#616161;font-size:11px">
              <tr>
                <th style="text-align:left;padding:6px 12px;width:160px">项目 Key</th>
                <th style="text-align:left;padding:6px 12px">状态（多个用逗号分隔）</th>
                <th style="text-align:left;padding:6px 12px;width:200px">报告人（显示名）</th>
                <th style="text-align:left;padding:6px 12px;width:200px">经办人（显示名）</th>
                <th style="text-align:left;padding:6px 12px;width:70px">操作</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="(p, idx) in related" :key="idx" style="border-top:1px solid #F0F0F0">
                <td style="padding:8px 10px"><input v-model="p.project" placeholder="如 SDCDIGI" :style="input + ';margin-top:0'" /></td>
                <td style="padding:8px 10px"><input :value="statusesText(p)" @input="setStatusesText(p, ($event.target as HTMLInputElement).value)" placeholder="如：需求未就绪，待启动" :style="input + ';margin-top:0'" /></td>
                <td style="padding:8px 10px"><input v-model="p.reporter" placeholder="如：李雪波；留空不限" :style="input + ';margin-top:0'" /></td>
                <td style="padding:8px 10px"><input v-model="p.assignee" placeholder="如：李雪波；留空不限" :style="input + ';margin-top:0'" /></td>
                <td style="padding:8px 10px">
                  <button @click="removeRelatedRow(idx)" style="padding:5px 12px;border:1px solid #F1B9B9;background:#FFFFFF;color:#C50F1F;border-radius:4px;cursor:pointer;font-size:11px">删除</button>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
        <div v-else style="margin-top:16px;color:#BDBDBD;font-size:12px;background:#FAFAFA;border:1px dashed #E0E0E0;border-radius:8px;padding:16px;text-align:center">
          暂无项目，点击下方「添加项目」开始配置。
        </div>

        <div style="margin-top:14px;display:flex;gap:10px">
          <button :disabled="relatedBusy" @click="addRelatedRow" style="padding:6px 14px;border:1px dashed #D1D1D1;background:#FFFFFF;color:#616161;border-radius:4px;cursor:pointer;font-size:12px">+ 添加项目</button>
          <button :disabled="relatedBusy" @click="saveRelated" :style="btnSave">保存</button>
        </div>
        <p v-if="relatedMsg" :style="msgStyle(relatedMsgType)">{{ relatedMsg }}</p>
      </section>

      <!-- 项目排除 -->
      <section v-else-if="activeTab==='exclude'">
        <div style="display:flex;align-items:center;justify-content:space-between;margin-bottom:6px">
          <h3 :style="cardTitle">项目排除</h3>
          <span :style="badge(excluded.length > 0)">{{ excluded.length ? `已排除 ${excluded.length} 个项目` : '未排除任何项目' }}</span>
        </div>
        <p :style="cardDesc">
          被排除的项目不会出现在「我的任务」中（数字化项目/数字化需求/周计划不受影响）。从下拉选择要排除的项目，保存后即时生效。
        </p>

        <div style="margin-top:16px;max-width:520px">
          <label :style="field">选择要排除的项目（可多选搜索，共 {{ allProjectOptions.length }} 个项目）</label>
          <div style="margin-top:8px">
            <MultiSelect v-model="excludedLabels" :options="allProjectOptions" placeholder="不排除任何项目" />
          </div>
          <p v-if="excluded.length" style="margin:10px 0 0;font-size:11px;color:#616161;line-height:1.8">
            当前已排除：{{ excluded.map(projectLabel).join('、') }}
          </p>
        </div>

        <div style="margin-top:20px">
          <button :disabled="excludeBusy" @click="saveExcluded" :style="btnSave">保存</button>
        </div>
        <p v-if="excludeMsg" :style="msgStyle(excludeMsgType)">{{ excludeMsg }}</p>
      </section>

      <!-- 账号字段选项 -->
      <section v-else>
        <div style="display:flex;align-items:center;justify-content:space-between;margin-bottom:6px">
          <h3 :style="cardTitle">账号字段选项</h3>
        </div>
        <p :style="cardDesc">
          维护「账号密码管理」页各字段的候选项（每行一个）。填写后，新增/编辑账号时可从下拉快速选择，也可直接输入其他值。
        </p>
        <div style="margin-top:16px;display:grid;grid-template-columns:1fr 1fr;gap:16px;max-width:720px">
          <label v-for="f in credOptFields" :key="f.key" style="font-size:12px;color:#616161">
            {{ f.label }}
            <textarea :value="optLines(f.key)" @input="setOptLines(f.key, ($event.target as HTMLTextAreaElement).value)"
              rows="4" placeholder="每行一个" :style="{width:'100%',marginTop:6,padding:'8px 10px',border:'1px solid #D1D1D1',borderRadius:4,fontSize:12,resize:'vertical',boxSizing:'border-box'}" />
          </label>
        </div>
        <div style="margin-top:20px">
          <button :disabled="credOptBusy" @click="saveCredOpts" :style="btnSave">{{ credOptBusy ? '保存中…' : '保存' }}</button>
        </div>
        <p v-if="credOptMsg" :style="msgStyle(credOptMsgType)">{{ credOptMsg }}</p>
      </section>
    </div>
  </div>
</template>
