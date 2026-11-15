<script setup lang="ts">
import { ref, watch } from 'vue'
import { apiClient } from '../api/client'
import type { Issue, TransitionInfo } from '../types'

const props = defineProps<{ issue: Issue | null }>()
const emit = defineEmits<{ closed: [updated: Issue | null] }>()

const open = ref(false)
const busy = ref(false)
const error = ref('')
const transitions = ref<TransitionInfo[]>([])

const form = ref({
  summary: '',
  status: '',
  assignee: '',
  duedate: '',
  priority: ''
})

watch(() => props.issue, async (i) => {
  open.value = !!i
  error.value = ''
  transitions.value = []
  if (i) {
    form.value = {
      summary: i.summary,
      status: i.status,
      assignee: i.assignee || '',
      duedate: i.duedate || '',
      priority: i.priority || ''
    }
    try { transitions.value = await apiClient.getTransitions(i.key) } catch { /* 状态下拉不可用时仅编辑字段 */ }
  }
})

async function save() {
  if (!props.issue) return
  busy.value = true
  error.value = ''
  try {
    const i = props.issue
    const body: Record<string, string> = {}
    if (form.value.summary !== i.summary) body.summary = form.value.summary
    if (form.value.assignee !== (i.assignee || '')) body.assignee = form.value.assignee
    if (form.value.duedate !== (i.duedate || '')) body.duedate = form.value.duedate
    if (form.value.priority !== (i.priority || '')) body.priority = form.value.priority
    if (form.value.status !== i.status) body.status = form.value.status
    if (!Object.keys(body).length) {
      emit('closed', null)
      return
    }
    const r = await apiClient.updateIssue(i.key, body)
    emit('closed', r.issue)
  } catch (e: any) {
    error.value = e.message
  } finally {
    busy.value = false
  }
}

function close(updated: Issue | null) {
  open.value = false
  emit('closed', updated)
}
</script>

<template>
  <div v-if="open" style="position:fixed;inset:0;background:rgba(0,0,0,.35);z-index:100;display:flex;align-items:center;justify-content:center" @click.self="close(null)">
    <div style="background:#fff;border-radius:12px;padding:22px;width:460px;max-width:92vw;box-shadow:0 8px 30px rgba(0,0,0,.2)">
      <h3 style="margin:0 0 4px;font-size:16px">编辑任务 <span style="color:#1a73e8">{{ issue?.key }}</span></h3>
      <p style="margin:0 0 14px;color:#9ca3af;font-size:12px">保存后直接反传 JIRA，并刷新本地快照</p>

      <div style="display:flex;flex-direction:column;gap:12px">
        <label style="font-size:13px;color:#374151">
          标题
          <input v-model="form.summary" style="display:block;width:100%;margin-top:4px;padding:7px 10px;border:1px solid #d1d5db;border-radius:6px;font-size:13px" />
        </label>
        <div style="display:flex;gap:10px">
          <label style="font-size:13px;color:#374151;flex:1">
            状态
            <select v-model="form.status" style="display:block;width:100%;margin-top:4px;padding:7px 10px;border:1px solid #d1d5db;border-radius:6px;font-size:13px">
              <option :value="issue?.status">{{ issue?.status }}（当前）</option>
              <option v-for="t in transitions" :key="t.id" :value="t.toStatus">{{ t.toStatus }}（流转：{{ t.name }}）</option>
            </select>
          </label>
          <label style="font-size:13px;color:#374151;flex:1">
            优先级
            <input v-model="form.priority" style="display:block;width:100%;margin-top:4px;padding:7px 10px;border:1px solid #d1d5db;border-radius:6px;font-size:13px" />
          </label>
        </div>
        <div style="display:flex;gap:10px">
          <label style="font-size:13px;color:#374151;flex:1">
            经办人（显示名）
            <input v-model="form.assignee" style="display:block;width:100%;margin-top:4px;padding:7px 10px;border:1px solid #d1d5db;border-radius:6px;font-size:13px" />
          </label>
          <label style="font-size:13px;color:#374151;flex:1">
            截止日
            <input v-model="form.duedate" placeholder="yyyy-mm-dd，留空清除" style="display:block;width:100%;margin-top:4px;padding:7px 10px;border:1px solid #d1d5db;border-radius:6px;font-size:13px" />
          </label>
        </div>
      </div>

      <div v-if="error" style="margin-top:12px;background:#fef2f2;color:#b91c1c;border:1px solid #fecaca;padding:8px 12px;border-radius:8px;font-size:13px">{{ error }}</div>

      <div style="margin-top:18px;display:flex;gap:10px;justify-content:flex-end">
        <button :disabled="busy" @click="close(null)" style="padding:7px 16px;border:1px solid #d1d5db;background:#fff;border-radius:6px;cursor:pointer;font-size:13px">取消</button>
        <button :disabled="busy" @click="save" style="padding:7px 20px;border:none;background:#1a73e8;color:#fff;border-radius:6px;cursor:pointer;font-size:13px">
          {{ busy ? '保存中…' : '保存并反传 JIRA' }}
        </button>
      </div>
    </div>
  </div>
</template>
