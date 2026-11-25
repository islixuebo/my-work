<script setup lang="ts">
import { ref, computed, onMounted } from 'vue'
import { apiClient } from '../api/client'
import type { Credential, CredOptions, AIUnlockResult } from '../types'

const items = ref<Credential[]>([])
const options = ref<CredOptions>({ categories: [], accountTypes: [] })
const loading = ref(false)
const error = ref('')
const query = ref('')
const filterCategory = ref('')
const filterAccountType = ref('')

// 与管理密码解锁共享同一 token（与 AI账号管理一致）
const token = ref(localStorage.getItem('aiUnlockToken') || '')
const expiry = ref(Number(localStorage.getItem('aiUnlockExpiry') || 0))
const unlocked = computed(() => !!token.value && expiry.value > Date.now())
const remainMin = computed(() => unlocked.value ? Math.max(1, Math.ceil((expiry.value - Date.now()) / 60000)) : 0)

const filtered = computed(() => items.value.filter(c =>
  (!filterCategory.value || c.category === filterCategory.value) &&
  (!filterAccountType.value || c.accountType === filterAccountType.value) &&
  `${c.username} ${c.account} ${c.note}`.toLowerCase().includes(query.value.toLowerCase())
))

function mergeOpts(configured: string[], fromData: string[]): string[] {
  return [...new Set([...configured, ...fromData.filter(Boolean)])]
}
const categoryOptions = computed(() => mergeOpts(options.value.categories || [], items.value.map(c => c.category)))
const accountTypeOptions = computed(() => mergeOpts(options.value.accountTypes || [], items.value.map(c => c.accountType)))
const accountHistory = computed(() => [...new Set(items.value.map(c => c.account).filter(Boolean))])

async function load() {
  loading.value = true
  error.value = ''
  try {
    try { options.value = await apiClient.getCredOptions() } catch { /* ignore */ }
    items.value = await apiClient.listCredentials()
  } catch (e: any) {
    error.value = e.message
  } finally {
    loading.value = false
  }
}
onMounted(load)

// —— 弹窗 ——
const dlg = ref({
  open: false, id: '', username: '', password: '', secret: '',
  category: '', accountType: '', account: '', note: ''
})
const dlgBusy = ref(false)
const dlgMsg = ref('')
function openCreate() {
  dlg.value = { open: true, id: '', username: '', password: '', secret: '', category: '', accountType: '', account: '', note: '' }
  dlgMsg.value = ''
}
function openEdit(c: Credential) {
  // 密码/加密区不回填原文（密文不可逆展示，留空表示不修改）
  dlg.value = {
    open: true, id: c.id, username: c.username, password: '', secret: '',
    category: c.category, accountType: c.accountType, account: c.account, note: c.note
  }
  dlgMsg.value = ''
}
async function submit() {
  const d = dlg.value
  if (!d.username.trim()) { dlgMsg.value = '用户名不能为空'; return }
  dlgBusy.value = true
  dlgMsg.value = ''
  const body = {
    username: d.username.trim(), password: d.password, secret: d.secret,
    category: d.category, accountType: d.accountType, account: d.account, note: d.note
  }
  try {
    if (d.id) await apiClient.updateCredential(d.id, body)
    else await apiClient.createCredential(body)
    dlg.value.open = false
    await load()
  } catch (e: any) {
    dlgMsg.value = e.message
  } finally {
    dlgBusy.value = false
  }
}
async function remove(c: Credential) {
  if (!window.confirm(`确认删除「${c.username}」及其全部附件？`)) return
  try { await apiClient.deleteCredential(c.id); await load() } catch (e: any) { error.value = e.message }
}

// —— 解锁 ——
const adminDlg = ref({ open: false, mode: 'unlock' as 'set' | 'unlock', password: '' })
const adminBusy = ref(false)
const adminMsg = ref('')
function openAdmin(mode: 'set' | 'unlock') { adminDlg.value = { open: true, mode, password: '' }; adminMsg.value = '' }
async function submitAdmin() {
  adminBusy.value = true
  adminMsg.value = ''
  try {
    const r: AIUnlockResult = adminDlg.value.mode === 'set'
      ? await apiClient.aiSetAdminPassword(adminDlg.value.password)
      : await apiClient.aiUnlock(adminDlg.value.password)
    token.value = r.token
    expiry.value = new Date(r.expiresAt).getTime()
    localStorage.setItem('aiUnlockToken', token.value)
    localStorage.setItem('aiUnlockExpiry', String(expiry.value))
    adminDlg.value.open = false
  } catch (e: any) {
    adminMsg.value = e.message
  } finally {
    adminBusy.value = false
  }
}
function lock() {
  token.value = ''
  expiry.value = 0
  localStorage.removeItem('aiUnlockToken')
  localStorage.removeItem('aiUnlockExpiry')
}

// —— 查看明文（密码 + 加密区） ——
const viewDlg = ref({ open: false, username: '', password: '', secret: '' })
const viewBusy = ref(false)
const viewMsg = ref('')
async function reveal(c: Credential) {
  if (!unlocked.value) { openAdmin('unlock'); return }
  viewDlg.value = { open: true, username: c.username, password: '', secret: '' }
  viewMsg.value = ''
  viewBusy.value = true
  try {
    const r = await apiClient.decryptCredential(c.id, token.value)
    viewDlg.value.password = r.password
    viewDlg.value.secret = r.secret
  } catch (e: any) {
    viewMsg.value = e.message
  } finally {
    viewBusy.value = false
  }
}

// —— 附件 ——
async function onFileChange(c: Credential, e: Event) {
  const input = e.target as HTMLInputElement
  const file = input.files?.[0]
  if (!file) return
  try {
    await apiClient.uploadCredAttachment(c.id, file)
    await load()
  } catch (err: any) {
    error.value = '上传失败：' + err.message
  } finally {
    input.value = ''
  }
}
async function removeAttachment(c: Credential, aid: string) {
  if (!window.confirm('确认删除该附件？')) return
  try { await apiClient.deleteCredAttachment(c.id, aid); await load() } catch (e: any) { error.value = e.message }
}
async function download(c: Credential, aid: string, name: string) {
  try { await apiClient.downloadCredAttachment(c.id, aid, name) } catch (e: any) { error.value = '下载失败：' + e.message }
}

const inputStyle = 'width:100%;box-sizing:border-box;padding:7px 9px;border:1px solid #D1D1D1;border-radius:4px;font-size:12px'
</script>

<template>
  <div style="padding:20px 24px">
    <div v-if="error" style="background:#FDF3F4;color:#C50F1F;border:1px solid #F1B9B9;padding:10px 14px;border-radius:8px;margin-bottom:16px">{{ error }}</div>

    <div style="display:flex;align-items:center;gap:10px;flex-wrap:wrap;margin-bottom:16px">
      <h2 style="margin:0;font-size:18px">账号密码管理</h2>
      <span style="color:#616161;font-size:13px">共 {{ items.length }} 条 · 密码与加密区均以 AES 加密存储</span>
      <button @click="openCreate" style="margin-left:auto;padding:5px 14px;border:none;background:#0F6CBD;color:#FFFFFF;border-radius:4px;cursor:pointer">新增账号</button>
      <button v-if="!unlocked" @click="openAdmin('unlock')" style="padding:5px 14px;border:1px solid #6264A7;background:#FFFFFF;color:#6264A7;border-radius:4px;cursor:pointer">管理密码解锁</button>
      <template v-else>
        <span style="font-size:12px;color:#0E700E">已解锁（剩余 {{ remainMin }} 分钟）</span>
        <button @click="lock" style="padding:5px 12px;border:1px solid #D1D1D1;background:#FFFFFF;color:#616161;border-radius:4px;cursor:pointer">锁定</button>
      </template>
    </div>

    <div style="display:flex;gap:10px;flex-wrap:wrap;align-items:center;margin-bottom:14px;background:#FFFFFF;border:1px solid #E0E0E0;border-radius:8px;padding:10px 14px">
      <select v-model="filterCategory" :style="{padding:'6px 10px',border:'1px solid #D1D1D1',borderRadius:4,fontSize:12}">
        <option value="">全部归属</option>
        <option v-for="c in categoryOptions" :key="c" :value="c">{{ c }}</option>
      </select>
      <select v-model="filterAccountType" :style="{padding:'6px 10px',border:'1px solid #D1D1D1',borderRadius:4,fontSize:12}">
        <option value="">全部类型</option>
        <option v-for="t in accountTypeOptions" :key="t" :value="t">{{ t }}</option>
      </select>
      <input v-model="query" placeholder="搜索用户名 / 账号 / 备注…" :style="{flex:'1',minWidth:'220px',padding:'6px 10px',border:'1px solid #D1D1D1',borderRadius:4,fontSize:12}" />
      <button :disabled="loading" @click="load" style="padding:5px 12px;border:1px solid #D1D1D1;background:#FFFFFF;border-radius:4px;cursor:pointer;font-size:12px">{{ loading ? '刷新中…' : '刷新' }}</button>
    </div>

    <div v-if="!filtered.length" style="color:#BDBDBD;font-size:12px;background:#FFFFFF;border:1px solid #E0E0E0;border-radius:8px;padding:16px">
      {{ loading ? '加载中…' : '暂无账号记录。' }}
    </div>
    <div v-else style="background:#FFFFFF;border:1px solid #E0E0E0;border-radius:8px;overflow:auto">
      <table style="width:100%;border-collapse:collapse;font-size:12px;table-layout:fixed;min-width:1100px">
        <colgroup>
          <col style="width:130px" /><col style="width:80px" /><col style="width:100px" /><col style="width:180px" />
          <col style="width:140px" /><col style="width:130px" /><col /><col style="width:150px" />
        </colgroup>
        <thead style="background:#FAFAFA;color:#616161">
          <tr>
            <th style="text-align:left;padding:8px 10px">用户名</th>
            <th style="text-align:left;padding:8px 10px">归属</th>
            <th style="text-align:left;padding:8px 10px">账号类型</th>
            <th style="text-align:left;padding:8px 10px">账号</th>
            <th style="text-align:left;padding:8px 10px">备注</th>
            <th style="text-align:left;padding:8px 10px">附件</th>
            <th style="text-align:left;padding:8px 10px">密码 / 加密区</th>
            <th style="text-align:left;padding:8px 10px">操作</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="c in filtered" :key="c.id" style="border-top:1px solid #F0F0F0">
            <td :title="c.username" style="padding:8px 10px;font-weight:600;overflow:hidden;text-overflow:ellipsis;white-space:nowrap">{{ c.username }}</td>
            <td style="padding:8px 10px">
              <span :style="{fontSize:11,padding:'2px 8px',borderRadius:10,background:c.category==='公司'?'#E8F2FC':'#F0FDF4',color:c.category==='公司'?'#0F6CBD':'#0E700E'}">{{ c.category || '-' }}</span>
            </td>
            <td style="padding:8px 10px;white-space:nowrap">{{ c.accountType || '-' }}</td>
            <td :title="c.account" style="padding:8px 10px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap">{{ c.account || '-' }}</td>
            <td :title="c.note" style="padding:8px 10px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap">{{ c.note || '-' }}</td>
            <td style="padding:8px 10px">
              <div v-for="a in c.attachments" :key="a.id" style="display:flex;align-items:center;gap:4px;margin-bottom:2px">
                <a href="javascript:void(0)" @click="download(c, a.id, a.name)" :title="a.name" style="color:#0F6CBD;text-decoration:none;font-size:11px;max-width:110px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap">📎 {{ a.name }}</a>
                <span @click="removeAttachment(c, a.id)" title="删除附件" style="cursor:pointer;color:#BDBDBD">✕</span>
              </div>
              <label style="font-size:11px;color:#0F6CBD;cursor:pointer">+ 上传
                <input type="file" style="display:none" @change="onFileChange(c, $event)" />
              </label>
            </td>
            <td style="padding:8px 10px;white-space:nowrap">
              <span :title="c.passwordSet ? '已加密保存' : '未设置'" :style="{color:c.passwordSet?'#0E700E':'#BDBDBD',fontSize:11}">● 密码</span>
              <span :title="c.secretSet ? '已加密保存' : '未设置'" :style="{color:c.secretSet?'#0E700E':'#BDBDBD',fontSize:11,marginLeft:8}">● 加密区</span>
            </td>
            <td style="padding:8px 10px;white-space:nowrap">
              <button @click="reveal(c)" title="查看明文密码与加密区" style="border:none;background:none;cursor:pointer;color:#6264A7;font-size:12px">查看</button>
              <button @click="openEdit(c)" title="编辑" style="border:none;background:none;cursor:pointer;color:#0F6CBD;font-size:12px;margin-left:10px">编辑</button>
              <button @click="remove(c)" title="删除" style="border:none;background:none;cursor:pointer;color:#C50F1F;font-size:12px;margin-left:10px">删除</button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <!-- 新增/编辑弹窗 -->
    <div v-if="dlg.open" style="position:fixed;inset:0;background:rgba(0,0,0,.4);display:flex;align-items:center;justify-content:center;z-index:50" @click.self="dlg.open = false">
      <div style="width:min(620px,92vw);max-height:90vh;overflow:auto;background:#FFFFFF;border-radius:8px;box-shadow:0 8px 16px rgba(0,0,0,.14)">
        <div style="display:flex;align-items:center;justify-content:space-between;padding:16px 20px;border-bottom:1px solid #E0E0E0">
          <h3 style="margin:0;font-size:14px;color:#0F6CBD">{{ dlg.id ? '编辑账号' : '新增账号' }}</h3>
          <button @click="dlg.open = false" style="border:none;background:none;cursor:pointer;color:#BDBDBD;font-size:14px">✕</button>
        </div>
        <div style="padding:16px 20px;display:grid;grid-template-columns:1fr 1fr;gap:14px">
          <label style="font-size:12px;color:#616161">用户名 *<input v-model="dlg.username" :style="[inputStyle,{marginTop:6}]" /></label>
          <label style="font-size:12px;color:#616161">归属
            <select v-model="dlg.category" :style="[inputStyle,{marginTop:6}]">
              <option value="">不指定</option>
              <option v-for="c in categoryOptions" :key="c" :value="c">{{ c }}</option>
            </select>
          </label>
          <label style="font-size:12px;color:#616161">账号类型
            <select v-model="dlg.accountType" :style="[inputStyle,{marginTop:6}]">
              <option value="">不指定</option>
              <option v-for="t in accountTypeOptions" :key="t" :value="t">{{ t }}</option>
            </select>
          </label>
          <label style="font-size:12px;color:#616161">账号
            <input v-model="dlg.account" list="cred-account-options" :placeholder="dlg.accountType === '邮箱' ? '如 name@tcl.com' : dlg.accountType === '数据库' ? '如 10.0.0.1:3306/db' : '账号值'" :style="[inputStyle,{marginTop:6}]" />
          </label>
          <datalist id="cred-account-options"><option v-for="a in accountHistory" :key="a" :value="a" /></datalist>
          <label style="font-size:12px;color:#616161">密码
            <input v-model="dlg.password" type="password" :placeholder="dlg.id ? '留空表示不修改' : ''" :style="[inputStyle,{marginTop:6}]" />
          </label>
          <label style="font-size:12px;color:#616161">备注<input v-model="dlg.note" :style="[inputStyle,{marginTop:6}]" /></label>
          <label style="font-size:12px;color:#616161;grid-column:1/-1">
            加密存储区域（加密保存的文本信息）
            <textarea v-model="dlg.secret" rows="4" :placeholder="dlg.id ? '留空表示不修改' : '如密钥、Token、密保答案等敏感文本'" :style="[inputStyle,{marginTop:6,resize:'vertical'}]"></textarea>
          </label>
          <p v-if="dlgMsg" style="grid-column:1/-1;font-size:12px;color:#C50F1F;margin:0">{{ dlgMsg }}</p>
        </div>
        <div style="display:flex;justify-content:flex-end;gap:10px;padding:12px 20px;border-top:1px solid #E0E0E0">
          <button @click="dlg.open = false" style="padding:5px 14px;border:none;background:transparent;cursor:pointer">取消</button>
          <button :disabled="dlgBusy" @click="submit" style="padding:5px 14px;border:none;background:#0F6CBD;color:#FFFFFF;border-radius:4px;cursor:pointer">{{ dlgBusy ? '保存中…' : '保存' }}</button>
        </div>
      </div>
    </div>

    <!-- 解锁弹窗 -->
    <div v-if="adminDlg.open" style="position:fixed;inset:0;background:rgba(0,0,0,.4);display:flex;align-items:center;justify-content:center;z-index:51" @click.self="adminDlg.open = false">
      <div style="width:440px;background:#FFFFFF;border-radius:8px;padding:24px">
        <div style="font-size:15px;font-weight:600;margin-bottom:12px">{{ adminDlg.mode === 'set' ? '设置管理密码' : '输入管理密码解锁' }}</div>
        <p style="font-size:12px;color:#616161;line-height:1.7">管理密码用于查看明文密码与加密区内容；验证通过后 10 分钟内无需再次输入。内容与「AI账号管理」共用同一管理密码。</p>
        <input v-model="adminDlg.password" type="password" placeholder="管理密码" :style="inputStyle" @keyup.enter="submitAdmin" />
        <p v-if="adminMsg" style="font-size:12px;color:#C50F1F">{{ adminMsg }}</p>
        <div style="display:flex;justify-content:flex-end;gap:10px;margin-top:16px">
          <button @click="adminDlg.open = false" style="padding:5px 14px;border:none;background:transparent;cursor:pointer">取消</button>
          <button :disabled="adminBusy" @click="submitAdmin" style="padding:5px 14px;border:none;background:#6264A7;color:#FFFFFF;border-radius:4px;cursor:pointer">{{ adminBusy ? '处理中…' : (adminDlg.mode === 'set' ? '设置并解锁' : '解锁') }}</button>
        </div>
      </div>
    </div>

    <!-- 查看明文弹窗 -->
    <div v-if="viewDlg.open" style="position:fixed;inset:0;background:rgba(0,0,0,.4);display:flex;align-items:center;justify-content:center;z-index:52" @click.self="viewDlg.open = false">
      <div style="width:min(560px,92vw);background:#FFFFFF;border-radius:8px;padding:24px">
        <div style="font-size:15px;font-weight:600;margin-bottom:16px">明文信息 · {{ viewDlg.username }}</div>
        <p v-if="viewBusy" style="font-size:12px;color:#616161">解密中…</p>
        <p v-if="viewMsg" style="font-size:12px;color:#C50F1F">{{ viewMsg }}</p>
        <template v-if="!viewBusy && !viewMsg">
          <label style="font-size:12px;color:#616161;display:block;margin-bottom:12px">密码
            <input :value="viewDlg.password" readonly :style="[inputStyle,{marginTop:6}]" />
          </label>
          <label style="font-size:12px;color:#616161;display:block">加密存储区域
            <textarea :value="viewDlg.secret" readonly rows="5" :style="[inputStyle,{marginTop:6,resize:'vertical'}]"></textarea>
          </label>
        </template>
        <div style="display:flex;justify-content:flex-end;margin-top:16px">
          <button @click="viewDlg.open = false" style="padding:5px 14px;border:none;background:#0F6CBD;color:#FFFFFF;border-radius:4px;cursor:pointer">关闭</button>
        </div>
      </div>
    </div>
  </div>
</template>
