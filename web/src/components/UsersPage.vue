<script setup lang="ts">
import { ref, computed, onMounted } from 'vue'
import { apiClient } from '../api/client'
import type { User } from '../types'

const users = ref<User[]>([])
const loading = ref(false)
const query = ref('')
const sourceFilter = ref<'all' | 'local' | 'domain'>('all')
const msg = ref('')
const msgType = ref<'ok' | 'err'>('ok')

const input: Record<string, string | number> = {
  width: '100%', boxSizing: 'border-box', padding: '6px 10px', border: '1px solid #D1D1D1',
  borderRadius: 4, fontSize: 12, color: '#242424', background: '#FFFFFF', outline: 'none', fontFamily: 'inherit'
}
const thStyle = { padding: '8px 10px', textAlign: 'left' as const, background: '#FAFAFA', color: '#616161', fontSize: 11, whiteSpace: 'nowrap' as const }
const tdStyle = { padding: '8px 10px', borderTop: '1px solid #F0F0F0', whiteSpace: 'nowrap' as const, fontSize: 11, color: '#242424', overflow: 'hidden' as const, textOverflow: 'ellipsis' as const }
const card = { background: '#FFFFFF', border: '1px solid #E0E0E0', borderRadius: 8 }
const overlay = { position: 'fixed' as const, inset: 0, background: 'rgba(0,0,0,.4)', display: 'flex', alignItems: 'center', justifyContent: 'center', zIndex: 50 }
const panel = { width: 'min(520px, 92vw)', maxHeight: '88vh', overflow: 'auto', background: '#FFFFFF', borderRadius: 8, boxShadow: '0 8px 16px rgba(0,0,0,.14)' }
const dlgHead = { padding: '16px 20px', borderBottom: '1px solid #E0E0E0', fontSize: 14, fontWeight: 600 }
const dlgBody = { padding: '16px 20px', display: 'grid', gridTemplateColumns: '1fr 1fr', gap: '12px' }
const dlgFoot = { padding: '12px 20px 16px', borderTop: '1px solid #E0E0E0', display: 'flex', justifyContent: 'flex-end', gap: 10 }
const fieldLabel = { display: 'block', fontSize: 12, color: '#616161', marginBottom: 4 }

function btn(primary = false, danger = false, small = false) {
  return {
    padding: small ? '3px 10px' : '5px 14px', fontSize: small ? 11 : 12, borderRadius: 4, cursor: 'pointer',
    border: primary ? 'none' : danger ? '1px solid #F1B9B9' : '1px solid #D1D1D1',
    background: danger ? '#FDF3F4' : primary ? '#0F6CBD' : '#FFFFFF',
    color: danger ? '#C50F1F' : primary ? '#FFFFFF' : '#242424', fontWeight: primary ? 600 : 400
  }
}
function setMsg(text: string, type: 'ok' | 'err' = 'ok') { msg.value = text; msgType.value = type }

const blank = () => ({
  id: '', username: '', displayName: '', source: 'local', domain: '', email: '', dept: '',
  role: 'user', enabled: true, note: '', password: ''
})
const dlg = ref(blank())
const dlgOpen = ref(false)

const filtered = computed(() => users.value.filter(u =>
  `${u.username} ${u.displayName} ${u.dept} ${u.email}`.toLowerCase().includes(query.value.toLowerCase()) &&
  (sourceFilter.value === 'all' || u.source === sourceFilter.value)
))
const localCount = computed(() => users.value.filter(u => u.source === 'local').length)
const domainCount = computed(() => users.value.filter(u => u.source === 'domain').length)
const adminCount = computed(() => users.value.filter(u => u.role === 'admin').length)

async function load() {
  loading.value = true
  try { users.value = await apiClient.listUsers() } catch (e: any) { setMsg('加载失败：' + e.message, 'err') }
  loading.value = false
}
onMounted(load)

function openCreate() { dlg.value = blank(); dlgOpen.value = true }
function openEdit(u: User) {
  dlgOpen.value = true
  dlg.value = {
    id: u.id, username: u.username, displayName: u.displayName, source: u.source, domain: u.domain,
    email: u.email, dept: u.dept, role: u.role, enabled: u.enabled, note: u.note, password: ''
  }
}

async function save() {
  const d = dlg.value
  if (!d.username.trim()) { setMsg('用户名不能为空', 'err'); return }
  const body = {
    username: d.username, displayName: d.displayName, source: d.source, domain: d.domain,
    email: d.email, dept: d.dept, role: d.role, enabled: d.enabled, note: d.note, password: d.password
  }
  try {
    if (d.id) {
      await apiClient.updateUser(d.id, body)
      setMsg('已更新', 'ok')
    } else {
      await apiClient.createUser(body)
      setMsg('已创建', 'ok')
    }
    dlg.value = blank()
    dlgOpen.value = false
    await load()
  } catch (e: any) { setMsg('保存失败：' + e.message, 'err') }
}

async function toggleEnabled(u: User) {
  try {
    await apiClient.updateUser(u.id, {
      username: u.username, displayName: u.displayName, source: u.source, domain: u.domain,
      email: u.email, dept: u.dept, role: u.role, enabled: !u.enabled, note: u.note, password: ''
    })
    await load()
  } catch (e: any) { setMsg('操作失败：' + e.message, 'err') }
}

async function remove(u: User) {
  if (!window.confirm(`确定删除用户「${u.displayName || u.username}」？`)) return
  try {
    await apiClient.deleteUser(u.id)
    setMsg('已删除', 'ok')
    await load()
  } catch (e: any) { setMsg('删除失败：' + e.message, 'err') }
}
</script>

<template>
  <div style="padding:20px 24px">
    <div style="display:flex;align-items:center;margin-bottom:14px">
      <div style="font-size:18px;font-weight:600">用户管理</div>
      <span style="margin-left:12px;color:#9CA3AF;font-size:12px">本地用户 · 域账号待接入</span>
      <button :style="btn(true)" style="margin-left:auto" @click="openCreate">+ 新建用户</button>
    </div>

    <div style="display:flex;gap:12px;margin-bottom:16px">
      <div :style="card" style="padding:12px 16px;min-width:100px">
        <div style="font-size:11px;color:#616161">用户总数</div>
        <div style="font-size:20px;font-weight:600;margin-top:4px">{{ users.length }}</div>
      </div>
      <div :style="card" style="padding:12px 16px;min-width:100px">
        <div style="font-size:11px;color:#616161">本地 / 域</div>
        <div style="font-size:20px;font-weight:600;margin-top:4px">{{ localCount }} / {{ domainCount }}</div>
      </div>
      <div :style="card" style="padding:12px 16px;min-width:100px">
        <div style="font-size:11px;color:#616161">管理员</div>
        <div style="font-size:20px;font-weight:600;margin-top:4px">{{ adminCount }}</div>
      </div>
    </div>

    <div style="display:flex;gap:10px;margin-bottom:12px;align-items:center">
      <input v-model="query" placeholder="搜索用户名 / 显示名 / 部门" :style="{...input, width:260}" />
      <select v-model="sourceFilter" :style="{...input, width:130}">
        <option value="all">全部来源</option>
        <option value="local">本地</option>
        <option value="domain">域账号</option>
      </select>
    </div>

    <div v-if="msg" :style="{fontSize:12, marginBottom:10, color: msgType==='err' ? '#C50F1F' : '#0E700E'}">{{ msg }}</div>

    <div :style="card" style="overflow:auto">
      <table style="width:100%;border-collapse:collapse;table-layout:fixed">
        <thead>
          <tr>
            <th :style="thStyle" style="width:140px">用户名</th>
            <th :style="thStyle">显示名</th>
            <th :style="thStyle" style="width:90px">来源</th>
            <th :style="thStyle" style="width:120px">部门</th>
            <th :style="thStyle" style="width:80px">角色</th>
            <th :style="thStyle" style="width:80px">状态</th>
            <th :style="thStyle" style="width:140px;text-align:center">操作</th>
          </tr>
        </thead>
        <tbody>
          <tr v-if="loading"><td :style="tdStyle" colspan="7" style="text-align:center;color:#9CA3AF">加载中…</td></tr>
          <tr v-else-if="!filtered.length"><td :style="tdStyle" colspan="7" style="text-align:center;color:#9CA3AF">暂无用户</td></tr>
          <tr v-for="u in filtered" :key="u.id">
            <td :title="u.username" :style="tdStyle">{{ u.username }}</td>
            <td :title="u.displayName" :style="tdStyle">{{ u.displayName || '-' }}</td>
            <td :style="tdStyle">
              <span :style="{fontSize:11, color: u.source==='domain' ? '#8B5CF6' : '#0F6CBD'}">{{ u.source==='domain' ? '域账号' : '本地' }}</span>
            </td>
            <td :title="u.dept" :style="tdStyle">{{ u.dept || '-' }}</td>
            <td :style="tdStyle">{{ u.role === 'admin' ? '管理员' : '用户' }}</td>
            <td :style="tdStyle">
              <button :style="{border:'none',background:'none',cursor:'pointer',fontSize:11,color:u.enabled?'#0E700E':'#C50F1F'}" @click="toggleEnabled(u)">{{ u.enabled ? '启用' : '停用' }}</button>
            </td>
            <td :style="tdStyle" style="text-align:center">
              <button :style="btn(false,false,true)" @click="openEdit(u)">编辑</button>
              <button :style="btn(false,true,true)" style="margin-left:6px" @click="remove(u)">删除</button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <div v-if="dlgOpen" :style="overlay">
      <div :style="panel">
        <div :style="dlgHead">{{ dlg.id ? '编辑用户' : '新建用户' }}</div>
        <div :style="dlgBody">
          <label>
            <span :style="fieldLabel">用户名 *</span>
            <input v-model="dlg.username" :style="input" placeholder="登录用户名" />
          </label>
          <label>
            <span :style="fieldLabel">显示名</span>
            <input v-model="dlg.displayName" :style="input" />
          </label>
          <label>
            <span :style="fieldLabel">来源</span>
            <select v-model="dlg.source" :style="input">
              <option value="local">本地用户</option>
              <option value="domain">域账号（预留）</option>
            </select>
          </label>
          <label v-if="dlg.source==='domain'">
            <span :style="fieldLabel">域</span>
            <input v-model="dlg.domain" :style="input" placeholder="如 TCL" />
          </label>
          <label>
            <span :style="fieldLabel">邮箱</span>
            <input v-model="dlg.email" :style="input" />
          </label>
          <label>
            <span :style="fieldLabel">部门</span>
            <input v-model="dlg.dept" :style="input" />
          </label>
          <label>
            <span :style="fieldLabel">角色</span>
            <select v-model="dlg.role" :style="input">
              <option value="user">用户</option>
              <option value="admin">管理员</option>
            </select>
          </label>
          <label>
            <span :style="fieldLabel">状态</span>
            <select v-model="dlg.enabled" :style="input">
              <option :value="true">启用</option>
              <option :value="false">停用</option>
            </select>
          </label>
          <label v-if="dlg.source==='local'" style="grid-column:1/-1">
            <span :style="fieldLabel">密码{{ dlg.id ? '（留空表示不修改）' : '' }}</span>
            <input v-model="dlg.password" type="password" :style="input" />
          </label>
          <label style="grid-column:1/-1">
            <span :style="fieldLabel">备注</span>
            <input v-model="dlg.note" :style="input" />
          </label>
        </div>
        <div :style="dlgFoot">
          <button :style="btn()" @click="dlgOpen=false">取消</button>
          <button :style="btn(true)" @click="save">保存</button>
        </div>
      </div>
    </div>
  </div>
</template>
