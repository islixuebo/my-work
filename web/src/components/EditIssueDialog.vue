<script setup lang="ts">
import { ref, watch } from 'vue'
import { apiClient } from '../api/client'
import type { Issue, TransitionInfo } from '../types'

const props = defineProps<{ issue: Issue | null }>()
const emit = defineEmits<{ closed: [updated: Issue | null] }>()

const open = ref(false)
const busy = ref(false)
const error = ref('')
const done = ref(false)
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
  done.value = false
  transitions.value = []
  if (i) {
    form.value = {
      summary: i.summary,
      status: i.status || '',
      assignee: i.assignee || '',
      duedate: i.duedate || '',
      priority: i.priority || ''
    }
    try { transitions.value = await apiClient.getTransitions(i.key) } catch { /* 状态下拉不可用时仅编辑字段 */ }
  }
})

const dirty = ref(false)
watch(form, () => { dirty.value = true }, { deep: true })

function statusChanged(): boolean {
  return form.value.status !== (props.issue?.status || '')
}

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
    if (statusChanged()) body.status = form.value.status
    if (!Object.keys(body).length) {
      emit('closed', null)
      return
    }
    const r = await apiClient.updateIssue(i.key, body)
    done.value = true
    if (r.issue) {
      setTimeout(() => emit('closed', r.issue), 600)
    } else {
      setTimeout(() => emit('closed', null), 900)
    }
  } catch (e: any) {
    error.value = e.message
  } finally {
    busy.value = false
  }
}

function close(updated: Issue | null) {
  if (busy.value) return
  open.value = false
  emit('closed', updated)
}
</script>

<template>
  <transition name="fade">
    <div v-if="open" class="mask" @click.self="close(null)">
      <div class="dialog">
        <div class="head">
          <div style="display:flex;align-items:center;gap:10px;min-width:0">
            <span class="icon">✎</span>
            <div style="min-width:0">
              <div class="title">编辑任务</div>
              <a v-if="issue" class="key" :href="apiClient.browseUrl(issue.key)" target="_blank">{{ issue.key }}</a>
            </div>
          </div>
          <span v-if="issue" class="badge">{{ issue.status || '—' }}</span>
          <button class="x" @click="close(null)">×</button>
        </div>

        <div class="body">
          <template v-if="!done">
            <div class="row full">
              <label>标题</label>
              <input v-model="form.summary" class="inp" />
            </div>
            <div class="row">
              <label>状态流转</label>
              <select v-model="form.status" class="inp">
                <option :value="issue?.status || ''">{{ issue?.status || '当前状态' }}</option>
                <option v-for="t in transitions" :key="t.id" :value="t.toStatus">
                  {{ t.toStatus }}（{{ t.name }}）
                </option>
              </select>
              <p v-if="statusChanged()" class="hint warn">状态将流转为「{{ form.status }}」</p>
            </div>
            <div class="row">
              <label>优先级</label>
              <input v-model="form.priority" class="inp" />
            </div>
            <div class="row">
              <label>经办人</label>
              <input v-model="form.assignee" class="inp" placeholder="显示名，如：李雪波" />
            </div>
            <div class="row">
              <label>截止日</label>
              <input v-model="form.duedate" class="inp" placeholder="yyyy-mm-dd，清空即清除" />
            </div>
          </template>

          <div v-else class="ok">
            <span class="okIcon">✓</span> 已反传 JIRA，快照已同步
          </div>

          <div v-if="error" class="err">{{ error }}</div>
        </div>

        <div class="foot">
          <button class="btn ghost" :disabled="busy" @click="close(null)">取消</button>
          <button v-if="!done" class="btn primary" :disabled="busy" @click="save">
            {{ busy ? '保存中…' : '保存并反传 JIRA' }}
          </button>
        </div>
      </div>
    </div>
  </transition>
</template>

<style scoped>
.fade-enter-active, .fade-leave-active { transition: opacity .15s ease; }
.fade-enter-from, .fade-leave-to { opacity: 0; }

.mask {
  position: fixed; inset: 0; z-index: 100;
  background: rgba(15, 23, 42, .45);
  display: flex; align-items: center; justify-content: center;
}
.dialog {
  width: 520px; max-width: 94vw; max-height: 86vh; overflow: auto;
  background: #fff; border-radius: 14px;
  box-shadow: 0 12px 40px rgba(15, 23, 42, .28);
  animation: pop .16s ease;
}
@keyframes pop { from { transform: scale(.96); opacity: .6; } to { transform: scale(1); opacity: 1; } }

.head {
  display: flex; align-items: center; gap: 12px;
  padding: 14px 20px; border-bottom: 1px solid #eef0f3; background: #f8fafc;
}
.icon {
  width: 34px; height: 34px; border-radius: 9px; flex-shrink: 0;
  background: #e8f0fe; color: #1a73e8; font-size: 16px;
  display: flex; align-items: center; justify-content: center;
}
.title { font-size: 15px; font-weight: 600; color: #1f2329; }
.key { font-size: 12px; color: #1a73e8; text-decoration: none; }
.key:hover { text-decoration: underline; }
.badge {
  margin-left: auto; padding: 3px 10px; border-radius: 999px; flex-shrink: 0;
  background: #fff7ed; color: #b45309; font-size: 12px; border: 1px solid #fed7aa;
}
.x {
  border: none; background: none; cursor: pointer; flex-shrink: 0;
  font-size: 18px; color: #9ca3af; padding: 2px 6px; border-radius: 6px;
}
.x:hover { background: #eef0f3; color: #374151; }

.body { padding: 18px 20px; display: grid; grid-template-columns: 1fr 1fr; gap: 14px; }
.row { display: flex; flex-direction: column; }
.row.full { grid-column: 1 / -1; }
.row label { font-size: 12px; color: #6b7280; margin-bottom: 5px; }
.inp {
  width: 100%; box-sizing: border-box;
  padding: 8px 11px; border: 1px solid #d8dce3; border-radius: 8px;
  font-size: 13px; color: #1f2329; background: #fff;
  transition: border-color .12s, box-shadow .12s;
}
.inp:focus { outline: none; border-color: #1a73e8; box-shadow: 0 0 0 3px rgba(26, 115, 232, .12); }
.hint { margin: 5px 0 0; font-size: 12px; }
.hint.warn { color: #b45309; }

.ok {
  grid-column: 1 / -1; display: flex; align-items: center; gap: 10px;
  padding: 14px; border-radius: 10px; font-size: 14px; font-weight: 500;
  background: #f0fdf4; color: #15803d; border: 1px solid #bbf7d0;
}
.okIcon {
  width: 24px; height: 24px; border-radius: 50%; flex-shrink: 0;
  background: #15803d; color: #fff; font-size: 13px;
  display: flex; align-items: center; justify-content: center;
}
.err {
  grid-column: 1 / -1;
  padding: 10px 12px; border-radius: 8px; font-size: 13px;
  background: #fef2f2; color: #b91c1c; border: 1px solid #fecaca;
}

.foot {
  display: flex; justify-content: flex-end; gap: 10px;
  padding: 14px 20px; border-top: 1px solid #eef0f3; background: #fafbfc;
}
.btn { padding: 8px 18px; border-radius: 8px; cursor: pointer; font-size: 13px; }
.btn:disabled { opacity: .6; cursor: not-allowed; }
.btn.ghost { border: 1px solid #d8dce3; background: #fff; color: #374151; }
.btn.ghost:hover { background: #f5f6f8; }
.btn.primary { border: none; background: #1a73e8; color: #fff; }
.btn.primary:hover:not(:disabled) { background: #1765cc; }
</style>
