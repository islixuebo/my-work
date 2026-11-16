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
      :style="{padding:'6px 10px',border:'1px solid '+(modelValue.length?'#0F6CBD':'#D1D1D1'),borderRadius:4,fontSize:12,background:'#FFFFFF',cursor:'pointer',color:modelValue.length?'#0F6CBD':'#242424',minWidth:110,textAlign:'left'}"
    >
      {{ label }} <span style="font-size:10px;color:#BDBDBD">{{ open ? '▴' : '▾' }}</span>
    </button>
    <div
      v-if="open"
      style="position:absolute;top:calc(100% + 4px);left:0;z-index:20;background:#FFFFFF;border:1px solid #E0E0E0;border-radius:8px;box-shadow:0 8px 16px rgba(0,0,0,.14),0 0 2px rgba(0,0,0,.12);padding:6px;minWidth:170px;maxHeight:280px;overflow:auto"
    >
      <div v-if="!options.length" style="padding:6px 10px;color:#BDBDBD;font-size:11px">无选项</div>
      <label
        v-for="opt in options"
        :key="opt"
        style="display:flex;align-items:center;gap:8px;padding:6px 8px;font-size:12px;color:#242424;cursor:pointer;border-radius:4px"
        @mouseenter="($event.currentTarget as HTMLElement).style.background='#F5F5F5'"
        @mouseleave="($event.currentTarget as HTMLElement).style.background='transparent'"
      >
        <input type="checkbox" :checked="modelValue.includes(opt)" @change="toggle(opt)" />
        <span>{{ opt }}</span>
      </label>
      <div style="border-top:1px solid #F0F0F0;margin-top:4px;padding-top:6px;text-align:right">
        <span @click="clear" style="font-size:11px;color:#BDBDBD;cursor:pointer;padding:2px 8px">清除</span>
        <span @click="open=false" style="font-size:11px;color:#0F6CBD;cursor:pointer;padding:2px 8px">完成</span>
      </div>
    </div>
  </div>
</template>
