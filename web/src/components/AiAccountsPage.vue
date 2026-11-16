<script setup lang="ts">
import { ref, computed, onMounted } from 'vue'
import { apiClient } from '../api/client'
import type { AIAccount, AIPerson, AIOverview, AIUnlockResult, AICallLog } from '../types'

const view = ref<'accounts' | 'people' | 'logs'>('accounts')
const loading = ref(false)
const msg = ref('')
const msgType = ref<'ok' | 'err'>('ok')
const data = ref<AIOverview>({ accounts: [], people: [], links: [], usages: [] })
const accountQuery = ref('')
const quotaFilter = ref<'all' | 'ok' | 'used'>('all')
const personQuery = ref('')
const selectedPersonId = ref('')

const adminConfigured = ref(false)
const token = ref(localStorage.getItem('aiUnlockToken') || '')
const expiry = ref(Number(localStorage.getItem('aiUnlockExpiry') || 0))
const unlocked = computed(() => !!token.value && expiry.value > Date.now())
const remainMin = computed(() => unlocked.value ? Math.max(1, Math.ceil((expiry.value - Date.now()) / 60000)) : 0)

const accountDlg = ref({ open: false, id: '', account: '', tool: 'Cursor Pro', owner: '', quotaExhausted: false, note: '', password: '', sep: 0, oct: 0, est: 0 })
const personDlg = ref({ open: false, id: '', name: '', dept: '' })
const linkDlg = ref({ open: false, mode: 'account' as 'account' | 'person', id: '', name: '', query: '', selected: [] as string[], original: [] as string[] })
const adminDlg = ref({ open: false, mode: 'unlock' as 'set' | 'unlock', password: '' })
const pwdDlg = ref({ open: false, name: '', password: '' })
const personUsage = ref({ sep: 0, oct: 0, est: 0 })

const input: Record<string, string | number> = {
  width: '100%', boxSizing: 'border-box', padding: '6px 10px', border: '1px solid #D1D1D1',
  borderRadius: 4, fontSize: 13, color: '#242424', background: '#FFFFFF', outline: 'none', fontFamily: 'inherit'
}
const thStyle = { padding: '6px 12px', textAlign: 'left' as const, background: '#FAFAFA', color: '#616161', fontSize: 12, fontWeight: 600, whiteSpace: 'nowrap' as const, borderBottom: '1px solid #E0E0E0' }
const tdStyle = { padding: '8px 12px', borderTop: '1px solid #F0F0F0', whiteSpace: 'nowrap' as const, fontSize: 12, color: '#242424' }
const card = { background: '#FFFFFF', border: '1px solid #E0E0E0', borderRadius: 8 }
const overlay = { position: 'fixed' as const, inset: 0, background: 'rgba(0,0,0,.4)', display: 'flex', alignItems: 'center', justifyContent: 'center', zIndex: 50 }
const panel = { width: 'min(560px, 92vw)', maxHeight: '88vh', overflow: 'auto', background: '#FFFFFF', borderRadius: 8, boxShadow: '0 8px 16px rgba(0,0,0,.14), 0 0 2px rgba(0,0,0,.12)' }
const dlgHead = { padding: '16px 20px', borderBottom: '1px solid #E0E0E0', fontSize: 14, fontWeight: 600, color: '#242424' }
const dlgBody = { padding: '16px 20px' }
const dlgFoot = { padding: '12px 20px 16px', borderTop: '1px solid #E0E0E0', display: 'flex', justifyContent: 'flex-end', gap: 10 }
const fieldLabel = { display: 'block', fontSize: 12, color: '#616161', fontWeight: 500 }

function btn(primary = false, danger = false, small = false) {
  return {
    padding: small ? '3px 10px' : '5px 14px', fontSize: 13, borderRadius: 4, cursor: 'pointer',
    border: primary ? 'none' : danger ? '1px solid #F1B9B9' : '1px solid #D1D1D1',
    background: danger ? '#FDF3F4' : primary ? '#0F6CBD' : '#FFFFFF',
    color: danger ? '#C50F1F' : primary ? '#FFFFFF' : '#242424', fontWeight: primary ? 600 : 400
  }
}
function quotaPill(exhausted: boolean) {
  return {
    padding: '2px 10px', borderRadius: 999, fontSize: 11, fontWeight: 600, cursor: 'pointer',
    border: 'none', fontFamily: 'inherit',
    background: exhausted ? '#FDF3F4' : '#F0FDF4', color: exhausted ? '#C50F1F' : '#0E700E'
  }
}
function setMsg(text: string, type: 'ok' | 'err' = 'ok') { msg.value = text; msgType.value = type }

function usage(scope: 'account' | 'person', key: string, month: string): number {
  return data.value.usages.find(u => u.scope === scope && u.key === key && u.month === month)?.value || 0
}
function usageId(scope: 'account' | 'person', key: string, month: string): string {
  return data.value.usages.find(u => u.scope === scope && u.key === key && u.month === month)?.id || ''
}
function peopleOf(account: string): string[] {
  return data.value.links.filter(l => l.account === account).map(l => l.person)
}
function accountsOf(person: string): string[] {
  return data.value.links.filter(l => l.person === person).map(l => l.account)
}
const filteredAccounts = computed(() => data.value.accounts.filter(a =>
  `${a.account} ${a.tool} ${a.owner}`.toLowerCase().includes(accountQuery.value.toLowerCase()) &&
  (quotaFilter.value === 'all' || (quotaFilter.value === 'used') === !!a.quotaExhausted)))
const filteredPeople = computed(() => data.value.people.filter(p =>
  `${p.name} ${p.dept}`.toLowerCase().includes(personQuery.value.toLowerCase())))
const selectedPerson = computed(() => data.value.people.find(p => p.id === selectedPersonId.value) || null)

function accountDept(account: string): string {
  const first = peopleOf(account)[0]
  return first ? (data.value.people.find(p => p.name === first)?.dept || '未分配') : '未分配'
}
const accountGroups = computed(() => {
  const m = new Map<string, AIAccount[]>()
  for (const a of filteredAccounts.value) {
    const d = accountDept(a.account)
    if (!m.has(d)) m.set(d, [])
    m.get(d)!.push(a)
  }
  return Array.from(m, ([dept, items]) => ({ dept, items }))
})
const peopleGroups = computed(() => {
  const m = new Map<string, AIPerson[]>()
  for (const p of filteredPeople.value) {
    if (!m.has(p.dept)) m.set(p.dept, [])
    m.get(p.dept)!.push(p)
  }
  return Array.from(m, ([dept, items]) => ({ dept, items }))
})
const accountGroupsOpen = ref<Set<string>>(new Set())
const deptGroupsOpen = ref<Set<string>>(new Set())
const personGroupsOpen = ref<Set<string>>(new Set())
function toggleAccountGroup(dept: string) {
  const s = new Set(accountGroupsOpen.value)
  if (s.has(dept)) s.delete(dept); else s.add(dept)
  accountGroupsOpen.value = s
}
function toggleDeptGroup(dept: string) {
  const s = new Set(deptGroupsOpen.value)
  if (s.has(dept)) s.delete(dept); else s.add(dept)
  deptGroupsOpen.value = s
}
function togglePersonGroup(name: string) {
  const s = new Set(personGroupsOpen.value)
  if (s.has(name)) s.delete(name); else s.add(name)
  personGroupsOpen.value = s
}

async function load() {
  loading.value = true
  try {
    data.value = await apiClient.aiOverview()
    adminConfigured.value = (await apiClient.aiAdminStatus()).configured
    if (!accountGroupsOpen.value.size) accountGroupsOpen.value = new Set(accountGroups.value.map(g => g.dept))
    if (!deptGroupsOpen.value.size) deptGroupsOpen.value = new Set(peopleGroups.value.map(g => g.dept))
    if (!selectedPersonId.value && data.value.people.length) selectPerson(data.value.people[0])
  } catch (e: any) {
    setMsg('加载失败：' + e.message, 'err')
  } finally {
    loading.value = false
  }
}
onMounted(load)

// —— 系统 AI 调用记录 ——
const callLogs = ref<AICallLog[]>([])
const logsLoading = ref(false)
const logStats = computed(() => ({
  count: callLogs.value.length,
  tokens: callLogs.value.reduce((s, l) => s + l.totalTokens, 0),
  cost: callLogs.value.reduce((s, l) => s + l.cost, 0),
}))
async function loadLogs() {
  logsLoading.value = true
  try {
    callLogs.value = (await apiClient.aiCallLogs()).logs
  } catch (e: any) {
    setMsg('调用记录加载失败：' + e.message, 'err')
  } finally {
    logsLoading.value = false
  }
}
function openLogs() { view.value = 'logs'; loadLogs() }
function fmtTime(s: string) {
  const d = new Date(s)
  return isNaN(d.getTime()) ? s : d.toLocaleString('zh-CN', { hour12: false })
}

function selectPerson(p: AIPerson) {
  selectedPersonId.value = p.id
  personUsage.value = { sep: usage('person', p.name, '2026-09'), oct: usage('person', p.name, '2026-10'), est: usage('person', p.name, 'estimate') }
  setMsg('')
}

function saveUnlockResult(r: AIUnlockResult, message: string) {
  token.value = r.token
  expiry.value = new Date(r.expiresAt).getTime()
  localStorage.setItem('aiUnlockToken', token.value)
  localStorage.setItem('aiUnlockExpiry', String(expiry.value))
  adminConfigured.value = true
  adminDlg.value.open = false
  setMsg(message)
}
async function submitAdmin() {
  try {
    const d = adminDlg.value
    const r = d.mode === 'set'
      ? await apiClient.aiSetAdminPassword(d.password)
      : await apiClient.aiUnlock(d.password)
    saveUnlockResult(r, d.mode === 'set' ? '管理密码已设置，已解锁 10 分钟' : '已解锁，10 分钟内无需再次输入')
  } catch (e: any) {
    setMsg(e.message, 'err')
  }
}
function openAdmin(mode: 'set' | 'unlock') {
  adminDlg.value = { open: true, mode, password: '' }
  setMsg('')
}
function lock() {
  token.value = ''
  expiry.value = 0
  localStorage.removeItem('aiUnlockToken')
  localStorage.removeItem('aiUnlockExpiry')
  setMsg('已锁定')
}

function openAccount(a?: AIAccount) {
  const name = a?.account || ''
  accountDlg.value = {
    open: true, id: a?.id || '', account: name, tool: a?.tool || 'Cursor Pro', owner: a?.owner || '',
    quotaExhausted: !!a?.quotaExhausted, note: a?.note || '', password: '',
    sep: usage('account', name, '2026-09'), oct: usage('account', name, '2026-10'), est: usage('account', name, 'estimate')
  }
  setMsg('')
}
async function saveAccount() {
  const d = accountDlg.value
  if (!d.account.trim()) { setMsg('请填写账号', 'err'); return }
  try {
    const r = await apiClient.aiSaveAccount(d.id, { account: d.account.trim(), tool: d.tool, owner: d.owner, quotaExhausted: d.quotaExhausted, password: d.password, note: d.note })
    for (const [month, value] of [['2026-09', d.sep], ['2026-10', d.oct], ['estimate', d.est]] as const) {
      await apiClient.aiSaveUsage('account', r.account, month, Number(value) || 0)
    }
    d.open = false
    setMsg(d.id ? '账号已保存' : '账号已新增')
    await load()
  } catch (e: any) { setMsg('保存失败：' + e.message, 'err') }
}
async function toggleQuota(a: AIAccount) {
  try {
    await apiClient.aiSaveAccount(a.id, {
      account: a.account, tool: a.tool, owner: a.owner, quotaExhausted: !a.quotaExhausted,
      password: '', note: a.note
    })
    setMsg(a.quotaExhausted ? '已标记为未用完' : '已标记为额度用完')
    await load()
  } catch (e: any) { setMsg('更新失败：' + e.message, 'err') }
}
async function removeAccount(a: AIAccount) {
  if (!window.confirm(`确定删除账号 ${a.account}？其使用者关系和用量也会删除。`)) return
  try { await apiClient.aiDeleteAccount(a.id); setMsg('账号已删除'); await load() }
  catch (e: any) { setMsg('删除失败：' + e.message, 'err') }
}

async function showPassword(a: AIAccount) {
  if (!unlocked.value) { openAdmin('unlock'); setMsg('请先输入管理密码解锁', 'err'); return }
  try {
    const r = await apiClient.aiDecryptPassword(a.id, token.value)
    pwdDlg.value = { open: true, name: a.account, password: r.password }
  } catch (e: any) { setMsg(e.message, 'err') }
}
function copyPassword() {
  navigator.clipboard.writeText(pwdDlg.value.password)
  setMsg('已复制密码')
}

function openPerson(p?: AIPerson) {
  personDlg.value = { open: true, id: p?.id || '', name: p?.name || '', dept: p?.dept || '' }
  setMsg('')
}
async function savePerson() {
  const d = personDlg.value
  if (!d.name.trim()) { setMsg('请填写姓名', 'err'); return }
  try {
    const r = await apiClient.aiSavePerson(d.id, { name: d.name.trim(), dept: d.dept })
    d.open = false
    await load()
    if (!d.id) selectPerson(r)
    setMsg(d.id ? '人员已保存' : '人员已新增')
  } catch (e: any) { setMsg('保存失败：' + e.message, 'err') }
}
async function removePerson(p: AIPerson) {
  if (!window.confirm(`确定删除人员 ${p.name}？其账号关系和用量也会删除。`)) return
  try {
    await apiClient.aiDeletePerson(p.id)
    selectedPersonId.value = ''
    setMsg('人员已删除')
    await load()
  } catch (e: any) { setMsg('删除失败：' + e.message, 'err') }
}
async function savePersonUsage() {
  const p = selectedPerson.value
  if (!p) return
  try {
    for (const [month, value] of [['2026-09', personUsage.value.sep], ['2026-10', personUsage.value.oct], ['estimate', personUsage.value.est]] as const) {
      await apiClient.aiSaveUsage('person', p.name, month, Number(value) || 0)
    }
    setMsg('用量已保存')
    await load()
  } catch (e: any) { setMsg('保存失败：' + e.message, 'err') }
}

function openLinks(mode: 'account' | 'person', item: AIAccount | AIPerson) {
  const selected = mode === 'account' ? peopleOf((item as AIAccount).account) : accountsOf((item as AIPerson).name)
  linkDlg.value = { open: true, mode, id: item.id, name: mode === 'account' ? (item as AIAccount).account : (item as AIPerson).name, query: '', selected: [...selected], original: [...selected] }
  setMsg('')
}
const linkCandidates = computed(() => {
  const q = linkDlg.value.query.toLowerCase()
  const list = linkDlg.value.mode === 'account'
    ? data.value.people.map(p => p.name)
    : data.value.accounts.map(a => a.account)
  return list.filter(x => x.toLowerCase().includes(q))
})
function toggleCandidate(name: string) {
  const s = linkDlg.value.selected
  const i = s.indexOf(name)
  if (i >= 0) s.splice(i, 1)
  else s.push(name)
}
async function saveLinks() {
  const d = linkDlg.value
  try {
    for (const x of d.selected.filter(x => !d.original.includes(x))) {
      await apiClient.aiAddLink(d.mode === 'account' ? x : d.name, d.mode === 'account' ? d.name : x)
    }
    for (const x of d.original.filter(x => !d.selected.includes(x))) {
      const l = data.value.links.find(l => d.mode === 'account'
        ? l.account === d.name && l.person === x
        : l.person === d.name && l.account === x)
      if (l) await apiClient.aiDeleteLink(l.id)
    }
    d.open = false
    setMsg('使用关系已更新')
    await load()
  } catch (e: any) { setMsg('保存失败：' + e.message, 'err') }
}
</script>

<template>
  <div style="padding:20px 24px">
    <div style="display:flex;align-items:center;gap:14px;margin-bottom:18px">
      <h2 style="margin:0;font-size:18px;font-weight:600;color:#242424">AI 账号管理</h2>
      <span style="padding:5px 12px;border-radius:999px;background:#EBF3FC;color:#0F6CBD;font-size:12px;font-weight:500">{{ data.accounts.length }} 账号 · {{ data.people.length }} 人 · {{ data.links.length }} 关系</span>
      <div style="margin-left:auto;display:flex;align-items:center;gap:10px">
        <span v-if="unlocked" style="padding:5px 12px;border-radius:999px;background:#F0FDF4;color:#0E700E;font-size:12px;font-weight:600">已解锁 · {{ remainMin }} 分钟</span>
        <span v-else-if="adminConfigured" style="padding:5px 12px;border-radius:999px;background:#FFF8F0;color:#BC4B00;font-size:12px;font-weight:600">未解锁</span>
        <span v-else style="padding:5px 12px;border-radius:999px;background:#F5F5F5;color:#616161;font-size:12px">未设置管理密码</span>
        <button v-if="!adminConfigured" :style="btn(false, false, true)" @click="openAdmin('set')">设置管理密码</button>
        <button v-else-if="!unlocked" :style="btn(true, false, true)" @click="openAdmin('unlock')">输入管理密码</button>
        <button v-else :style="btn(false, false, true)" @click="lock">锁定</button>
      </div>
    </div>
    <div v-if="msg" :style="{padding:'10px 14px',borderRadius:8,marginBottom:16,fontSize:13,background:msgType==='err'?'#FDF3F4':'#F0FDF4',color:msgType==='err'?'#C50F1F':'#0E700E',border:'1px solid '+(msgType==='err'?'#F1B9B9':'#BBF7D0')}">{{ msg }}</div>

    <div style="display:flex;gap:2px;border-bottom:1px solid #E0E0E0;margin-bottom:18px">
      <button :style="{padding:'8px 16px',border:'none',borderBottom:view==='accounts'?'2px solid #0F6CBD':'2px solid transparent',background:'transparent',color:view==='accounts'?'#0F6CBD':'#616161',fontWeight:view==='accounts'?600:400,marginBottom:-1}" @click="view='accounts'">账号管理</button>
      <button :style="{padding:'8px 16px',border:'none',borderBottom:view==='people'?'2px solid #0F6CBD':'2px solid transparent',background:'transparent',color:view==='people'?'#0F6CBD':'#616161',fontWeight:view==='people'?600:400,marginBottom:-1}" @click="view='people'">按人查看</button>
      <button :style="{padding:'8px 16px',border:'none',borderBottom:view==='logs'?'2px solid #0F6CBD':'2px solid transparent',background:'transparent',color:view==='logs'?'#0F6CBD':'#616161',fontWeight:view==='logs'?600:400,marginBottom:-1}" @click="openLogs">调用记录</button>
    </div>

    <div v-if="view === 'logs'">
      <div style="display:flex;gap:12px;flex-wrap:wrap;margin-bottom:16px">
        <div :style="{...card,padding:'14px 16px',minWidth:150}">
          <div style="font-size:11px;color:#616161">调用次数</div>
          <div style="font-size:20px;font-weight:600;margin-top:4px">{{ logStats.count }}</div>
        </div>
        <div :style="{...card,padding:'14px 16px',minWidth:150}">
          <div style="font-size:11px;color:#616161">Token 合计</div>
          <div style="font-size:20px;font-weight:600;margin-top:4px">{{ logStats.tokens.toLocaleString() }}</div>
        </div>
        <div :style="{...card,padding:'14px 16px',minWidth:150}">
          <div style="font-size:11px;color:#616161">估算费用（元）</div>
          <div style="font-size:20px;font-weight:600;margin-top:4px">{{ logStats.cost.toFixed(4) }}</div>
        </div>
        <button :style="btn(false,false,true)" @click="loadLogs" :disabled="logsLoading">{{ logsLoading ? '加载中…' : '刷新' }}</button>
      </div>
      <div :style="{...card,overflow:'hidden'}">
        <table style="width:100%;border-collapse:collapse">
          <thead><tr>
            <th :style="thStyle">时间</th><th :style="thStyle">功能</th><th :style="thStyle">模型</th>
            <th :style="thStyle">输入 token</th><th :style="thStyle">输出 token</th><th :style="thStyle">缓存 token</th><th :style="thStyle">费用（元）</th>
          </tr></thead>
          <tbody>
            <tr v-for="l in callLogs" :key="l.id">
              <td :style="tdStyle" :title="fmtTime(l.time)">{{ fmtTime(l.time) }}</td>
              <td :style="tdStyle">{{ l.feature }}</td>
              <td :style="tdStyle">{{ l.model }}</td>
              <td :style="tdStyle">{{ l.promptTokens.toLocaleString() }}</td>
              <td :style="tdStyle">{{ l.completionTokens.toLocaleString() }}</td>
              <td :style="tdStyle">{{ l.cachedTokens.toLocaleString() }}</td>
              <td :style="tdStyle">{{ l.cost.toFixed(4) }}</td>
            </tr>
            <tr v-if="!callLogs.length"><td :style="tdStyle" colspan="7" style="text-align:center;color:#BDBDBD">{{ logsLoading ? '加载中…' : '暂无调用记录' }}</td></tr>
          </tbody>
        </table>
      </div>
      <p style="font-size:11px;color:#BDBDBD;margin-top:8px">费用按内置模型单价估算（元/百万 token），仅供参考。</p>
    </div>

    <div v-if="view === 'accounts'">
      <div :style="{...card,display:'flex',gap:12,alignItems:'center',padding:'14px 16px',marginBottom:16}">
        <input v-model="accountQuery" placeholder="搜索账号 / 工具 / 负责人" :style="{ ...input, width: 280 }" />
        <select v-model="quotaFilter" :style="{ ...input, width: 150 }">
          <option value="all">全部额度状态</option>
          <option value="ok">额度未用完</option>
          <option value="used">额度已用完</option>
        </select>
        <button :style="btn(true)" @click="openAccount()">新增账号</button>
        <span v-if="loading" style="color:#616161;font-size:12px">加载中…</span>
      </div>
      <div :style="{...card,overflow:'hidden'}">
        <table style="width:100%;border-collapse:collapse;min-width:1120px">
          <thead><tr>
            <th :style="thStyle">账号</th><th :style="thStyle">工具 / 套餐</th><th :style="thStyle">负责人</th>
            <th :style="thStyle">额度状态</th>
            <th :style="thStyle">使用者</th><th :style="{...thStyle,textAlign:'right'}">九月(亿)</th>
            <th :style="{...thStyle,textAlign:'right'}">十月(亿)</th><th :style="{...thStyle,textAlign:'right'}">预计每月</th>
            <th :style="thStyle">密码</th><th :style="thStyle">操作</th>
          </tr></thead>
          <tbody>
            <template v-for="g in accountGroups" :key="g.dept">
              <tr>
                <td colspan="10" :style="{...tdStyle,background:'#EBF3FC',borderLeft:'3px solid #0F6CBD',fontWeight:600,fontSize:13,color:'#0C3B5E',cursor:'pointer',paddingLeft:12}" @click="toggleAccountGroup(g.dept)">
                  {{ g.dept }}
                  <span style="display:inline-flex;align-items:center;justify-content:center;width:18px;height:18px;margin-left:8px;border-radius:4px;background:#EBF3FC;color:#0F6CBD;font-size:11px;font-weight:600">{{ accountGroupsOpen.has(g.dept) ? '▾' : '▸' }}</span>
                  <span style="color:#616161;font-weight:400;margin-left:10px;font-size:12px">{{ g.items.length }} 个账号</span>
                </td>
              </tr>
              <tr v-for="a in g.items" v-show="accountGroupsOpen.has(g.dept)" :key="a.id">
                <td :style="{...tdStyle,paddingLeft:28,fontWeight:500}">{{ a.account }}</td>
                <td :style="tdStyle">{{ a.tool }}</td>
                <td :style="tdStyle">{{ a.owner || '—' }}</td>
                <td :style="tdStyle">
                  <button :style="quotaPill(a.quotaExhausted)" @click="toggleQuota(a)">{{ a.quotaExhausted ? '已用完' : '未用完' }}</button>
                </td>
                <td :style="tdStyle">
                  <button :style="btn(false,false,true)" @click="openLinks('account', a)">{{ peopleOf(a.account).length }} 人</button>
                </td>
                <td :style="{...tdStyle,textAlign:'right'}">{{ usage('account', a.account, '2026-09') }}</td>
                <td :style="{...tdStyle,textAlign:'right'}">{{ usage('account', a.account, '2026-10') }}</td>
                <td :style="{...tdStyle,textAlign:'right'}">{{ usage('account', a.account, 'estimate') }}</td>
                <td :style="tdStyle">
                  <button :style="btn(false,false,true)" :disabled="!a.passwordSet" @click="showPassword(a)">{{ a.passwordSet ? '查看' : '未设置' }}</button>
                </td>
                <td :style="tdStyle">
                  <button :style="btn(false,false,true)" @click="openAccount(a)">编辑</button>
                  <button :style="btn(false,true,true)" style="margin-left:6px" @click="removeAccount(a)">删除</button>
                </td>
              </tr>
            </template>
          </tbody>
        </table>
      </div>
    </div>

    <div v-else style="display:flex;gap:18px;align-items:flex-start">
      <div :style="{...card,width:320,padding:12,flexShrink:0}">
        <div style="display:flex;gap:8px;margin-bottom:12px">
          <input v-model="personQuery" placeholder="搜索姓名 / 所室" :style="input" />
          <button :style="{...btn(true,false,true),whiteSpace:'nowrap',flexShrink:0}" @click="openPerson()">＋ 新增</button>
        </div>
        <template v-for="g in peopleGroups" :key="g.dept">
          <div @click="toggleDeptGroup(g.dept)"
            :style="{padding:'9px 10px',cursor:'pointer',borderRadius:4,fontWeight:600,fontSize:13,color:'#0C3B5E',background:'#EBF3FC',borderLeft:'3px solid #0F6CBD',marginBottom:4}">
            {{ g.dept }}
            <span style="display:inline-flex;align-items:center;justify-content:center;width:18px;height:18px;margin-left:8px;border-radius:4px;background:#EBF3FC;color:#0F6CBD;font-size:11px">{{ deptGroupsOpen.has(g.dept) ? '▾' : '▸' }}</span>
            <span style="color:#616161;font-weight:400;font-size:12px;margin-left:6px">{{ g.items.length }}</span>
          </div>
          <template v-if="deptGroupsOpen.has(g.dept)">
            <div v-for="p in g.items" :key="p.id">
              <div @click="selectPerson(p)"
                :style="{padding:'8px 10px 8px 24px',cursor:'pointer',borderRadius:4,fontSize:13,color:'#242424',background:p.id===selectedPersonId?'#EBF3FC':'transparent',borderLeft:p.id===selectedPersonId?'3px solid #0F6CBD':'3px solid transparent',whiteSpace:'nowrap',overflow:'hidden',textOverflow:'ellipsis'}">
                {{ p.name }}
                <span @click.stop="togglePersonGroup(p.name)" style="display:inline-flex;align-items:center;justify-content:center;width:16px;height:16px;margin-left:6px;border-radius:4px;background:#F5F5F5;color:#616161;font-size:10px;cursor:pointer">{{ personGroupsOpen.has(p.name) ? '▾' : '▸' }}</span>
              </div>
              <div v-if="personGroupsOpen.has(p.name)" style="padding:2px 0 6px 38px">
                <div v-for="acc in accountsOf(p.name)" :key="acc"
                  style="font-size:12px;color:#616161;padding:3px 0;white-space:nowrap;overflow:hidden;text-overflow:ellipsis">· {{ acc }}</div>
                <div v-if="!accountsOf(p.name).length" style="font-size:12px;color:#BDBDBD;padding:3px 0">无账号</div>
              </div>
            </div>
          </template>
        </template>
        <div v-if="!peopleGroups.length" style="padding:12px;color:#BDBDBD;font-size:12px">无匹配人员</div>
      </div>
      <div v-if="selectedPerson" :style="{...card,flex:1,padding:24,minWidth:0}">
        <div :style="{display:'flex',alignItems:'center',gap:12,marginBottom:20,paddingBottom:14,borderBottom:'1px solid #F0F0F0'}">
          <h3 style="margin:0;font-size:14px;font-weight:600;color:#0F6CBD">{{ selectedPerson.name }}</h3>
          <span style="padding:4px 10px;border-radius:999px;background:#F5F5F5;color:#616161;font-size:12px">{{ selectedPerson.dept }}</span>
          <button :style="btn(false,false,true)" style="margin-left:auto" @click="openPerson(selectedPerson)">编辑</button>
          <button :style="btn(false,true,true)" @click="removePerson(selectedPerson)">删除</button>
        </div>
        <h4 style="font-size:13px;font-weight:600;color:#242424;margin:0 0 10px">使用的账号（{{ accountsOf(selectedPerson.name).length }}）</h4>
        <div style="display:flex;flex-wrap:wrap;gap:8px;margin-bottom:24px">
          <span v-for="acc in accountsOf(selectedPerson.name)" :key="acc"
            style="padding:6px 12px;background:#EBF3FC;border:1px solid #E0E0E0;border-radius:999px;font-size:12px;color:#0F6CBD;font-weight:500">{{ acc }}</span>
          <button :style="btn(false,false,true)" @click="openLinks('person', selectedPerson)">＋ 添加 / 移除</button>
        </div>
        <h4 style="font-size:13px;font-weight:600;color:#242424;margin:0 0 12px">Token 用量（亿 token）</h4>
        <div style="display:flex;gap:14px;align-items:flex-end;flex-wrap:wrap">
          <label :style="{...fieldLabel,width:130}">九月<input v-model.number="personUsage.sep" type="number" step="0.01" :style="{...input,marginTop:7}" /></label>
          <label :style="{...fieldLabel,width:130}">十月<input v-model.number="personUsage.oct" type="number" step="0.01" :style="{...input,marginTop:7}" /></label>
          <label :style="{...fieldLabel,width:130}">预计每月<input v-model.number="personUsage.est" type="number" step="0.01" :style="{...input,marginTop:7}" /></label>
          <button :style="btn(true)" @click="savePersonUsage">保存用量</button>
        </div>
      </div>
      <div v-else :style="{...card,flex:1,padding:40,textAlign:'center',color:'#BDBDBD',fontSize:13}">请选择左侧人员</div>
    </div>

    <div v-if="accountDlg.open" :style="overlay" @click.self="accountDlg.open = false">
      <div :style="panel">
        <div :style="dlgHead">{{ accountDlg.id ? '编辑账号' : '新增账号' }}</div>
        <div :style="dlgBody">
          <div style="display:grid;grid-template-columns:1fr 1fr;gap:18px 20px">
            <label :style="fieldLabel">账号<input v-model="accountDlg.account" :disabled="!!accountDlg.id" :style="{...input,marginTop:7}" /></label>
            <label :style="fieldLabel">工具 / 套餐<select v-model="accountDlg.tool" :style="{...input,marginTop:7}">
              <option>Cursor Pro</option><option>Cursor Pro+</option><option>Cursor Ultra</option><option>ChatGPT Plus</option>
            </select></label>
            <label :style="fieldLabel">负责人（账号管理员）<input v-model="accountDlg.owner" :style="{...input,marginTop:7}" placeholder="填写姓名" /></label>
            <div :style="{display:'flex',alignItems:'center',gap:9,paddingTop:20}">
              <input type="checkbox" v-model="accountDlg.quotaExhausted" style="width:16px;height:16px;accentColor:#0F6CBD" />
              <span :style="fieldLabel">额度已用完</span>
            </div>
            <label :style="fieldLabel">密码（留空表示不修改）<input v-model="accountDlg.password" type="password" :style="{...input,marginTop:7}" /></label>
            <label :style="fieldLabel">备注<input v-model="accountDlg.note" :style="{...input,marginTop:7}" placeholder="可选" /></label>
            <label :style="fieldLabel">九月用量（亿）<input v-model.number="accountDlg.sep" type="number" step="0.01" :style="{...input,marginTop:7}" /></label>
            <label :style="fieldLabel">十月用量（亿）<input v-model.number="accountDlg.oct" type="number" step="0.01" :style="{...input,marginTop:7}" /></label>
            <label :style="fieldLabel">预计每月（亿）<input v-model.number="accountDlg.est" type="number" step="0.01" :style="{...input,marginTop:7}" /></label>
          </div>
        </div>
        <div :style="dlgFoot">
          <button :style="btn()" @click="accountDlg.open = false">取消</button>
          <button :style="btn(true)" @click="saveAccount">保存</button>
        </div>
      </div>
    </div>

    <div v-if="personDlg.open" :style="overlay" @click.self="personDlg.open = false">
      <div :style="{...panel,width:440}">
        <div :style="dlgHead">{{ personDlg.id ? '编辑人员' : '新增人员' }}</div>
        <div :style="{...dlgBody,display:'grid',gap:16}">
          <label :style="fieldLabel">姓名<input v-model="personDlg.name" :disabled="!!personDlg.id" :style="{...input,marginTop:7}" /></label>
          <label :style="fieldLabel">所室<input v-model="personDlg.dept" :style="{...input,marginTop:7}" /></label>
        </div>
        <div :style="dlgFoot">
          <button :style="btn()" @click="personDlg.open = false">取消</button>
          <button :style="btn(true)" @click="savePerson">保存</button>
        </div>
      </div>
    </div>

    <div v-if="linkDlg.open" :style="overlay" @click.self="linkDlg.open = false">
      <div :style="{...panel,width:500}">
        <div :style="dlgHead">{{ linkDlg.mode === 'account' ? '管理使用者' : '管理使用账号' }}</div>
        <div :style="dlgBody">
          <div style="font-size:12px;color:#616161;margin-bottom:12px">{{ linkDlg.name }}</div>
          <input v-model="linkDlg.query" placeholder="搜索人员 / 账号" :style="{...input,marginBottom:10}" />
          <div style="max-height:320px;overflow:auto;border:1px solid #E0E0E0;border-radius:8px;padding:8px">
            <label v-for="name in linkCandidates" :key="name" style="display:flex;align-items:center;gap:10px;padding:8px 10px;font-size:13px;cursor:pointer;border-radius:4px">
              <input type="checkbox" :checked="linkDlg.selected.includes(name)" @change="toggleCandidate(name)" style="width:15px;height:15px;accentColor:#0F6CBD" />{{ name }}
            </label>
            <div v-if="!linkCandidates.length" style="padding:12px;color:#BDBDBD;font-size:12px">无匹配项</div>
          </div>
        </div>
        <div :style="dlgFoot">
          <button :style="btn()" @click="linkDlg.open = false">取消</button>
          <button :style="btn(true)" @click="saveLinks">保存（已选 {{ linkDlg.selected.length }}）</button>
        </div>
      </div>
    </div>

    <div v-if="adminDlg.open" :style="overlay" @click.self="adminDlg.open = false">
      <div :style="{...panel,width:460}">
        <div :style="dlgHead">{{ adminDlg.mode === 'set' ? '设置管理密码' : '输入管理密码解锁' }}</div>
        <div :style="dlgBody">
          <p style="font-size:13px;color:#616161;line-height:1.8;margin:0 0 16px">
            管理密码用于查看账号明文密码；验证通过后 10 分钟内无需再次输入。账号密码在数据库中始终以 AES 加密存储。
          </p>
          <input v-model="adminDlg.password" type="password" placeholder="管理密码" :style="input" @keyup.enter="submitAdmin" />
        </div>
        <div :style="dlgFoot">
          <button :style="btn()" @click="adminDlg.open = false">取消</button>
          <button :style="btn(true)" @click="submitAdmin">{{ adminDlg.mode === 'set' ? '设置并解锁' : '解锁' }}</button>
        </div>
      </div>
    </div>

    <div v-if="pwdDlg.open" :style="overlay" @click.self="pwdDlg.open = false">
      <div :style="{...panel,width:460}">
        <div :style="dlgHead">账号密码</div>
        <div :style="dlgBody">
          <div style="font-size:12px;color:#616161;margin-bottom:12px">{{ pwdDlg.name }}</div>
          <input v-model="pwdDlg.password" readonly :style="{...input,fontSize:13,fontWeight:600,letterSpacing:'0.5px'}" />
        </div>
        <div :style="dlgFoot">
          <button :style="btn()" @click="copyPassword">复制</button>
          <button :style="btn(true)" @click="pwdDlg.open = false">关闭</button>
        </div>
      </div>
    </div>
  </div>
</template>
