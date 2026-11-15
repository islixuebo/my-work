<script setup lang="ts">
const start = defineModel<string>('start')
const end = defineModel<string>('end')

const inputStyle = 'padding:5px 8px;border:1px solid #d1d5db;border-radius:6px;font-size:13px;color:#374151'
</script>

<template>
  <span style="display:inline-flex;align-items:center;gap:4px;font-size:13px;color:#374151">
    <input v-model="start" type="date" title="开始日期" :style="inputStyle" />
    <span style="color:#9ca3af">~</span>
    <input v-model="end" type="date" title="结束日期" :style="inputStyle" />
  </span>
</template>
