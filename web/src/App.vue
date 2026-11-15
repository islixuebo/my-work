<script setup lang="ts">
import { ref, provide } from 'vue'
import WeekPlanPage from './components/WeekPlanPage.vue'
import ConfigPage from './components/ConfigPage.vue'
import type { JiraConfig } from './types'
import { apiClient } from './api/client'

const tab = ref<'plan' | 'config'>('plan')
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
  <div style="min-height:100vh;background:#f5f6f8;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',sans-serif;color:#1f2329">
    <header style="background:#fff;border-bottom:1px solid #e5e6eb;padding:0 24px;display:flex;align-items:center;gap:24px;height:56px">
      <nav style="display:flex;gap:8px">
        <button
          @click="tab='plan'"
          :style="{padding:'6px 16px',border:'none',borderRadius:6,cursor:'pointer',background:tab==='plan'?'#1a73e8':'transparent',color:tab==='plan'?'#fff':'#374151'}"
        >周计划</button>
        <button
          @click="tab='config'"
          :style="{padding:'6px 16px',border:'none',borderRadius:6,cursor:'pointer',background:tab==='config'?'#1a73e8':'transparent',color:tab==='config'?'#fff':'#374151'}"
        >设置</button>
      </nav>
      <div style="font-size:18px;font-weight:600">JIRA 周计划面板</div>
      <span v-if="config?.configured" style="margin-left:auto;color:#8a9099;font-size:12px">{{ config.baseUrl }}</span>
    </header>
    <main>
      <WeekPlanPage v-if="tab==='plan'" :config="config" />
      <ConfigPage v-else :config="config" @saved="onSaved" />
    </main>
  </div>
</template>
