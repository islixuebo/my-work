<script setup lang="ts">
import { ref } from 'vue'
import { apiClient, setToken } from '../api/client'

const emit = defineEmits(['logged'])
const username = ref('lixuebo')
const password = ref('')
const error = ref('')
const busy = ref(false)

async function submit() {
  if (!username.value.trim() || !password.value) {
    error.value = '请输入用户名和密码'
    return
  }
  busy.value = true
  error.value = ''
  try {
    const r = await apiClient.login(username.value.trim(), password.value)
    setToken(r.token)
    emit('logged', r.user)
  } catch (e: any) {
    error.value = e.message
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div style="height:100vh;display:flex;align-items:center;justify-content:center;background:#F5F5F5">
    <div style="width:360px;background:#FFFFFF;border:1px solid #E0E0E0;border-radius:10px;padding:32px;box-shadow:0 8px 16px rgba(0,0,0,.08)">
      <div style="font-size:20px;font-weight:600;color:#242424;text-align:center">数字化运作管控 OPERA</div>
      <div style="font-size:12px;color:#9CA3AF;text-align:center;margin-top:6px;margin-bottom:24px">请登录后使用</div>
      <form @submit.prevent="submit">
        <label style="display:block;margin-bottom:14px">
          <span style="display:block;font-size:12px;color:#616161;margin-bottom:6px">用户名</span>
          <input v-model="username" autocomplete="username" style="width:100%;box-sizing:border-box;padding:9px 10px;border:1px solid #D1D1D1;border-radius:4px;font-size:13px;outline:none" />
        </label>
        <label style="display:block;margin-bottom:18px">
          <span style="display:block;font-size:12px;color:#616161;margin-bottom:6px">密码</span>
          <input v-model="password" type="password" autocomplete="current-password" style="width:100%;box-sizing:border-box;padding:9px 10px;border:1px solid #D1D1D1;border-radius:4px;font-size:13px;outline:none" />
        </label>
        <div v-if="error" style="font-size:12px;color:#C50F1F;margin-bottom:12px">{{ error }}</div>
        <button type="submit" :disabled="busy" style="width:100%;padding:10px;border:none;border-radius:4px;background:#0F6CBD;color:#FFFFFF;font-size:13px;font-weight:600;cursor:pointer">
          {{ busy ? '登录中…' : '登录' }}
        </button>
      </form>
    </div>
  </div>
</template>
