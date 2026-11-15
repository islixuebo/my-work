<script setup lang="ts">
import { ref, watch, inject, onMounted } from 'vue'
import { apiClient } from '../api/client'
import type { JiraConfig } from '../types'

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
})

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
  </div>
</template>
