<script setup lang="ts">
import { ref, onMounted } from 'vue'
import { apiClient } from '../api/client'
import type { HomeSummary } from '../types'

const emit = defineEmits(['focusChanged'])

const summary = ref<HomeSummary | null>(null)
const loading = ref(false)
const error = ref('')

async function load() {
  loading.value = true
  error.value = ''
  try {
    try { await apiClient.syncIssues() } catch { /* 同步失败降级用快照 */ }
    summary.value = await apiClient.getHomeSummary()
  } catch (e: any) {
    error.value = e.message
  } finally {
    loading.value = false
  }
}

async function removeFocus(key: string) {
  try {
    await apiClient.removeFocus(key)
    await load()
    emit('focusChanged')
  } catch (e: any) {
    error.value = '取消关注失败：' + e.message
  }
}

function pct(r: number | null) {
  return r == null ? '-' : (r * 100).toFixed(0) + '%'
}

const WEEKDAYS = ['周日', '周一', '周二', '周三', '周四', '周五', '周六']
function fmtDate(iso: string): string {
  if (!iso || iso.length < 10) return iso || ''
  const day = new Date(iso.slice(0, 10) + 'T00:00:00Z').getUTCDay()
  return `${iso.slice(0, 10)}（${WEEKDAYS[day]}）`
}

onMounted(load)
</script>

<template>
  <div style="max-width:1180px;margin:0 auto;padding:24px">
    <div v-if="error" style="background:#fef2f2;color:#b91c1c;border:1px solid #fecaca;padding:10px 14px;border-radius:8px;margin-bottom:16px">{{ error }}</div>

    <h2 style="margin-top:0;font-size:20px">首页总览</h2>

    <div v-if="summary?.currentSprint" style="color:#6b7280;font-size:14px;margin-bottom:16px">
      当前周：<b style="color:#1f2329">{{ summary.currentSprint.name }}</b>
      （{{ fmtDate(summary.currentSprint.startDate) }} ~ {{ fmtDate(summary.currentSprint.endDate) }}）
    </div>

    <div v-if="summary?.kpi" style="display:grid;grid-template-columns:repeat(auto-fit,minmax(110px,1fr));gap:12px;margin-bottom:24px">
      <div
        v-for="(v, k) in [
          { label:'计划总数', val: summary!.kpi!.total, red:false },
          { label:'完成数', val: summary!.kpi!.completed, red:false },
          { label:'未完成', val: summary!.kpi!.undone, red:false },
          { label:'逾期数', val: summary!.kpi!.overdue, red: summary!.kpi!.overdue>0 },
          { label:'完成率', val: pct(summary!.kpi!.completionRate), red:false }
        ]"
        :key="k"
        :style="{background: v.red ? '#fff0f0' : '#fff', border:'1px solid ' + (v.red ? '#fecaca' : '#e5e6eb'), borderRadius:10, padding:'14px 16px'}"
      >
        <div style="font-size:12px;color:#6b7280">{{ v.label }}</div>
        <div :style="{fontSize:24,fontWeight:600,marginTop:4,color: v.red ? '#b91c1c' : '#1f2329'}">{{ v.val }}</div>
      </div>
    </div>
    <div v-else style="background:#fffbeb;color:#b45309;border:1px solid #fde68a;padding:10px 14px;border-radius:8px;margin-bottom:24px">
      当前周尚未生成基线，去「周计划」页点击「生成本周基线」后这里会显示统计。
    </div>

    <section style="margin-bottom:24px">
      <h3 style="font-size:16px">📋 与我相关（{{ summary?.relatedTasks?.length ?? 0 }}）<span style="color:#9ca3af;font-weight:400;font-size:12px;margin-left:6px">按「配置管理 → 与我相关」的配置聚合</span></h3>
      <div v-if="!summary?.relatedTasks?.length" style="color:#9ca3af;font-size:13px;background:#fff;border:1px solid #e5e6eb;border-radius:8px;padding:16px">
        暂无相关任务。去「配置管理」配置各项目的状态/报告人/经办人条件。
      </div>
      <table v-else style="width:100%;border-collapse:collapse;background:#fff;border:1px solid #bfdbfe;border-radius:8px;overflow:hidden">
        <thead style="background:#eff6ff;color:#1d4ed8;font-size:12px">
          <tr>
            <th style="text-align:left;padding:8px 10px">Key</th>
            <th style="text-align:left;padding:8px 10px">项目</th>
            <th style="text-align:left;padding:8px 10px">标题</th>
            <th style="text-align:left;padding:8px 10px">状态</th>
            <th style="text-align:left;padding:8px 10px">经办人</th>
            <th style="text-align:left;padding:8px 10px">截止日</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="t in summary!.relatedTasks" :key="t.key" style="border-top:1px solid #f0f1f2;font-size:13px">
            <td :title="t.key" style="padding:8px 10px">
              <a :href="apiClient.browseUrl(t.key)" target="_blank" style="color:#1a73e8;text-decoration:none">{{ t.key }}</a>
            </td>
            <td :title="t.project" style="padding:8px 10px">{{ t.project }}</td>
            <td :title="t.summary" style="padding:8px 10px">{{ t.summary }}</td>
            <td :title="t.status" style="padding:8px 10px">
              <span :style="{color: t.statusCategory==='done' ? '#15803d' : '#374151'}">{{ t.status }}</span>
            </td>
            <td :title="t.assignee || '-'" style="padding:8px 10px">{{ t.assignee || '-' }}</td>
            <td :title="t.duedate || '-'" style="padding:8px 10px">{{ t.duedate || '-' }}</td>
          </tr>
        </tbody>
      </table>
    </section>

    <section>
      <h3 style="font-size:16px">★ 重点关注（{{ summary?.focusCount ?? 0 }}）</h3>
      <div v-if="!summary?.focusCount" style="color:#9ca3af;font-size:13px;background:#fff;border:1px solid #e5e6eb;border-radius:8px;padding:16px">
        暂无重点关注任务。去「周计划」页给任务打 ★，这里会聚合展示实时状态。
      </div>
      <table v-else style="width:100%;border-collapse:collapse;background:#fff;border:1px solid #fcd34d;border-radius:8px;overflow:hidden">
        <thead style="background:#fffbeb;color:#b45309;font-size:12px">
          <tr>
            <th style="text-align:left;padding:8px 10px">Key</th>
            <th style="text-align:left;padding:8px 10px">标题</th>
            <th style="text-align:left;padding:8px 10px">状态</th>
            <th style="text-align:left;padding:8px 10px">截止日</th>
            <th style="text-align:left;padding:8px 10px">所属Sprint</th>
            <th style="text-align:left;padding:8px 10px">操作</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="t in summary!.focusTasks" :key="t.key" style="border-top:1px solid #f0f1f2;font-size:13px">
            <td :title="t.key" style="padding:8px 10px">
              <a :href="apiClient.browseUrl(t.key)" target="_blank" style="color:#1a73e8;text-decoration:none">{{ t.key }}</a>
            </td>
            <td :title="t.summary" style="padding:8px 10px">{{ t.summary }}</td>
            <td :title="t.status" style="padding:8px 10px">
              <span :style="{color: t.statusCategory==='done' ? '#15803d' : '#374151'}">{{ t.status }}</span>
            </td>
            <td :title="t.duedate || '-'" :style="{padding:'8px 10px', color: t.overdue ? '#b91c1c' : '#374151', fontWeight: t.overdue ? 600 : 400}">
              {{ t.duedate || '-' }}<span v-if="t.overdue" style="margin-left:4px;font-size:12px">已逾期</span>
            </td>
            <td :title="String(t.sprintId)" style="padding:8px 10px">{{ t.sprintId }}</td>
            <td style="padding:8px 10px">
              <button @click="removeFocus(t.key)" style="border:none;background:none;cursor:pointer;color:#d97706;font-size:14px" title="取消关注">★</button>
            </td>
          </tr>
        </tbody>
      </table>
    </section>
  </div>
</template>
