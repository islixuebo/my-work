<script setup lang="ts">
import { ref, computed, provide, onMounted } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { tabFromPath, pathFromTab, type TabKey } from './router'
import HomePage from './components/HomePage.vue'
import MyTasksPage from './components/MyTasksPage.vue'
import WeekPlanPage from './components/WeekPlanPage.vue'
import DigitalProjectsPage from './components/DigitalProjectsPage.vue'
import RequirementsPage from './components/RequirementsPage.vue'
import ConfigPage from './components/ConfigPage.vue'
import MeetingPage from './components/MeetingPage.vue'
import AiAccountsPage from './components/AiAccountsPage.vue'
import UsersPage from './components/UsersPage.vue'
import type { JiraConfig } from './types'
import { apiClient } from './api/client'
import { installCellTip } from './utils/cellTip'

// 全局单元格悬浮提示：悬停表格单元格显示完整内容并支持复制
onMounted(installCellTip)

const route = useRoute()
const router = useRouter()
// tab 由 URL 派生，刷新/前进后退都保持当前页面
const tab = computed<TabKey>(() => tabFromPath(route.path))
const pmOpen = ref(true) // 「项目管理」分组展开/收起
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

// 首次进入时拉取配置；若未配置 PAT，自动切到设置页（仅当用户仍在首页时，不抢占已打开的页面）
refreshConfig().then(() => {
  if (tab.value === 'home' && config.value && !config.value.configured) goTab('config')
})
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
  <div style="height:100vh;display:flex;flex-direction:column;background:#F5F5F5;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',sans-serif;color:#242424">
    <header style="background:#FFFFFF;border-bottom:1px solid #E0E0E0;padding:0 24px;display:flex;align-items:center;height:56px;flex-shrink:0">
      <div style="font-size:18px;font-weight:600">个人工作台</div>
      <span v-if="config?.configured" style="margin-left:auto;color:#616161;font-size:11px">{{ config.baseUrl }}</span>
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
          @click="goTab('users')"
          :style="menuBtn(tab==='users')"
        >用户管理</button>
        <button
          @click="goTab('aiaccounts')"
          :style="menuBtn(tab==='aiaccounts')"
        >AI账号管理</button>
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
        <UsersPage v-else-if="tab==='users'" />
        <AiAccountsPage v-else-if="tab==='aiaccounts'" />
        <ConfigPage v-else :config="config" @saved="onSaved" />
      </main>
    </div>
  </div>
</template>
