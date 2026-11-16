<script setup lang="ts">
import { ref, provide, onMounted } from 'vue'
import HomePage from './components/HomePage.vue'
import MyTasksPage from './components/MyTasksPage.vue'
import WeekPlanPage from './components/WeekPlanPage.vue'
import DigitalProjectsPage from './components/DigitalProjectsPage.vue'
import RequirementsPage from './components/RequirementsPage.vue'
import ConfigPage from './components/ConfigPage.vue'
import MeetingPage from './components/MeetingPage.vue'
import type { JiraConfig } from './types'
import { apiClient } from './api/client'
import { installCellTip } from './utils/cellTip'

// 全局单元格悬浮提示：悬停表格单元格显示完整内容并支持复制
onMounted(installCellTip)

const tab = ref<'home' | 'my' | 'plan' | 'digital' | 'requirements' | 'meeting' | 'config'>('home')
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

// 首次进入时拉取配置；若未配置 PAT，自动切到设置页（仅在用户尚未手动切换 tab 时）
refreshConfig().then(() => {
  if (!userSwitchedTab && config.value && !config.value.configured) tab.value = 'config'
})
let userSwitchedTab = false
function goTab(t: typeof tab.value) {
  userSwitchedTab = true
  tab.value = t
}

function onSaved() {
  refreshConfig().then(() => { tab.value = 'plan' })
}

// 左侧菜单按钮样式：active 高亮；indent 为二级子项
function menuBtn(active: boolean, indent = false) {
  return {
    display: 'block', width: '100%', textAlign: 'left' as const,
    padding: indent ? '8px 14px 8px 26px' : '10px 14px',
    border: 'none', borderRadius: 6, cursor: 'pointer', fontSize: indent ? 13 : 14,
    background: active ? '#e8f0fe' : 'transparent',
    color: active ? '#1a73e8' : '#374151',
    fontWeight: active ? 600 : 400
  }
}
</script>

<template>
  <div style="height:100vh;display:flex;flex-direction:column;background:#f5f6f8;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',sans-serif;color:#1f2329">
    <header style="background:#fff;border-bottom:1px solid #e5e6eb;padding:0 24px;display:flex;align-items:center;height:56px;flex-shrink:0">
      <div style="font-size:18px;font-weight:600">个人工作台</div>
      <span v-if="config?.configured" style="margin-left:auto;color:#8a9099;font-size:12px">{{ config.baseUrl }}</span>
    </header>
    <div style="flex:1;display:flex;min-height:0">
      <aside style="width:180px;background:#fff;border-right:1px solid #e5e6eb;padding:16px 12px;display:flex;flex-direction:column;gap:4px;flex-shrink:0">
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
          :style="{display:'flex',alignItems:'center',justifyContent:'space-between',width:'100%',textAlign:'left',padding:'10px 14px',border:'none',borderRadius:6,cursor:'pointer',fontSize:14,fontWeight:600,background:'transparent',color:'#374151'}"
        >
          <span>项目管理</span>
          <span style="font-size:10px;color:#9ca3af">{{ pmOpen ? '▾' : '▸' }}</span>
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
        <ConfigPage v-else :config="config" @saved="onSaved" />
      </main>
    </div>
  </div>
</template>
