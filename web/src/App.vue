<script setup lang="ts">
import { ref, provide } from 'vue'
import HomePage from './components/HomePage.vue'
import WeekPlanPage from './components/WeekPlanPage.vue'
import ConfigPage from './components/ConfigPage.vue'
import type { JiraConfig } from './types'
import { apiClient } from './api/client'

const tab = ref<'home' | 'plan' | 'config'>('home')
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

// 首次进入时拉取配置；若未配置 PAT，自动切到设置页
refreshConfig().then(() => {
  if (config.value && !config.value.configured) tab.value = 'config'
})

function onSaved() {
  refreshConfig().then(() => { tab.value = 'plan' })
}
</script>

<template>
  <div style="height:100vh;display:flex;flex-direction:column;background:#f5f6f8;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',sans-serif;color:#1f2329">
    <header style="background:#fff;border-bottom:1px solid #e5e6eb;padding:0 24px;display:flex;align-items:center;height:56px;flex-shrink:0">
      <div style="font-size:18px;font-weight:600">个人工作台</div>
      <span v-if="config?.configured" style="margin-left:auto;color:#8a9099;font-size:12px">{{ config.baseUrl }}</span>
    </header>
    <div style="flex:1;display:flex;min-height:0">
      <aside style="width:180px;background:#fff;border-right:1px solid #e5e6eb;padding:16px 12px;display:flex;flex-direction:column;gap:6px;flex-shrink:0">
        <button
          @click="tab='home'"
          :style="{display:'block',width:'100%',textAlign:'left',padding:'10px 14px',border:'none',borderRadius:6,cursor:'pointer',fontSize:14,background:tab==='home'?'#e8f0fe':'transparent',color:tab==='home'?'#1a73e8':'#374151',fontWeight:tab==='home'?600:400}"
        >首页</button>
        <button
          @click="tab='plan'"
          :style="{display:'block',width:'100%',textAlign:'left',padding:'10px 14px',border:'none',borderRadius:6,cursor:'pointer',fontSize:14,background:tab==='plan'?'#e8f0fe':'transparent',color:tab==='plan'?'#1a73e8':'#374151',fontWeight:tab==='plan'?600:400}"
        >项目管理</button>
        <button
          @click="tab='config'"
          :style="{display:'block',width:'100%',textAlign:'left',padding:'10px 14px',border:'none',borderRadius:6,cursor:'pointer',fontSize:14,background:tab==='config'?'#e8f0fe':'transparent',color:tab==='config'?'#1a73e8':'#374151',fontWeight:tab==='config'?600:400}"
        >配置管理</button>
      </aside>
      <main style="flex:1;overflow:auto;min-width:0">
        <HomePage v-if="tab==='home'" />
        <WeekPlanPage v-else-if="tab==='plan'" :config="config" />
        <ConfigPage v-else :config="config" @saved="onSaved" />
      </main>
    </div>
  </div>
</template>
