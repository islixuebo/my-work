<script setup lang="ts">
import { ref, computed, onMounted } from 'vue'
import { apiClient } from '../api/client'
import type { Issue, Sprint } from '../types'

const sprintName = ref('')
const sprintId = ref<number | null>(null)
const issues = ref<Issue[]>([])
const loading = ref(false)
const error = ref('')

const filterType = ref('')
const filterStatus = ref('')
const onlyFocus = ref(false)
const searchText = ref('')
const focusSet = ref<Set<string>>(new Set())

const typeOptions = computed(() => [...new Set(issues.value.map(i => i.type))].filter(Boolean).sort())
const statusOptions = computed(() => [...new Set(issues.value.map(i => i.status))].filter(Boolean).sort())

const filteredIssues = computed(() => issues.value.filter(i =>
  (!filterType.value || i.type === filterType.value) &&
  (!filterStatus.value || i.status === filterStatus.value) &&
  (!onlyFocus.value || focusSet.value.has(i.key)) &&
  (!searchText.value || i.summary.toLowerCase().includes(searchText.value.toLowerCase()) || i.key.toLowerCase().includes(searchText.value.toLowerCase()))
))

const epicGroups = computed(() => {
  const m = new Map<string, Issue[]>()
  for (const i of filteredIssues.value) {
    const epic = i.epicKey || '未关联数字化项目'
    if (!m.has(epic)) m.set(epic, [])
    m.get(epic)!.push(i)
  }
  return [...m.entries()]
    .map(([epic, items]) => ({ epic, items }))
    .sort((a, b) => b.items.length - a.items.length)
})

async function toggleFocus(key: string) {
  const next = new Set(focusSet.value)
  const had = next.has(key)
  if (had) next.delete(key)
  else next.add(key)
  focusSet.value = next
  try {
    if (had) await apiClient.removeFocus(key)
    else await apiClient.setFocus(key)
  } catch (e: any) {
    const revert = new Set(focusSet.value)
    if (had) revert.add(key); else revert.delete(key)
    focusSet.value = revert
    error.value = '关注标记保存失败：' + e.message
  }
}

const WEEKDAYS = ['周日', '周一', '周二', '周三', '周四', '周五', '周六']
function fmtDate(iso: string): string {
  if (!iso || iso.length < 10) return iso || ''
  const day = new Date(iso.slice(0, 10) + 'T00:00:00Z').getUTCDay()
  return `${iso.slice(0, 10)}（${WEEKDAYS[day]}）`
}

async function load() {
  loading.value = true
  error.value = ''
  try {
    try { await apiClient.syncIssues() } catch { /* 同步失败降级用快照 */ }
    try { focusSet.value = new Set(await apiClient.listFocus()) } catch { /* ignore */ }
    const sprints: Sprint[] = await apiClient.getSprints()
    const cur = sprints.find(s => s.isCurrent) || sprints[0]
    if (!cur) return
    sprintId.value = cur.id
    sprintName.value = `${cur.name}（${fmtDate(cur.startDate)} ~ ${fmtDate(cur.endDate)}）`
    issues.value = await apiClient.getIssues(cur.id)
  } catch (e: any) {
    error.value = e.message
  } finally {
    loading.value = false
  }
}

onMounted(load)
</script>

<template>
  <div style="max-width:1180px;margin:0 auto;padding:24px">
    <div v-if="error" style="background:#fef2f2;color:#b91c1c;border:1px solid #fecaca;padding:10px 14px;border-radius:8px;margin-bottom:16px">{{ error }}</div>

    <h2 style="margin-top:0;font-size:20px">数字化项目</h2>
    <div v-if="sprintName" style="color:#6b7280;font-size:14px;margin-bottom:16px">
      当前周：<b style="color:#1f2329">{{ sprintName }}</b>
      <button :disabled="loading" @click="load" style="margin-left:10px;padding:4px 12px;border:1px solid #d1d5db;background:#fff;border-radius:6px;cursor:pointer;font-size:12px">
        {{ loading ? '同步中…' : '刷新' }}
      </button>
    </div>

    <div style="display:flex;gap:10px;flex-wrap:wrap;align-items:center;margin-bottom:14px;background:#fff;border:1px solid #e5e6eb;border-radius:8px;padding:10px 14px">
      <select v-model="filterType" style="padding:6px 10px;border:1px solid #d1d5db;border-radius:6px;font-size:13px">
        <option value="">全部类型</option>
        <option v-for="t in typeOptions" :key="t" :value="t">{{ t }}</option>
      </select>
      <select v-model="filterStatus" style="padding:6px 10px;border:1px solid #d1d5db;border-radius:6px;font-size:13px">
        <option value="">全部状态</option>
        <option v-for="s in statusOptions" :key="s" :value="s">{{ s }}</option>
      </select>
      <label style="font-size:13px;color:#374151;display:flex;align-items:center;gap:4px;cursor:pointer">
        <input type="checkbox" v-model="onlyFocus" />只看关注
      </label>
      <input
        v-model="searchText"
        placeholder="搜索 Key 或标题…"
        style="flex:1;min-width:180px;padding:6px 10px;border:1px solid #d1d5db;border-radius:6px;font-size:13px"
      />
      <span v-if="filterType || filterStatus || onlyFocus || searchText" style="font-size:12px;color:#9ca3af;cursor:pointer" @click="filterType='';filterStatus='';onlyFocus=false;searchText=''">清除</span>
    </div>

    <div v-if="!epicGroups.length" style="color:#9ca3af;font-size:13px;background:#fff;border:1px solid #e5e6eb;border-radius:8px;padding:16px">
      {{ loading ? '加载中…' : '当前周无匹配任务。' }}
    </div>
    <div v-for="grp in epicGroups" :key="grp.epic" style="margin-bottom:18px">
      <h3 style="font-size:15px;margin:0 0 6px;color:#1a73e8">{{ grp.epic }}<span style="color:#9ca3af;font-weight:400;font-size:12px;margin-left:8px">{{ grp.items.length }} 条</span></h3>
      <table style="width:100%;border-collapse:collapse;background:#fff;border:1px solid #e5e6eb;border-radius:8px;overflow:hidden">
        <thead style="background:#fafafa;color:#6b7280;font-size:12px">
          <tr>
            <th style="text-align:left;padding:8px 10px">Key</th>
            <th style="text-align:left;padding:8px 10px">标题</th>
            <th style="text-align:left;padding:8px 10px">类型</th>
            <th style="text-align:left;padding:8px 10px">状态</th>
            <th style="text-align:left;padding:8px 10px">截止日</th>
            <th style="text-align:left;padding:8px 10px">关注</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="it in grp.items" :key="it.key" style="border-top:1px solid #f0f1f2;font-size:13px">
            <td style="padding:8px 10px"><a :href="apiClient.browseUrl(it.key)" target="_blank" style="color:#1a73e8;text-decoration:none">{{ it.key }}</a></td>
            <td style="padding:8px 10px">{{ it.summary }}</td>
            <td style="padding:8px 10px">{{ it.type }}</td>
            <td style="padding:8px 10px">
              <span :style="{color: it.statusCategory==='done' ? '#15803d' : '#374151'}">{{ it.status }}</span>
            </td>
            <td style="padding:8px 10px">{{ it.duedate || '-' }}</td>
            <td style="padding:8px 10px">
              <button @click="toggleFocus(it.key)" style="border:none;background:none;cursor:pointer;color:#d97706;font-size:14px">
                {{ focusSet.has(it.key) ? '★' : '☆' }}
              </button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </div>
</template>
