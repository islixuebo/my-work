<script setup lang="ts">
import { ref, computed, provide, onMounted, onUnmounted } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { tabFromPath, pathFromTab, type TabKey } from './router'
import LoginPage from './components/LoginPage.vue'
import HomePage from './components/HomePage.vue'
import MyTasksPage from './components/MyTasksPage.vue'
import WeekPlanPage from './components/WeekPlanPage.vue'
import DigitalProjectsPage from './components/DigitalProjectsPage.vue'
import RequirementsPage from './components/RequirementsPage.vue'
import ConfigPage from './components/ConfigPage.vue'
import MeetingPage from './components/MeetingPage.vue'
import SineDashboardPage from './components/SineDashboardPage.vue'
import SineDbDashboardPage from './components/SineDbDashboardPage.vue'
import AiAccountsPage from './components/AiAccountsPage.vue'
import CredentialsPage from './components/CredentialsPage.vue'
import UsersPage from './components/UsersPage.vue'
import type { JiraConfig, User } from './types'
import { apiClient, getToken, setToken, onUnauthorized } from './api/client'
import { installCellTip } from './utils/cellTip'

// 全局单元格悬浮提示：悬停表格单元格显示完整内容并支持复制
onMounted(installCellTip)

const route = useRoute()
const router = useRouter()
// tab 由 URL 派生，刷新/前进后退都保持当前页面
const tab = computed<TabKey>(() => tabFromPath(route.path))
const pmOpen = ref(true) // 「项目管理」分组展开/收起
const accountOpen = ref(true) // 「账号管理」分组展开/收起
const config = ref<JiraConfig | null>(null)

// 提供给子组件共享的配置状态与刷新函数
provide('config', config)
async function refreshConfig() {
  try {
    config.value = await apiClient.getConfig()
  } catch {
    config.value = null
  }
}
provide('refreshConfig', refreshConfig)

// —— 登录态 ——
const loggedIn = ref(false)
const currentUser = ref<User | null>(null)
const offUnauthorized = onUnauthorized(() => { loggedIn.value = false; currentUser.value = null })
onUnmounted(offUnauthorized)

async function enterApp() {
  loggedIn.value = true
  await refreshConfig()
  // 未配置 PAT 时自动切到设置页（仅当用户仍在首页）
  if (tab.value === 'home' && config.value && !config.value.configured) goTab('config')
}
onMounted(async () => {
  if (!getToken()) return
  try { currentUser.value = await apiClient.authMe(); await enterApp() }
  catch { setToken('') }
})

function onLogged(u: User) {
  currentUser.value = u
  enterApp()
}
async function logout() {
  try { await apiClient.logout() } catch { /* 忽略 */ }
  setToken('')
  loggedIn.value = false
  currentUser.value = null
}

// —— 修改密码 ——
const pwdOpen = ref(false)
const pwd = ref({ old: '', next: '', confirm: '' })
const pwdMsg = ref('')
async function savePassword() {
  pwdMsg.value = ''
  if (pwd.value.next.length < 4) { pwdMsg.value = '新密码至少 4 位'; return }
  if (pwd.value.next !== pwd.value.confirm) { pwdMsg.value = '两次输入的新密码不一致'; return }
  try {
    await apiClient.changePassword(pwd.value.old, pwd.value.next)
    pwdOpen.value = false
    pwd.value = { old: '', next: '', confirm: '' }
  } catch (e: any) { pwdMsg.value = e.message }
}

function goTab(t: TabKey) {
  if (tab.value !== t) router.push(pathFromTab(t))
}
function onSaved() {
  refreshConfig().then(() => { goTab('plan') })
}

// 左侧菜单按钮样式：active 高亮；indent 为二级子项
function menuBtn(active: boolean, indent = false) {
  return {
    display: 'block', width: '100%', textAlign: 'left' as const,
    padding: indent ? '8px 14px 8px 23px' : '10px 14px 10px 11px',
    border: 'none', borderLeft: active ? '3px solid #0F6CBD' : '3px solid transparent',
    borderRadius:4, cursor: 'pointer', fontSize: indent ? 12 : 13,
    background: active ? '#F5F5F5' : 'transparent',
    color: active ? '#0F6CBD' : '#242424',
    fontWeight: active ? 600 : 400
  }
}
</script>

<template>
  <LoginPage v-if="!loggedIn" @logged="onLogged" />
  <div v-else style="height:100vh;display:flex;flex-direction:column;background:#F5F5F5;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',sans-serif;color:#242424">
    <header style="background:#FFFFFF;border-bottom:1px solid #E0E0E0;padding:0 24px;display:flex;align-items:center;height:56px;flex-shrink:0">
      <div style="font-size:18px;font-weight:600">数字化运作管控 OPERA</div>
      <span v-if="config?.configured" style="margin-left:auto;color:#616161;font-size:11px;margin-right:16px">{{ config.baseUrl }}</span>
      <div style="display:flex;align-items:center;gap:10px">
        <span style="font-size:12px;color:#616161">{{ currentUser?.displayName || currentUser?.username }}</span>
        <button @click="pwdOpen=true" style="border:none;background:none;color:#0F6CBD;cursor:pointer;font-size:12px">修改密码</button>
        <button @click="logout" style="border:none;background:none;color:#9CA3AF;cursor:pointer;font-size:12px">退出</button>
      </div>
    </header>
    <div style="flex:1;display:flex;min-height:0">
      <aside style="width:180px;background:#FFFFFF;border-right:1px solid #E0E0E0;padding:16px 12px;display:flex;flex-direction:column;gap:4px;flex-shrink:0">
        <button
          @click="goTab('home')"
          :style="menuBtn(tab==='home')"
        >首页</button>
        <button
          @click="goTab('my')"
          :style="menuBtn(tab==='my')"
        >我的任务</button>
        <button
          @click="pmOpen = !pmOpen"
          :style="{display:'flex',alignItems:'center',justifyContent:'space-between',width:'100%',textAlign:'left',padding:'10px 14px',border:'none',borderRadius:4,cursor:'pointer',fontSize:13,fontWeight:600,background:'transparent',color:'#242424'}"
        >
          <span>项目管理</span>
          <span style="font-size:10px;color:#BDBDBD">{{ pmOpen ? '▾' : '▸' }}</span>
        </button>
        <template v-if="pmOpen">
          <button
            @click="goTab('plan')"
            :style="menuBtn(tab==='plan', true)"
          >周计划</button>
          <button
            @click="goTab('digital')"
            :style="menuBtn(tab==='digital', true)"
          >数字化项目</button>
          <button
            @click="goTab('requirements')"
            :style="menuBtn(tab==='requirements', true)"
          >数字化需求</button>
        </template>
        <button
          @click="goTab('meeting')"
          :style="menuBtn(tab==='meeting')"
        >会议管理</button>
        <button
          @click="goTab('sine')"
          :style="menuBtn(tab==='sine')"
        >SINE 访问统计</button>
        <button
          @click="goTab('sinedb')"
          :style="menuBtn(tab==='sinedb')"
        >SINE DB 访问统计</button>
        <button
          @click="accountOpen = !accountOpen"
          :style="{display:'flex',alignItems:'center',justifyContent:'space-between',width:'100%',textAlign:'left',padding:'10px 14px',border:'none',borderRadius:4,cursor:'pointer',fontSize:13,fontWeight:600,background:'transparent',color:'#242424'}"
        >
          <span>账号管理</span>
          <span style="font-size:10px;color:#BDBDBD">{{ accountOpen ? '▾' : '▸' }}</span>
        </button>
        <template v-if="accountOpen">
          <button
            @click="goTab('users')"
            :style="menuBtn(tab==='users', true)"
          >用户管理</button>
          <button
            @click="goTab('aiaccounts')"
            :style="menuBtn(tab==='aiaccounts', true)"
          >AI账号管理</button>
          <button
            @click="goTab('credentials')"
            :style="menuBtn(tab==='credentials', true)"
          >账号密码管理</button>
        </template>
        <button
          @click="goTab('config')"
          :style="menuBtn(tab==='config')"
        >配置管理</button>
      </aside>
      <main style="flex:1;overflow:auto;min-width:0">
        <HomePage v-if="tab==='home'" />
        <MyTasksPage v-else-if="tab==='my'" />
        <WeekPlanPage v-else-if="tab==='plan'" :config="config" />
        <DigitalProjectsPage v-else-if="tab==='digital'" />
        <RequirementsPage v-else-if="tab==='requirements'" />
        <MeetingPage v-else-if="tab==='meeting'" />
        <SineDashboardPage v-else-if="tab==='sine'" />
        <SineDbDashboardPage v-else-if="tab==='sinedb'" />
        <UsersPage v-else-if="tab==='users'" />
        <AiAccountsPage v-else-if="tab==='aiaccounts'" />
        <CredentialsPage v-else-if="tab==='credentials'" />
        <ConfigPage v-else :config="config" @saved="onSaved" />
      </main>
    </div>

    <div v-if="pwdOpen" style="position:fixed;inset:0;background:rgba(0,0,0,.4);display:flex;align-items:center;justify-content:center;z-index:50">
      <div style="width:400px;background:#FFFFFF;border-radius:8px;padding:24px">
        <div style="font-size:15px;font-weight:600;margin-bottom:16px">修改密码</div>
        <label style="display:block;margin-bottom:12px">
          <span style="display:block;font-size:12px;color:#616161;margin-bottom:4px">原密码</span>
          <input v-model="pwd.old" type="password" style="width:100%;box-sizing:border-box;padding:8px 10px;border:1px solid #D1D1D1;border-radius:4px;font-size:13px" />
        </label>
        <label style="display:block;margin-bottom:12px">
          <span style="display:block;font-size:12px;color:#616161;margin-bottom:4px">新密码</span>
          <input v-model="pwd.next" type="password" style="width:100%;box-sizing:border-box;padding:8px 10px;border:1px solid #D1D1D1;border-radius:4px;font-size:13px" />
        </label>
        <label style="display:block">
          <span style="display:block;font-size:12px;color:#616161;margin-bottom:4px">确认新密码</span>
          <input v-model="pwd.confirm" type="password" style="width:100%;box-sizing:border-box;padding:8px 10px;border:1px solid #D1D1D1;border-radius:4px;font-size:13px" />
        </label>
        <div v-if="pwdMsg" style="font-size:12px;color:#C50F1F;margin-top:10px">{{ pwdMsg }}</div>
        <div style="display:flex;justify-content:flex-end;gap:10px;margin-top:20px">
          <button @click="pwdOpen=false" style="padding:6px 14px;border:1px solid #D1D1D1;border-radius:4px;background:#FFF;cursor:pointer;font-size:12px">取消</button>
          <button @click="savePassword" style="padding:6px 14px;border:none;border-radius:4px;background:#0F6CBD;color:#FFF;cursor:pointer;font-size:12px">保存</button>
        </div>
      </div>
    </div>
  </div>
</template>
