<script setup lang="ts">
import { ref, watch, computed, onUnmounted } from 'vue'
import { apiClient } from '../api/client'
import type { Issue, TransitionInfo, Meeting } from '../types'

let searchTimer: ReturnType<typeof setTimeout> | null = null
function debounce(fn: () => void, ms: number) {
  if (searchTimer) clearTimeout(searchTimer)
  searchTimer = setTimeout(fn, ms)
}

const props = defineProps<{ issue: Issue | null }>()
const emit = defineEmits<{ closed: [updated: Issue | null] }>()

const open = ref(false)
const busy = ref(false)
const error = ref('')
const done = ref(false)
const transitions = ref<TransitionInfo[]>([])
const priorities = ref<{ id: string; name: string }[]>([])
const assignees = ref<{ name: string; displayName: string }[]>([])
const detail = ref<any>(null)

// 任务关联的会议纪要
const linkedMeetings = ref<Meeting[]>([])
const allMeetings = ref<Meeting[]>([])
const selectedMeetingId = ref('')
const linkBusy = ref(false)
const linkErr = ref('')
const availableMeetings = computed(() => {
  const linked = new Set(linkedMeetings.value.map(m => m.id))
  return allMeetings.value.filter(m => !linked.has(m.id))
})

let linkedToken = 0
async function loadLinkedMeetings(key: string) {
  const token = ++linkedToken
  try {
    const v = await apiClient.getIssueMeetings(key)
    if (token === linkedToken && props.issue?.key === key) linkedMeetings.value = v
  } catch {
    if (token === linkedToken && props.issue?.key === key) linkedMeetings.value = []
  }
}
async function linkMeeting() {
  if (!props.issue || !selectedMeetingId.value) return
  linkBusy.value = true
  linkErr.value = ''
  try {
    await apiClient.linkIssueMeeting(props.issue.key, selectedMeetingId.value)
    selectedMeetingId.value = ''
    await loadLinkedMeetings(props.issue.key)
  } catch (e: any) {
    linkErr.value = '关联失败：' + e.message
  } finally {
    linkBusy.value = false
  }
}
async function unlinkMeeting(id: string) {
  if (!props.issue) return
  linkBusy.value = true
  linkErr.value = ''
  try {
    await apiClient.unlinkIssueMeeting(props.issue.key, id)
    await loadLinkedMeetings(props.issue.key)
  } catch (e: any) {
    linkErr.value = '移除失败：' + e.message
  } finally {
    linkBusy.value = false
  }
}

// 优先级是全局列表，跨打开缓存避免重复请求
let prioritiesCache: { id: string; name: string }[] | null = null

const form = ref({
  summary: '',
  status: '',
  assignee: '',
  duedate: '',
  priority: ''
})

let loadToken = 0
watch(() => props.issue, async (i) => {
  const token = ++loadToken
  const fresh = () => token === loadToken && props.issue?.key === i?.key
  open.value = !!i
  error.value = ''
  done.value = false
  transitions.value = []
  assignees.value = []
  detail.value = null
  linkedMeetings.value = []
  allMeetings.value = []
  selectedMeetingId.value = ''
  linkErr.value = ''
  if (i) {
    form.value = {
      summary: i.summary,
      status: i.status || '',
      assignee: i.assignee || '',
      duedate: i.duedate || '',
      priority: i.priority || ''
    }
    // 详情（读大表，含 raw 提取的创建/更新/描述）
    try { const v = await apiClient.getIssue(i.key); if (fresh()) detail.value = v } catch { /* 详情缺失不阻塞编辑 */ }
    try { const v = await apiClient.getTransitions(i.key); if (fresh()) transitions.value = v } catch { /* 失败降级：仅当前状态 */ }
    if (prioritiesCache) priorities.value = prioritiesCache
    else {
      try { const v = await apiClient.getJiraPriorities(); if (fresh()) priorities.value = prioritiesCache = v } catch { /* 降级文本输入 */ }
    }
    try { const v = await apiClient.getAssignableUsers(i.key, i.assignee || ''); if (fresh()) assignees.value = v } catch { /* 降级文本输入 */ }
    if (!fresh()) return
    await loadLinkedMeetings(i.key)
    if (!fresh()) return
    try { const v = await apiClient.listMeetings(); if (fresh()) allMeetings.value = v } catch { /* 会议列表缺失不阻塞 */ }
  }
})

const dirty = ref(false)
watch(form, () => { dirty.value = true }, { deep: true })

function statusChanged(): boolean {
  return form.value.status !== (props.issue?.status || '')
}

function fmtTs(s: string): string {
  if (!s) return '-'
  // JIRA Server: 2026-10-17T16:06:34.000+0800 → 2026-10-17 16:06
  const m = s.match(/^(\d{4}-\d{2}-\d{2})T(\d{2}:\d{2})/)
  return m ? `${m[1]} ${m[2]}` : s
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
    const updated = r.issue || null
    closeTimer = setTimeout(() => {
      closeTimer = null
      emit('closed', updated)
    }, r.issue ? 600 : 900)
  } catch (e: any) {
    error.value = e.message
  } finally {
    busy.value = false
  }
}

let closeTimer: ReturnType<typeof setTimeout> | null = null
function cancelCloseTimer() {
  if (closeTimer) { clearTimeout(closeTimer); closeTimer = null }
}
function close(updated: Issue | null) {
  if (busy.value) return
  cancelCloseTimer()
  open.value = false
  emit('closed', updated)
}
onUnmounted(cancelCloseTimer)

const assigneeFocused = ref(false)
const assigneeSearching = ref(false)
// 建议列表 Teleport 到 body + fixed 定位，避免被弹窗滚动区裁切
const sugStyle = ref<Record<string, string>>({})
const assigneeInput = ref<HTMLInputElement | null>(null)
function updateSugPos() {
  const el = assigneeInput.value
  if (!el) return
  const r = el.getBoundingClientRect()
  const listH = 210
  const below = window.innerHeight - r.bottom
  const openUp = below < listH + 8 && r.top > listH + 8
  sugStyle.value = {
    position: 'fixed',
    left: r.left + 'px',
    width: r.width + 'px',
    ...(openUp
      ? { bottom: (window.innerHeight - r.top + 4) + 'px' }
      : { top: (r.bottom + 4) + 'px' })
  }
}
let assigneeToken = 0
async function searchAssigneeNow() {
  if (!props.issue) return
  const key = props.issue.key
  const q = form.value.assignee.trim()
  const token = ++assigneeToken
  assigneeSearching.value = true
  try {
    const v = await apiClient.getAssignableUsers(key, q)
    if (token === assigneeToken && props.issue?.key === key) assignees.value = v
  } catch { /* 保留原列表 */ }
  await new Promise(r => setTimeout(r))
  if (token !== assigneeToken || props.issue?.key !== key) return
  assigneeSearching.value = false
  updateSugPos()
}
function searchAssignee() {
  const q = form.value.assignee.trim()
  if (!q) { // 清空输入时收起列表
    assigneeFocused.value = false
    return
  }
  debounce(searchAssigneeNow, 350)
}
function onAssigneeFocus() {
  if (!form.value.assignee.trim()) return // 空输入不弹无关列表
  assigneeFocused.value = true
  updateSugPos()
  searchAssigneeNow()
}
function pickAssignee(displayName: string) {
  form.value.assignee = displayName
  assigneeFocused.value = false
}
function onAssigneeBlur() {
  setTimeout(() => { assigneeFocused.value = false }, 150)
}

// 建议列表 fixed 定位需随窗口滚动/缩放刷新
function onViewportChange() {
  if (assigneeFocused.value) updateSugPos()
}
window.addEventListener('scroll', onViewportChange, true)
window.addEventListener('resize', onViewportChange)
onUnmounted(() => {
  window.removeEventListener('scroll', onViewportChange, true)
  window.removeEventListener('resize', onViewportChange)
  if (searchTimer) clearTimeout(searchTimer)
})
</script>

<template>
  <transition name="fade">
    <div v-if="open" class="mask" @click.self="close(null)">
      <div class="dialog">
        <div class="head">
          <div style="display:flex;align-items:center;gap:10px;min-width:0">
            <span class="icon">✎</span>
            <div style="min-width:0">
              <div class="title">任务详情</div>
              <a v-if="issue" class="key" :href="apiClient.browseUrl(issue.key)" target="_blank">{{ issue.key }}</a>
            </div>
          </div>
          <span v-if="issue" class="badge">{{ issue.status || '—' }}</span>
          <button class="x" @click="close(null)">×</button>
        </div>

        <div class="body" @scroll="updateSugPos">
          <!-- 详情信息（读大表） -->
          <div v-if="detail" class="detail">
            <div class="facts">
              <div class="fact"><span class="fk">类型</span><span class="fv">{{ detail.type || '-' }}</span></div>
              <div class="fact"><span class="fk">系统</span><span class="fv">{{ detail.system || '-' }}</span></div>
              <div class="fact"><span class="fk">所属项目</span><span class="fv">{{ detail.epicKey || detail.project }}</span></div>
              <div class="fact"><span class="fk">报告人</span><span class="fv">{{ detail.reporter || '-' }}</span></div>
              <div class="fact"><span class="fk">创建</span><span class="fv">{{ detail.creator || '-' }} · {{ fmtTs(detail.created) }}</span></div>
              <div class="fact"><span class="fk">更新</span><span class="fv">{{ fmtTs(detail.updated) }}</span></div>
            </div>
            <div v-if="detail.description" class="desc">
              <div class="fk" style="margin-bottom:4px">描述</div>
              <div class="descText">{{ detail.description }}</div>
            </div>
          </div>

          <!-- 关联会议纪要（独立于 JIRA 保存，即时生效） -->
          <div class="linkSec">
            <div class="lkHead">关联会议纪要 <span class="sepTip">与会议管理双向关联，操作即时生效</span></div>
            <div v-if="linkedMeetings.length" class="lkList">
              <div v-for="m in linkedMeetings" :key="m.id" class="lkItem">
                <span class="lkTitle" :title="m.title">{{ m.title || '（无主题）' }}</span>
                <span class="lkTime">{{ m.metAt ? m.metAt.replace('T', ' ') : '-' }}</span>
                <button class="lkDel" :disabled="linkBusy" title="移除关联" @click="unlinkMeeting(m.id)">移除</button>
              </div>
            </div>
            <div v-else class="lkEmpty">暂无关联会议</div>
            <div class="lkAdd">
              <select v-model="selectedMeetingId" class="inp" :disabled="linkBusy">
                <option value="">选择会议纪要进行关联…</option>
                <option v-for="m in availableMeetings" :key="m.id" :value="m.id">{{ m.title || '（无主题）' }} · {{ m.metAt ? m.metAt.replace('T', ' ') : '-' }}</option>
              </select>
              <button class="btn ghost" :disabled="linkBusy || !selectedMeetingId" @click="linkMeeting">{{ linkBusy ? '处理中…' : '添加关联' }}</button>
            </div>
            <div v-if="linkErr" class="hint warn">{{ linkErr }}</div>
          </div>

          <div class="sep">编辑 <span class="sepTip">以下改动保存后反传 JIRA</span></div>

          <template v-if="!done">
            <div class="row full">
              <label>标题</label>
              <input v-model="form.summary" class="inp" />
            </div>
            <div class="row">
              <label>状态流转（JIRA 可用流转）</label>
              <select v-model="form.status" class="inp">
                <option :value="issue?.status || ''">{{ issue?.status || '当前状态' }}</option>
                <option v-for="t in transitions" :key="t.id" :value="t.toStatus">
                  {{ t.toStatus }}（{{ t.name }}）
                </option>
              </select>
              <p v-if="statusChanged()" class="hint warn">状态将流转为「{{ form.status }}」</p>
            </div>
            <div class="row">
              <label>优先级（JIRA 选项）</label>
              <select v-if="priorities.length" v-model="form.priority" class="inp">
                <option v-if="!priorities.some(p => p.name === form.priority)" :value="form.priority">{{ form.priority || '—' }}</option>
                <option v-for="p in priorities" :key="p.id" :value="p.name">{{ p.name }}</option>
              </select>
              <input v-else v-model="form.priority" class="inp" />
            </div>
            <div class="row" style="position:relative">
              <label>经办人（输入即搜 JIRA 用户）</label>
              <input
                ref="assigneeInput"
                v-model="form.assignee"
                class="inp"
                placeholder="输入名字搜索，如：李雪波"
                @input="searchAssignee(); assigneeFocused = !!form.assignee.trim(); updateSugPos()"
                @focus="onAssigneeFocus()"
                @blur="onAssigneeBlur()"
              />
              <span v-if="assigneeSearching" class="searching">搜索中…</span>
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

  <!-- 经办人建议列表：Teleport 到 body + fixed，避免被弹窗滚动区裁切 -->
  <Teleport to="body">
    <div v-if="open && assigneeFocused && form.assignee.trim()" class="sug" :style="sugStyle">
      <div
        v-for="u in assignees"
        :key="u.name"
        class="sugItem"
        @mousedown.prevent="pickAssignee(u.displayName)"
      >{{ u.displayName }}<span class="sugName">{{ u.name }}</span></div>
      <div v-if="!assignees.length && !assigneeSearching" class="sugItem none">无匹配用户</div>
    </div>
  </Teleport>
</template>

<style scoped>
.fade-enter-active, .fade-leave-active { transition: opacity .15s ease; }
.fade-enter-from, .fade-leave-to { opacity: 0; }

.mask {
  position: fixed; inset: 0; z-index: 100;
  background: rgba(0,0,0, .4);
  display: flex; align-items: center; justify-content: center;
}
.dialog {
  width: min(560px, 92vw); height: min(86vh, 720px);
  background: #FFFFFF; border-radius: 8px;
  box-shadow: 0 8px 16px rgba(0,0,0, .14), 0 0 2px rgba(0,0,0, .12);
  animation: pop .15s cubic-bezier(0.33,0,0.67,1);
  display: flex; flex-direction: column; overflow: hidden;
}
@keyframes pop { from { transform: scale(.98); opacity: .6; } to { transform: scale(1); opacity: 1; } }

.head {
  display: flex; align-items: center; gap: 12px; flex-shrink: 0;
  padding: 14px 20px; border-bottom: 1px solid #E0E0E0; background: #F5F5F5;
}
.icon {
  width: 34px; height: 34px; border-radius: 4px; flex-shrink: 0;
  background: #F5F5F5; color: #0F6CBD; font-size:14px;
  display: flex; align-items: center; justify-content: center;
}
.title { font-size:14px; font-weight: 600; color: #242424; }
.key { font-size:11px; color: #0F6CBD; text-decoration: none; }
.key:hover { text-decoration: underline; }
.badge {
  margin-left: auto; padding: 3px 10px; border-radius: 999px; flex-shrink: 0;
  background: #FFF8F0; color: #BC4B00; font-size:11px; border: 1px solid #F8D8C0;
}
.x {
  border: none; background: none; cursor: pointer; flex-shrink: 0;
  font-size:14px; color: #BDBDBD; padding: 2px 6px; border-radius:4px;
}
.x:hover { background: #F5F5F5; color: #242424; }

.body { flex: 1; overflow: auto; padding: 16px 20px; display: grid; grid-template-columns: 1fr 1fr; gap: 14px; align-content: start; }
.row { display: flex; flex-direction: column; }
.row.full { grid-column: 1 / -1; }
.row label { font-size:11px; color: #616161; margin-bottom: 5px; }
.inp {
  width: 100%; box-sizing: border-box;
  padding: 8px 11px; border: 1px solid #D1D1D1; border-radius: 8px;
  font-size:12px; color: #242424; background: #FFFFFF;
  transition: border-color .12s, box-shadow .12s;
}
.inp:focus { outline: none; }
.hint { margin: 5px 0 0; font-size:11px; }
.hint.warn { color: #BC4B00; }

/* 详情信息区 */
.detail { grid-column: 1 / -1; background: #F5F5F5; border: 1px solid #F5F5F5; border-radius:8px; padding: 14px 16px; }
.facts { display: grid; grid-template-columns: 1fr 1fr; gap: 8px 18px; }
.fact { display: flex; gap: 8px; font-size:12px; min-width: 0; }
.fk { color: #616161; flex-shrink: 0; }
.fv { color: #242424; word-break: break-all; }
.desc { margin-top: 10px; }
.descText {
  white-space: pre-wrap; word-break: break-word; font-size:12px; line-height: 1.6;
  color: #242424; background: #FFFFFF; border: 1px solid #F5F5F5; border-radius: 8px; padding: 10px 12px;
  max-height: 140px; overflow: auto;
}

/* 关联会议纪要区 */
.linkSec {
  grid-column: 1 / -1; background: #F5F5F5; border: 1px solid #F5F5F5;
  border-radius:8px; padding: 12px 14px;
}
.lkHead { font-size:12px; font-weight: 600; color: #0E700E; margin-bottom: 8px; }
.lkList { display: flex; flex-direction: column; gap: 6px; }
.lkItem {
  display: flex; align-items: center; gap: 10px;
  background: #FFFFFF; border: 1px solid #E0E0E0; border-radius: 4px; padding: 6px 10px;
  font-size:12px;
}
.lkTitle { color: #242424; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.lkTime { margin-left: auto; color: #BDBDBD; font-size:11px; white-space: nowrap; }
.lkDel {
  border: none; background: none; cursor: pointer; flex-shrink: 0;
  color: #C50F1F; font-size:11px; padding: 2px 6px; border-radius: 4px;
}
.lkDel:hover:not(:disabled) { background: #FDF3F4; }
.lkDel:disabled { opacity: .5; cursor: not-allowed; }
.lkEmpty { font-size:11px; color: #BDBDBD; padding: 2px 0 6px; }
.lkAdd { display: flex; gap: 8px; margin-top: 8px; }
.lkAdd .inp { flex: 1; }
.lkAdd .btn { flex-shrink: 0; padding: 6px 14px; }

.sep {
  grid-column: 1 / -1; display: flex; align-items: baseline; gap: 8px;
  font-size:12px; font-weight: 600; color: #0F6CBD; margin-top: 2px;
}
.sepTip { font-size:11px; font-weight: 400; color: #BDBDBD; }

.searching { position: absolute; right: 10px; bottom: 12px; font-size: 11px; color: #BDBDBD; }
.sug {
  z-index: 300;
  background: #FFFFFF; border: 1px solid #E0E0E0; border-radius: 8px;
  box-shadow: 0 6px 20px rgba(0,0,0, .18);
  max-height: 200px; overflow: auto;
}
.sugItem {
  display: flex; justify-content: space-between; align-items: center; gap: 8px;
  padding: 7px 12px; font-size:12px; color: #242424; cursor: pointer;
}
.sugItem:hover { background: #F5F5F5; }
.sugItem.none { color: #BDBDBD; cursor: default; }
.sugName { font-size: 11px; color: #BDBDBD; }

.ok {
  grid-column: 1 / -1; display: flex; align-items: center; gap: 10px;
  padding: 14px; border-radius:8px; font-size:13px; font-weight: 500;
  background: #F0FDF4; color: #0E700E; border: 1px solid #BBF7D0;
}
.okIcon {
  width: 24px; height: 24px; border-radius: 999px; flex-shrink: 0;
  background: #0E700E; color: #FFFFFF; font-size:12px;
  display: flex; align-items: center; justify-content: center;
}
.err {
  grid-column: 1 / -1;
  padding: 10px 12px; border-radius: 8px; font-size:12px;
  background: #FDF3F4; color: #C50F1F; border: 1px solid #F1B9B9;
}

.foot {
  display: flex; justify-content: flex-end; gap: 10px; flex-shrink: 0;
  padding: 14px 20px; border-top: 1px solid #E0E0E0; background: #F5F5F5;
}
.btn { padding: 5px 14px; border-radius: 4px; cursor: pointer; font-size:13px; }
.btn:disabled { opacity: .6; cursor: not-allowed; }
.btn.ghost { border: none; background: transparent; color: #242424; }
.btn.ghost:hover { background: #F5F5F5; }
.btn.primary { border: none; background: #0F6CBD; color: #FFFFFF; }
.btn.primary:hover:not(:disabled) { background: #115EA3; }
</style>
