<script setup lang="ts">
const start = defineModel<string>('start')
const end = defineModel<string>('end')

const inputStyle = 'padding:5px 8px;border:1px solid #D1D1D1;border-radius:4px;font-size:12px;color:#242424'
</script>

<template>
  <span style="display:inline-flex;align-items:center;gap:4px;font-size:12px;color:#242424">
    <input v-model="start" type="date" title="开始日期" :style="inputStyle" />
    <span style="color:#BDBDBD">~</span>
    <input v-model="end" type="date" title="结束日期" :style="inputStyle" />
  </span>
</template>
