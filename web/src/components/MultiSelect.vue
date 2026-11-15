<script setup lang="ts">
import { ref, computed, onMounted, onUnmounted } from 'vue'

const props = defineProps<{
  modelValue: string[]
  options: string[]
  placeholder: string
}>()
const emit = defineEmits<{ 'update:modelValue': [value: string[]] }>()

const open = ref(false)
const root = ref<HTMLElement | null>(null)

const label = computed(() => {
  if (!props.modelValue.length) return props.placeholder
  if (props.modelValue.length === 1) return props.modelValue[0]
  return `${props.placeholder} (${props.modelValue.length})`
})

function toggle(opt: string) {
  const next = props.modelValue.includes(opt)
    ? props.modelValue.filter(v => v !== opt)
    : [...props.modelValue, opt]
  emit('update:modelValue', next)
}

function clear() {
  if (props.modelValue.length) emit('update:modelValue', [])
  open.value = false
}

function onDocClick(e: MouseEvent) {
  if (root.value && !root.value.contains(e.target as Node)) open.value = false
}
onMounted(() => document.addEventListener('click', onDocClick))
onUnmounted(() => document.removeEventListener('click', onDocClick))
</script>

<template>
  <div ref="root" style="position:relative">
    <button
      type="button"
      @click="open = !open"
      :style="{padding:'6px 10px',border:'1px solid '+(modelValue.length?'#1a73e8':'#d1d5db'),borderRadius:6,fontSize:13,background:'#fff',cursor:'pointer',color:modelValue.length?'#1a73e8':'#374151',minWidth:110,textAlign:'left'}"
    >
      {{ label }} <span style="font-size:10px;color:#9ca3af">{{ open ? '▴' : '▾' }}</span>
    </button>
    <div
      v-if="open"
      style="position:absolute;top:calc(100% + 4px);left:0;z-index:20;background:#fff;border:1px solid #e5e6eb;border-radius:8px;box-shadow:0 4px 16px rgba(0,0,0,.1);padding:6px;minWidth:170px;maxHeight:280px;overflow:auto"
    >
      <div v-if="!options.length" style="padding:6px 10px;color:#9ca3af;font-size:12px">无选项</div>
      <label
        v-for="opt in options"
        :key="opt"
        style="display:flex;align-items:center;gap:8px;padding:6px 8px;font-size:13px;color:#374151;cursor:pointer;border-radius:4px"
        @mouseenter="($event.currentTarget as HTMLElement).style.background='#f5f6f8'"
        @mouseleave="($event.currentTarget as HTMLElement).style.background='transparent'"
      >
        <input type="checkbox" :checked="modelValue.includes(opt)" @change="toggle(opt)" />
        <span>{{ opt }}</span>
      </label>
      <div style="border-top:1px solid #f0f1f2;margin-top:4px;padding-top:6px;text-align:right">
        <span @click="clear" style="font-size:12px;color:#9ca3af;cursor:pointer;padding:2px 8px">清除</span>
        <span @click="open=false" style="font-size:12px;color:#1a73e8;cursor:pointer;padding:2px 8px">完成</span>
      </div>
    </div>
  </div>
</template>
