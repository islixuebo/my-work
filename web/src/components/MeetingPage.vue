<script setup lang="ts">
import { ref, onMounted } from 'vue'
import { apiClient } from '../api/client'
import type { Meeting } from '../types'

const meetings = ref<Meeting[]>([])
const selectedId = ref('')
const form = ref({ title: '', metAt: '', attendees: '', notes: '', minutes: '' })
const loading = ref(false)
const saving = ref(false)
const generating = ref(false)
const msg = ref('')
const msgType = ref<'ok' | 'err'>('ok')

const input = {
  width: '100%', boxSizing: 'border-box' as const, padding: '6px 10px',
  border: '1px solid #D1D1D1', borderRadius:4, fontSize:13,
  color: '#242424', background: '#FFFFFF', outline: 'none', fontFamily: 'inherit'
}
const textareaStyle = { ...input, resize: 'vertical' as const, lineHeight: '1.7' }

function btn(primary = false, danger = false) {
  return {
    padding: '5px 14px', fontSize:13, borderRadius:4, cursor: 'pointer',
    border: primary ? 'none' : danger ? '1px solid #F1B9B9' : '1px solid #D1D1D1',
    background: danger ? '#FFFFFF' : primary ? '#0F6CBD' : '#FFFFFF',
    color: danger ? '#C50F1F' : primary ? '#FFFFFF' : '#242424',
    fontWeight: primary ? 600 : 400
  }
}

function setMsg(text: string, type: 'ok' | 'err' = 'ok') {
  msg.value = text
  msgType.value = type
}

function toLocalInput(d = new Date()) {
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`
}

function fmtTime(s: string) {
  return s ? s.replace('T', ' ') : '未设置时间'
}

async function load() {
  loading.value = true
  try {
    meetings.value = await apiClient.listMeetings()
    if (meetings.value.length) select(meetings.value[0])
  } catch (e: any) {
    setMsg('加载失败：' + e.message, 'err')
  } finally {
    loading.value = false
  }
}

onMounted(load)

function select(m: Meeting) {
  selectedId.value = m.id
  form.value = { title: m.title, metAt: m.metAt, attendees: m.attendees, notes: m.notes, minutes: m.minutes }
  setMsg('')
}

function newMeeting() {
  selectedId.value = ''
  form.value = { title: '', metAt: toLocalInput(), attendees: '', notes: '', minutes: '' }
  setMsg('')
}

async function save() {
  if (!form.value.title.trim()) { setMsg('请填写会议主题', 'err'); return }
  saving.value = true
  try {
    const body = { ...form.value }
    if (selectedId.value) {
      const updated = await apiClient.updateMeeting(selectedId.value, body)
      const idx = meetings.value.findIndex(m => m.id === selectedId.value)
      if (idx >= 0) meetings.value[idx] = updated
      setMsg('保存成功', 'ok')
    } else {
      const created = await apiClient.createMeeting(body)
      meetings.value.unshift(created)
      selectedId.value = created.id
      setMsg('会议已创建', 'ok')
    }
  } catch (e: any) {
    setMsg('保存失败：' + e.message, 'err')
  } finally {
    saving.value = false
  }
}

async function generate() {
  if (!form.value.notes.trim()) { setMsg('请先填写会议要点', 'err'); return }
  generating.value = true
  setMsg('')
  try {
    const r = await apiClient.generateMeetingMinutes({
      title: form.value.title, metAt: form.value.metAt,
      attendees: form.value.attendees, notes: form.value.notes
    })
    if (r.error) { setMsg(r.message || r.error, 'err'); return }
    if (r.minutes) { form.value.minutes = r.minutes; setMsg('纪要已生成，可手动修改后点击保存', 'ok') }
  } catch (e: any) {
    setMsg('生成失败：' + e.message, 'err')
  } finally {
    generating.value = false
  }
}

// —— AI 添加会议：从会议通知/聊天文本/截图提取结构化信息 ——
const aiOpen = ref(false)
const aiText = ref('')
const aiImage = ref('')
const aiImageName = ref('')
const aiBusy = ref(false)
const aiMsg = ref('')
const aiFile = ref<HTMLInputElement | null>(null)

function openAI() {
  aiOpen.value = true
  aiText.value = ''
  aiImage.value = ''
  aiImageName.value = ''
  aiMsg.value = ''
}

function pickAIFile() { aiFile.value?.click() }

function handleAIFile(f: File) {
  if (f.type.startsWith('image/')) {
    if (f.size > 8 * 1024 * 1024) { aiMsg.value = '图片过大（上限 8MB），请压缩后重试'; return }
    const reader = new FileReader()
    reader.onload = () => { aiImage.value = String(reader.result || ''); aiImageName.value = f.name; aiMsg.value = '' }
    reader.readAsDataURL(f)
    return
  }
  if (!/\.(txt|md|csv|log|json)$/i.test(f.name)) {
    aiMsg.value = '仅支持图片或 txt/md/csv/log/json 文本文件'
    return
  }
  const reader = new FileReader()
  reader.onload = () => {
    const t = String(reader.result || '')
    aiText.value = aiText.value ? aiText.value + '\n\n' + t : t
    aiMsg.value = ''
  }
  reader.readAsText(f)
}

function onAIFileChange(e: Event) {
  const el = e.target as HTMLInputElement
  const f = el.files?.[0]
  if (f) handleAIFile(f)
  el.value = ''
}

function onAIPaste(e: ClipboardEvent) {
  const items = e.clipboardData?.items
  if (!items) return
  for (let i = 0; i < items.length; i++) {
    const it = items[i]
    if (it.type.startsWith('image/')) {
      const f = it.getAsFile()
      if (f) { handleAIFile(f); e.preventDefault() }
      break
    }
  }
}

async function parseAI() {
  if (!aiText.value.trim() && !aiImage.value) { aiMsg.value = '请粘贴会议内容、上传文件或截图'; return }
  aiBusy.value = true
  aiMsg.value = ''
  try {
    const r = await apiClient.extractMeeting(aiText.value, aiImage.value)
    if (!r.ok || !r.meeting) { aiMsg.value = r.error || '解析失败'; return }
    const m = r.meeting
    selectedId.value = ''
    form.value = {
      title: m.title || '',
      metAt: m.metAt || toLocalInput(),
      attendees: m.attendees || '',
      notes: m.notes || '',
      minutes: ''
    }
    aiOpen.value = false
    setMsg('AI 已解析并填入表单，请确认内容后点击「保存」', 'ok')
  } catch (e: any) {
    aiMsg.value = '解析失败：' + e.message
  } finally {
    aiBusy.value = false
  }
}

async function remove() {
  if (!selectedId.value) return
  if (!window.confirm('确定删除这场会议？此操作不可恢复。')) return
  try {
    await apiClient.deleteMeeting(selectedId.value)
    meetings.value = meetings.value.filter(m => m.id !== selectedId.value)
    if (meetings.value.length) select(meetings.value[0])
    else {
      selectedId.value = ''
      form.value = { title: '', metAt: '', attendees: '', notes: '', minutes: '' }
    }
    setMsg('已删除', 'ok')
  } catch (e: any) {
    setMsg('删除失败：' + e.message, 'err')
  }
}
</script>

<template>
  <div style="height:100%;display:flex;flex-direction:column;padding:20px 24px;box-sizing:border-box">
    <div style="display:flex;align-items:center;margin-bottom:16px;flex-shrink:0">
      <div style="font-size:18px;font-weight:600;color:#0F6CBD">会议管理</div>
      <div style="margin-left:auto;display:flex;gap:8px">
        <button @click="openAI" style="padding:5px 14px;font-size:13px;border-radius:4px;cursor:pointer;border:1px solid #6264A7;background:#FFFFFF;color:#6264A7">AI 添加会议</button>
        <button :style="btn(true)" @click="newMeeting">+ 新建会议</button>
      </div>
    </div>
    <div style="flex:1;display:flex;gap:16px;min-height:0">
      <div style="width:280px;flex-shrink:0;background:#FFFFFF;border:1px solid #E0E0E0;border-radius:8px;display:flex;flex-direction:column;min-height:0">
        <div style="padding:12px 14px;border-bottom:1px solid #F0F0F0;font-size:11px;color:#616161">会议列表（{{ meetings.length }}）</div>
        <div style="flex:1;overflow:auto;padding:8px">
          <div v-if="loading" style="padding:20px;text-align:center;color:#BDBDBD;font-size:11px">加载中…</div>
          <div v-else-if="!meetings.length" style="padding:20px;text-align:center;color:#BDBDBD;font-size:11px;line-height:1.8">暂无会议<br>点击右上角新建</div>
          <div v-for="m in meetings" :key="m.id" @click="select(m)" :style="{
            padding:'10px 12px', borderRadius:4, cursor:'pointer', marginBottom:4,
            background:selectedId===m.id?'#F5F5F5':'transparent',
            border:'1px solid '+(selectedId===m.id?'#EBF3FC':'transparent')
          }">
            <div style="font-size:12px;font-weight:500;color:#242424;overflow:hidden;text-overflow:ellipsis;white-space:nowrap">{{ m.title || '（无主题）' }}</div>
            <div style="font-size:11px;color:#616161;margin-top:4px">{{ fmtTime(m.metAt) }}</div>
            <div style="margin-top:6px">
              <span v-if="m.minutes" style="font-size:11px;color:#0E700E;background:#F0FDF4;padding:2px 10px;border-radius:999px">已有纪要</span>
              <span v-else style="font-size:11px;color:#BDBDBD;background:#F5F5F5;padding:2px 10px;border-radius:999px">待生成</span>
            </div>
          </div>
        </div>
      </div>

      <div style="flex:1;background:#FFFFFF;border:1px solid #E0E0E0;border-radius:8px;padding:20px 24px;overflow:auto;min-width:0">
        <h3 style="font-size:14px;color:#0F6CBD;font-weight:600;margin:0 0 16px;color:#0F6CBD">{{ selectedId ? '编辑会议' : '新建会议' }}</h3>

        <div style="display:grid;grid-template-columns:1fr 1fr;gap:14px">
          <label style="display:block">
            <span style="display:block;font-size:11px;color:#616161;margin-bottom:6px">会议主题 <span style="color:#C50F1F">*</span></span>
            <input v-model="form.title" placeholder="如：SINE 版本管理需求评审" :style="input" />
          </label>
          <label style="display:block">
            <span style="display:block;font-size:11px;color:#616161;margin-bottom:6px">会议时间</span>
            <input v-model="form.metAt" type="datetime-local" :style="input" />
          </label>
        </div>

        <label style="display:block;margin-top:14px">
          <span style="display:block;font-size:11px;color:#616161;margin-bottom:6px">参会人员</span>
          <input v-model="form.attendees" placeholder="多人用逗号分隔" :style="input" />
        </label>

        <label style="display:block;margin-top:14px">
          <span style="display:block;font-size:11px;color:#616161;margin-bottom:6px">讨论要点</span>
          <textarea v-model="form.notes" rows="6" placeholder="逐条录入讨论要点，AI 将据此生成结构化纪要" :style="textareaStyle"></textarea>
        </label>

        <div style="display:flex;align-items:center;gap:10px;margin-top:14px">
          <button :style="btn()" :disabled="generating" @click="generate">{{ generating ? '生成中…' : 'AI 生成纪要' }}</button>
          <span style="font-size:11px;color:#BDBDBD">生成后可手动修改，点击「保存」后生效</span>
        </div>

        <label style="display:block;margin-top:18px">
          <span style="display:block;font-size:11px;color:#616161;margin-bottom:6px">会议纪要</span>
          <textarea v-model="form.minutes" rows="14" placeholder="点击上方「AI 生成纪要」自动生成，也可直接编辑" :style="textareaStyle"></textarea>
        </label>

        <div v-if="msg" :style="{marginTop:'12px',fontSize:13,color:msgType==='err'?'#C50F1F':'#0E700E'}">{{ msg }}</div>

        <div style="display:flex;gap:10px;margin-top:18px;padding-top:16px;border-top:1px solid #F0F0F0">
          <button :style="btn(true)" :disabled="saving" @click="save">{{ saving ? '保存中…' : '保存' }}</button>
          <button v-if="selectedId" :style="btn(false, true)" @click="remove">删除会议</button>
        </div>
      </div>
    </div>

    <div v-if="aiOpen" style="position:fixed;inset:0;background:rgba(0,0,0,.4);display:flex;align-items:center;justify-content:center;z-index:50">
      <div style="width:min(620px,92vw);max-height:88vh;overflow:auto;background:#FFFFFF;border-radius:8px;box-shadow:0 8px 16px rgba(0,0,0,.14),0 0 2px rgba(0,0,0,.12)">
        <div style="display:flex;align-items:center;justify-content:space-between;padding:16px 20px;border-bottom:1px solid #E0E0E0">
          <h3 style="margin:0;font-size:14px;font-weight:600;color:#6264A7">AI 添加会议</h3>
          <button @click="aiOpen = false" style="border:none;background:none;cursor:pointer;color:#BDBDBD;font-size:14px">✕</button>
        </div>
        <div style="padding:16px 20px">
          <p style="margin:0 0 10px;font-size:12px;color:#616161">粘贴会议通知、群聊记录、会议原文，或上传会议通知截图/文本文件，AI 会提取主题、时间、参会人和讨论要点并填入表单。</p>
          <textarea v-model="aiText" rows="8" @paste="onAIPaste" placeholder="例：明天下午3点在 3F-302 开 SINE 版本管理需求评审，参会人：李雪波、张伟、王芳。议题：1）版本号规则 2）发布范围 3）上线时间&#10;&#10;也可以直接 Ctrl+V 粘贴截图" :style="textareaStyle"></textarea>
          <div style="display:flex;align-items:center;gap:10px;margin-top:8px;flex-wrap:wrap">
            <input ref="aiFile" type="file" accept="image/*,.txt,.md,.csv,.log,.json" style="display:none" @change="onAIFileChange" />
            <button @click="pickAIFile" style="padding:3px 10px;border:1px solid #D1D1D1;background:#FFFFFF;border-radius:4px;cursor:pointer;font-size:12px">上传图片 / 文件</button>
            <span style="font-size:11px;color:#BDBDBD">支持截图、PNG/JPG，或 txt/md/csv/log/json</span>
          </div>
          <div v-if="aiImage" style="display:flex;align-items:center;gap:10px;margin-top:10px">
            <img :src="aiImage" alt="截图预览" style="max-height:90px;max-width:200px;border:1px solid #E0E0E0;border-radius:4px" />
            <span style="font-size:11px;color:#616161;word-break:break-all">{{ aiImageName }}</span>
            <button @click="aiImage = ''; aiImageName = ''" style="border:none;background:none;color:#C50F1F;cursor:pointer;font-size:12px">移除</button>
          </div>
          <p v-if="aiMsg" style="font-size:12px;color:#C50F1F;margin:8px 0 0">{{ aiMsg }}</p>
        </div>
        <div style="display:flex;justify-content:flex-end;gap:10px;padding:12px 20px;border-top:1px solid #E0E0E0">
          <button @click="aiOpen = false" style="padding:5px 14px;border:none;background:transparent;cursor:pointer">取消</button>
          <button :disabled="aiBusy" @click="parseAI" style="padding:5px 14px;border:none;background:#6264A7;color:#FFFFFF;border-radius:4px;cursor:pointer">
            {{ aiBusy ? '解析中…' : '解析并填入' }}
          </button>
        </div>
      </div>
    </div>
  </div>
</template>
