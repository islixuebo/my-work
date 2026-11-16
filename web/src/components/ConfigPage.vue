<script setup lang="ts">
import { ref, watch, inject, onMounted, computed } from 'vue'
import { apiClient } from '../api/client'
import type { JiraConfig, RelatedProject } from '../types'
import MultiSelect from './MultiSelect.vue'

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
  try { projectNames.value = (await apiClient.getProjectList()).projects } catch { /* ignore */ }
  try { excluded.value = (await apiClient.getExcludedProjects()).projects } catch { /* ignore */ }
})

// —— 项目排除配置 ——
const projectNames = ref<Record<string, string>>({})
const excluded = ref<string[]>([])
const excludeMsg = ref('')
const excludeMsgType = ref<'ok' | 'err'>('ok')
const excludeBusy = ref(false)

// 项目中文名（缺失时仅显示 KEY），同「我的任务」页口径
function projectLabel(key: string): string {
  const name = projectNames.value[key]
  if (!name) return key
  return `${name} (${key})`
}
function projectKeyFromLabel(label: string): string {
  const m = label.match(/\(([^)]+)\)$/)
  return m ? m[1] : label
}
const allProjectOptions = computed(() => Object.keys(projectNames.value).sort().map(projectLabel))
const excludedLabels = computed({
  get: () => excluded.value.map(projectLabel),
  set: (labels: string[]) => { excluded.value = labels.map(projectKeyFromLabel) }
})

async function saveExcluded() {
  excludeBusy.value = true
  excludeMsg.value = ''
  try {
    await apiClient.updateExcludedProjects(excluded.value)
    setExcludeMsg(`保存成功，排除 ${excluded.value.length} 个项目，「我的任务」已按新配置生效`, 'ok')
  } catch (e: any) {
    setExcludeMsg('保存失败：' + e.message, 'err')
  } finally {
    excludeBusy.value = false
  }
}

function setExcludeMsg(text: string, type: 'ok' | 'err') {
  excludeMsg.value = text
  excludeMsgType.value = type
}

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
      form.value.browseBaseUrl = cfg.browseBaseUrl || ''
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

// —— 样式复用 ——
const card = 'background:#fff;border:1px solid #e5e6eb;border-radius:10px;padding:22px 24px'
const cardTitle = 'margin:0;font-size:16px;font-weight:600'
const cardDesc = 'margin:6px 0 0;font-size:12px;color:#9ca3af'
const field = 'display:block;font-size:13px;color:#6b7280'
const input = 'display:block;width:100%;margin-top:6px;padding:8px 10px;border:1px solid #d1d5db;border-radius:6px;font-size:13px;box-sizing:border-box'
const btnTest = 'padding:8px 18px;border:1px solid #1a73e8;background:#fff;color:#1a73e8;border-radius:6px;cursor:pointer;font-size:13px'
const btnSave = 'padding:8px 22px;border:none;background:#1a73e8;color:#fff;border-radius:6px;cursor:pointer;font-size:13px'

// —— Tab 页签 ——
type TabKey = 'jira' | 'ai' | 'related' | 'exclude'
const activeTab = ref<TabKey>('jira')
const tabs: { key: TabKey; label: string; ok: () => boolean }[] = [
  { key: 'jira', label: 'JIRA 数据源', ok: () => !!props.config?.configured },
  { key: 'ai', label: 'DeepSeek AI', ok: () => aiConfigured.value },
  { key: 'related', label: '与我相关', ok: () => related.value.length > 0 },
  { key: 'exclude', label: '项目排除', ok: () => excluded.value.length > 0 },
]
function tabBtn(t: (typeof tabs)[number]) {
  const active = activeTab.value === t.key
  return {
    padding: '10px 18px', border: 'none', background: 'transparent', cursor: 'pointer',
    fontSize: 14, display: 'inline-flex', alignItems: 'center', gap: 6,
    color: active ? '#1a73e8' : '#6b7280',
    fontWeight: active ? 600 : 400,
    borderBottom: '2px solid ' + (active ? '#1a73e8' : 'transparent'),
    marginBottom: '-1px'
  }
}
const dot = (ok: boolean) => ({ width: 7, height: 7, borderRadius: 999, background: ok ? '#22c55e' : '#f59e0b', flexShrink: 0 })
function badge(ok: boolean) {
  return {
    display: 'inline-flex', alignItems: 'center', gap: 4,
    padding: '2px 10px', borderRadius: 999, fontSize: 12,
    background: ok ? '#f0fdf4' : '#fffbeb', color: ok ? '#15803d' : '#b45309',
    border: ok ? '1px solid #bbf7d0' : '1px solid #fde68a'
  }
}
function msgStyle(type: 'ok' | 'err') {
  return { marginTop: '14px', fontSize: 13, color: type === 'ok' ? '#15803d' : '#b91c1c' }
}
</script>

<template>
  <div style="padding:20px 24px">
    <div style="margin-bottom:16px">
      <h2 style="margin:0;font-size:20px">配置管理</h2>
      <p style="margin:6px 0 0;font-size:13px;color:#6b7280">JIRA 数据源、AI 周报与「与我相关」匹配规则的集中配置，保存后即时生效（无需重启）。</p>
    </div>

    <!-- Tab 页签 -->
    <div style="background:#fff;border:1px solid #e5e6eb;border-bottom:none;border-radius:10px 10px 0 0;padding:0 12px;display:flex;gap:2px">
      <button v-for="t in tabs" :key="t.key" @click="activeTab = t.key" :style="tabBtn(t)">
        {{ t.label }}
        <span :style="dot(t.ok())" :title="t.ok() ? '已配置' : '未配置'" />
      </button>
    </div>

    <div style="border:1px solid #e5e6eb;border-radius:0 10px 10px 10px;padding:22px 24px;background:#fff;min-height:420px">
      <!-- JIRA 配置 -->
      <section v-if="activeTab==='jira'">
        <div style="display:flex;align-items:center;justify-content:space-between;margin-bottom:16px">
          <h3 :style="cardTitle">JIRA 数据源</h3>
          <span :style="badge(!!config?.configured)">{{ config?.configured ? '已配置' : '未配置' }}</span>
        </div>
        <p v-if="config?.configured" :style="cardDesc">
          当前 PAT：<code style="background:#f5f6f8;padding:1px 6px;border-radius:4px">{{ config.patMasked }}</code>（密码框留空表示不修改）
        </p>
        <p v-else style="color:#b45309;font-size:12px;margin:0 0 12px">尚未配置 PAT，请填写并「测试连接」确认后保存。</p>

        <div style="display:flex;flex-direction:column;gap:14px;margin-top:14px">
          <label :style="field">
            JIRA 地址
            <input v-model="form.baseUrl" placeholder="https://idv-jira.tcl.com" :style="input" />
          </label>
          <label :style="field">
            PAT（Personal Access Token）
            <input v-model="form.pat" type="password" placeholder="留空保留原值" :style="input" />
          </label>
          <label :style="field">
            浏览链接前缀（可选）
            <input v-model="form.browseBaseUrl" placeholder="留空 = JIRA 地址 + /browse" :style="input" />
          </label>
        </div>

        <div style="margin-top:20px;display:flex;gap:10px">
          <button :disabled="busy" @click="test" :style="btnTest">测试连接</button>
          <button :disabled="busy" @click="save" :style="btnSave">保存</button>
        </div>
        <p v-if="msg" :style="msgStyle(msgType)">{{ msg }}</p>
      </section>

      <!-- DeepSeek AI 配置 -->
      <section v-else-if="activeTab==='ai'">
        <div style="display:flex;align-items:center;justify-content:space-between;margin-bottom:16px">
          <h3 :style="cardTitle">DeepSeek AI</h3>
          <span :style="badge(aiConfigured)">{{ aiConfigured ? '已配置' : '未配置' }}</span>
        </div>
        <p v-if="aiConfigured" :style="cardDesc">
          当前 API Key：<code style="background:#f5f6f8;padding:1px 6px;border-radius:4px">{{ aiMasked }}</code>（密码框留空表示不修改）
        </p>
        <p v-else style="color:#b45309;font-size:12px;margin:0 0 12px">尚未配置 API Key，填写后可生成周报。</p>

        <div style="display:flex;flex-direction:column;gap:14px;margin-top:14px">
          <label :style="field">
            API 地址
            <input v-model="aiForm.baseUrl" placeholder="https://api.deepseek.com" :style="input" />
          </label>
          <label :style="field">
            API Key
            <input v-model="aiForm.apiKey" type="password" placeholder="sk-...（留空保留原值）" :style="input" />
          </label>
          <label :style="field">
            模型
            <span style="display:flex;gap:8px;margin-top:6px">
              <input v-model="aiForm.model" list="ai-model-list" placeholder="deepseek-chat（可下拉选择或手动输入）" style="flex:1;padding:8px 10px;border:1px solid #d1d5db;border-radius:6px;font-size:13px;min-width:0" />
              <button :disabled="modelsLoading" @click="loadModels()" style="padding:8px 14px;border:1px solid #1a73e8;background:#fff;color:#1a73e8;border-radius:6px;cursor:pointer;white-space:nowrap;font-size:13px">
                {{ modelsLoading ? '获取中…' : '获取模型' }}
              </button>
            </span>
            <datalist id="ai-model-list">
              <option v-for="m in aiModels" :key="m" :value="m" />
            </datalist>
            <span v-if="aiModels.length" style="display:block;margin-top:6px;font-size:12px;color:#9ca3af">官方可用：{{ aiModels.join('、') }}</span>
          </label>
        </div>

        <div style="margin-top:20px;display:flex;gap:10px">
          <button :disabled="aiBusy" @click="testAI" :style="btnTest">测试连接</button>
          <button :disabled="aiBusy" @click="saveAI" :style="btnSave">保存</button>
        </div>
        <p v-if="aiMsg" :style="msgStyle(aiMsgType)">{{ aiMsg }}</p>
      </section>

      <!-- 与我相关 -->
      <section v-else-if="activeTab==='related'">
        <div style="display:flex;align-items:center;justify-content:space-between;margin-bottom:6px">
          <h3 :style="cardTitle">与我相关</h3>
          <span :style="badge(related.length > 0)">{{ related.length ? `${related.length} 个项目` : '未配置' }}</span>
        </div>
        <p :style="cardDesc">
          定义各项目哪些任务算「与我相关」（首页清单与数字化项目页的默认过滤）。状态 / 报告人 / 经办人任一条件命中即算相关，留空表示不启用该条件。
        </p>

        <div v-if="related.length" style="margin-top:16px;overflow-x:auto">
          <table style="width:100%;border-collapse:collapse;border:1px solid #e5e6eb;border-radius:8px;overflow:hidden;min-width:760px">
            <thead style="background:#fafafa;color:#6b7280;font-size:12px">
              <tr>
                <th style="text-align:left;padding:8px 10px;width:160px">项目 Key</th>
                <th style="text-align:left;padding:8px 10px">状态（多个用逗号分隔）</th>
                <th style="text-align:left;padding:8px 10px;width:200px">报告人（显示名）</th>
                <th style="text-align:left;padding:8px 10px;width:200px">经办人（显示名）</th>
                <th style="text-align:left;padding:8px 10px;width:70px">操作</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="(p, idx) in related" :key="idx" style="border-top:1px solid #f0f1f2">
                <td style="padding:8px 10px"><input v-model="p.project" placeholder="如 SDCDIGI" :style="input + ';margin-top:0'" /></td>
                <td style="padding:8px 10px"><input :value="statusesText(p)" @input="setStatusesText(p, ($event.target as HTMLInputElement).value)" placeholder="如：需求未就绪，待启动" :style="input + ';margin-top:0'" /></td>
                <td style="padding:8px 10px"><input v-model="p.reporter" placeholder="如：李雪波；留空不限" :style="input + ';margin-top:0'" /></td>
                <td style="padding:8px 10px"><input v-model="p.assignee" placeholder="如：李雪波；留空不限" :style="input + ';margin-top:0'" /></td>
                <td style="padding:8px 10px">
                  <button @click="removeRelatedRow(idx)" style="padding:5px 12px;border:1px solid #fecaca;background:#fff;color:#b91c1c;border-radius:6px;cursor:pointer;font-size:12px">删除</button>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
        <div v-else style="margin-top:16px;color:#9ca3af;font-size:13px;background:#fafafa;border:1px dashed #e5e6eb;border-radius:8px;padding:16px;text-align:center">
          暂无项目，点击下方「添加项目」开始配置。
        </div>

        <div style="margin-top:14px;display:flex;gap:10px">
          <button :disabled="relatedBusy" @click="addRelatedRow" style="padding:6px 14px;border:1px dashed #d1d5db;background:#fff;color:#6b7280;border-radius:6px;cursor:pointer;font-size:13px">+ 添加项目</button>
          <button :disabled="relatedBusy" @click="saveRelated" :style="btnSave">保存</button>
        </div>
        <p v-if="relatedMsg" :style="msgStyle(relatedMsgType)">{{ relatedMsg }}</p>
      </section>

      <!-- 项目排除 -->
      <section v-else>
        <div style="display:flex;align-items:center;justify-content:space-between;margin-bottom:6px">
          <h3 :style="cardTitle">项目排除</h3>
          <span :style="badge(excluded.length > 0)">{{ excluded.length ? `已排除 ${excluded.length} 个项目` : '未排除任何项目' }}</span>
        </div>
        <p :style="cardDesc">
          被排除的项目不会出现在「我的任务」中（数字化项目/数字化需求/周计划不受影响）。从下拉选择要排除的项目，保存后即时生效。
        </p>

        <div style="margin-top:16px;max-width:520px">
          <label :style="field">选择要排除的项目（可多选搜索，共 {{ allProjectOptions.length }} 个项目）</label>
          <div style="margin-top:8px">
            <MultiSelect v-model="excludedLabels" :options="allProjectOptions" placeholder="不排除任何项目" />
          </div>
          <p v-if="excluded.length" style="margin:10px 0 0;font-size:12px;color:#6b7280;line-height:1.8">
            当前已排除：{{ excluded.map(projectLabel).join('、') }}
          </p>
        </div>

        <div style="margin-top:20px">
          <button :disabled="excludeBusy" @click="saveExcluded" :style="btnSave">保存</button>
        </div>
        <p v-if="excludeMsg" :style="msgStyle(excludeMsgType)">{{ excludeMsg }}</p>
      </section>
    </div>
  </div>
</template>
