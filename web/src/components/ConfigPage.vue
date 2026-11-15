<script setup lang="ts">
import { ref, watch, inject, onMounted } from 'vue'
import { apiClient } from '../api/client'
import type { JiraConfig, RelatedProject } from '../types'

const props = defineProps<{ config: JiraConfig | null }>()
const emit = defineEmits(['saved'])
const refreshConfig = inject<() => Promise<void>>('refreshConfig')

const form = ref({ baseUrl: '', pat: '', browseBaseUrl: '' })
const msg = ref('')
const msgType = ref<'ok' | 'err'>('ok')
const busy = ref(false)

const aiForm = ref({ baseUrl: '', apiKey: '', model: '' })
const aiMasked = ref('')
const aiConfigured = ref(false)
const aiMsg = ref('')
const aiMsgType = ref<'ok' | 'err'>('ok')
const aiBusy = ref(false)
const aiModels = ref<string[]>([])
const modelsLoading = ref(false)

async function loadModels(auto = false) {
  if (!aiForm.value.apiKey && !aiConfigured.value) {
    if (!auto) setAiMsg('请先填写 API Key 再获取模型列表', 'err')
    return
  }
  modelsLoading.value = true
  if (!auto) setAiMsg('', 'ok')
  try {
    const r = await apiClient.listAIModels({ baseUrl: aiForm.value.baseUrl, apiKey: aiForm.value.apiKey })
    if (r.ok && r.models?.length) {
      aiModels.value = r.models
      if (!auto) setAiMsg(`已获取 ${r.models.length} 个模型`, 'ok')
    } else if (!r.ok) {
      if (!auto) setAiMsg('获取模型失败：' + (r.error || '未知错误'), 'err')
    }
  } catch (e: any) {
    if (!auto) setAiMsg('获取模型失败：' + e.message, 'err')
  } finally {
    modelsLoading.value = false
  }
}

onMounted(async () => {
  try {
    const cfg = await apiClient.getAIConfig()
    aiForm.value.baseUrl = cfg.baseUrl
    aiForm.value.model = cfg.model
    aiMasked.value = cfg.apiKeyMasked
    aiConfigured.value = cfg.configured
    if (cfg.configured) loadModels(true) // 已配置时自动拉取官方模型列表
  } catch { /* ignore */ }
  try {
    related.value = (await apiClient.getRelatedConfig()).projects
  } catch { /* ignore */ }
})

// —— 与我相关配置 ——
const related = ref<RelatedProject[]>([])
const relatedMsg = ref('')
const relatedMsgType = ref<'ok' | 'err'>('ok')
const relatedBusy = ref(false)

function addRelatedRow() {
  related.value.push({ project: '', statuses: [], reporter: '', assignee: '' })
}
function removeRelatedRow(idx: number) {
  related.value.splice(idx, 1)
}
// statuses 以逗号分隔文本编辑
function statusesText(v: RelatedProject): string {
  return (v.statuses || []).join('，')
}
function setStatusesText(v: RelatedProject, text: string) {
  v.statuses = text.split(/[，,]/).map(s => s.trim()).filter(Boolean)
}

async function saveRelated() {
  relatedBusy.value = true
  relatedMsg.value = ''
  try {
    const valid = related.value.filter(p => p.project.trim())
    for (const p of valid) p.project = p.project.trim().toUpperCase()
    await apiClient.updateRelatedConfig(valid)
    related.value = valid
    setRelatedMsg('保存成功，首页与数字化项目页的「与我相关」已按新配置生效', 'ok')
  } catch (e: any) {
    setRelatedMsg('保存失败：' + e.message, 'err')
  } finally {
    relatedBusy.value = false
  }
}

function setRelatedMsg(text: string, type: 'ok' | 'err') {
  relatedMsg.value = text
  relatedMsgType.value = type
}

watch(
  () => props.config,
  (cfg) => {
    if (cfg) {
      form.value.baseUrl = cfg.baseUrl
      // pat 不回填（脱敏且留空表示不改）
    }
  },
  { immediate: true }
)

function setMsg(text: string, type: 'ok' | 'err') {
  msg.value = text
  msgType.value = type
}

async function test() {
  busy.value = true
  setMsg('', 'ok')
  try {
    const r = await apiClient.testConfig({ baseUrl: form.value.baseUrl, pat: form.value.pat })
    if (r.ok) setMsg(`连接成功：${r.displayName || 'JIRA 账户'}`, 'ok')
    else setMsg(`连接失败：${r.error || '未知错误'}`, 'err')
  } catch (e: any) {
    setMsg('连接失败：' + e.message, 'err')
  } finally {
    busy.value = false
  }
}

async function save() {
  busy.value = true
  setMsg('', 'ok')
  try {
    await apiClient.updateConfig({
      baseUrl: form.value.baseUrl,
      pat: form.value.pat,
      browseBaseUrl: form.value.browseBaseUrl
    })
    form.value.pat = ''
    await refreshConfig?.()
    setMsg('保存成功，配置已即时生效（无需重启）', 'ok')
    emit('saved')
  } catch (e: any) {
    setMsg('保存失败：' + e.message, 'err')
  } finally {
    busy.value = false
  }
}

function setAiMsg(text: string, type: 'ok' | 'err') {
  aiMsg.value = text
  aiMsgType.value = type
}

async function testAI() {
  aiBusy.value = true
  setAiMsg('', 'ok')
  try {
    const r = await apiClient.testAIConfig(aiForm.value)
    if (r.ok) setAiMsg(`连接成功：模型回复「${(r.reply || '').slice(0, 60)}」`, 'ok')
    else setAiMsg(`连接失败：${r.error || '未知错误'}`, 'err')
  } catch (e: any) {
    setAiMsg('连接失败：' + e.message, 'err')
  } finally {
    aiBusy.value = false
  }
}

async function saveAI() {
  aiBusy.value = true
  setAiMsg('', 'ok')
  try {
    const cfg = await apiClient.updateAIConfig(aiForm.value)
    aiForm.value.apiKey = ''
    aiMasked.value = cfg.apiKeyMasked
    aiConfigured.value = cfg.configured
    setAiMsg('保存成功', 'ok')
  } catch (e: any) {
    setAiMsg('保存失败：' + e.message, 'err')
  } finally {
    aiBusy.value = false
  }
}
</script>

<template>
  <div style="max-width:680px;margin:24px auto;padding:24px;background:#fff;border:1px solid #e5e6eb;border-radius:10px">
    <h2 style="margin-top:0">JIRA 配置</h2>
    <p v-if="config?.configured" style="color:#6b7280;font-size:13px">
      当前 PAT：{{ config.patMasked }}（密码框留空表示不修改）
    </p>
    <p v-else style="color:#b45309;font-size:13px">尚未配置 PAT，请填写并「测试连接」确认后保存。</p>

    <div style="display:flex;flex-direction:column;gap:14px;margin-top:20px">
      <label style="font-size:14px">
        JIRA 地址
        <input v-model="form.baseUrl" placeholder="https://idv-jira.tcl.com" style="display:block;width:100%;margin-top:6px;padding:8px 10px;border:1px solid #d1d5db;border-radius:6px;font-size:14px" />
      </label>
      <label style="font-size:14px">
        PAT（Personal Access Token）
        <input v-model="form.pat" type="password" placeholder="留空保留原值" style="display:block;width:100%;margin-top:6px;padding:8px 10px;border:1px solid #d1d5db;border-radius:6px;font-size:14px" />
      </label>
      <label style="font-size:14px">
        浏览链接前缀（可选）
        <input v-model="form.browseBaseUrl" placeholder="留空 = JIRA 地址 + /browse" style="display:block;width:100%;margin-top:6px;padding:8px 10px;border:1px solid #d1d5db;border-radius:6px;font-size:14px" />
      </label>
    </div>

    <div style="margin-top:22px;display:flex;gap:10px">
      <button :disabled="busy" @click="test" style="padding:8px 20px;border:1px solid #1a73e8;background:#fff;color:#1a73e8;border-radius:6px;cursor:pointer">测试连接</button>
      <button :disabled="busy" @click="save" style="padding:8px 20px;border:none;background:#1a73e8;color:#fff;border-radius:6px;cursor:pointer">保存</button>
    </div>

    <p v-if="msg" :style="{marginTop:'16px',fontSize:14,color:msgType==='ok'?'#15803d':'#b91c1c'}">{{ msg }}</p>

    <hr style="border:none;border-top:1px solid #e5e6eb;margin:28px 0" />

    <h2>DeepSeek AI 配置</h2>
    <p v-if="aiConfigured" style="color:#6b7280;font-size:13px">
      当前 API Key：{{ aiMasked }}（密码框留空表示不修改）
    </p>
    <p v-else style="color:#b45309;font-size:13px">尚未配置 API Key，填写后可生成周报。</p>

    <div style="display:flex;flex-direction:column;gap:14px;margin-top:20px">
      <label style="font-size:14px">
        API 地址
        <input v-model="aiForm.baseUrl" placeholder="https://api.deepseek.com" style="display:block;width:100%;margin-top:6px;padding:8px 10px;border:1px solid #d1d5db;border-radius:6px;font-size:14px" />
      </label>
      <label style="font-size:14px">
        API Key
        <input v-model="aiForm.apiKey" type="password" placeholder="sk-...（留空保留原值）" style="display:block;width:100%;margin-top:6px;padding:8px 10px;border:1px solid #d1d5db;border-radius:6px;font-size:14px" />
      </label>
      <label style="font-size:14px">
        模型
        <span style="display:flex;gap:8px;margin-top:6px">
          <input v-model="aiForm.model" list="ai-model-list" placeholder="deepseek-chat（可下拉选择或手动输入）" style="flex:1;padding:8px 10px;border:1px solid #d1d5db;border-radius:6px;font-size:14px" />
          <button :disabled="modelsLoading" @click="loadModels()" style="padding:8px 14px;border:1px solid #1a73e8;background:#fff;color:#1a73e8;border-radius:6px;cursor:pointer;white-space:nowrap;font-size:13px">
            {{ modelsLoading ? '获取中…' : '获取模型' }}
          </button>
        </span>
        <datalist id="ai-model-list">
          <option v-for="m in aiModels" :key="m" :value="m" />
        </datalist>
        <span v-if="aiModels.length" style="display:block;margin-top:4px;font-size:12px;color:#9ca3af">官方可用：{{ aiModels.join('、') }}</span>
      </label>
    </div>

    <div style="margin-top:22px;display:flex;gap:10px">
      <button :disabled="aiBusy" @click="testAI" style="padding:8px 20px;border:1px solid #1a73e8;background:#fff;color:#1a73e8;border-radius:6px;cursor:pointer">测试连接</button>
      <button :disabled="aiBusy" @click="saveAI" style="padding:8px 20px;border:none;background:#1a73e8;color:#fff;border-radius:6px;cursor:pointer">保存</button>
    </div>

    <p v-if="aiMsg" :style="{marginTop:'16px',fontSize:14,color:aiMsgType==='ok'?'#15803d':'#b91c1c'}">{{ aiMsg }}</p>

    <hr style="border:none;border-top:1px solid #e5e6eb;margin:28px 0" />

    <h2>与我相关</h2>
    <p style="color:#6b7280;font-size:13px">
      定义各项目哪些任务算「与我相关」（首页清单与数字化项目页的默认过滤）。
      每个项目可配置：状态（多个用中文/英文逗号分隔）、报告人、经办人——<b>任一条件命中即算相关</b>，留空表示不启用该条件。
    </p>

    <div v-for="(p, idx) in related" :key="idx" style="border:1px solid #e5e6eb;border-radius:8px;padding:14px;margin-top:14px">
      <div style="display:flex;gap:10px;align-items:center;margin-bottom:10px">
        <input v-model="p.project" placeholder="项目 Key，如 SDCDIGI" style="width:180px;padding:6px 10px;border:1px solid #d1d5db;border-radius:6px;font-size:13px" />
        <span style="flex:1"></span>
        <button @click="removeRelatedRow(idx)" style="padding:4px 10px;border:1px solid #fecaca;background:#fff;color:#b91c1c;border-radius:6px;cursor:pointer;font-size:12px">删除</button>
      </div>
      <div style="display:flex;flex-direction:column;gap:10px">
        <label style="font-size:13px;color:#374151">
          状态（逗号分隔）
          <input :value="statusesText(p)" @input="setStatusesText(p, ($event.target as HTMLInputElement).value)" placeholder="如：需求未就绪，待启动" style="display:block;width:100%;margin-top:4px;padding:6px 10px;border:1px solid #d1d5db;border-radius:6px;font-size:13px" />
        </label>
        <div style="display:flex;gap:10px">
          <label style="font-size:13px;color:#374151;flex:1">
            报告人（显示名）
            <input v-model="p.reporter" placeholder="如：李雪波；留空不限" style="display:block;width:100%;margin-top:4px;padding:6px 10px;border:1px solid #d1d5db;border-radius:6px;font-size:13px" />
          </label>
          <label style="font-size:13px;color:#374151;flex:1">
            经办人（显示名）
            <input v-model="p.assignee" placeholder="如：李雪波；留空不限" style="display:block;width:100%;margin-top:4px;padding:6px 10px;border:1px solid #d1d5db;border-radius:6px;font-size:13px" />
          </label>
        </div>
      </div>
    </div>

    <div style="margin-top:14px;display:flex;gap:10px">
      <button :disabled="relatedBusy" @click="addRelatedRow" style="padding:6px 14px;border:1px dashed #d1d5db;background:#fff;color:#6b7280;border-radius:6px;cursor:pointer;font-size:13px">+ 添加项目</button>
      <button :disabled="relatedBusy" @click="saveRelated" style="padding:6px 20px;border:none;background:#1a73e8;color:#fff;border-radius:6px;cursor:pointer;font-size:13px">保存</button>
    </div>
    <p v-if="relatedMsg" :style="{marginTop:'12px',fontSize:14,color:relatedMsgType==='ok'?'#15803d':'#b91c1c'}">{{ relatedMsg }}</p>
  </div>
</template>
