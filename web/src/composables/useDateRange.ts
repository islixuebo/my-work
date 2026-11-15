import { ref, reactive } from 'vue'

// 时间范围筛选：开始/结束任一为空表示不限制；空日期任务在启用范围时不匹配。
export function useDateRange() {
  const startDate = ref('')
  const endDate = ref('')

  function inRange(date: string): boolean {
    if (!startDate.value && !endDate.value) return true
    const d = date || ''
    if (startDate.value && (!d || d < startDate.value)) return false
    if (endDate.value && (!d || d > endDate.value)) return false
    return true
  }

  function clear() {
    startDate.value = ''
    endDate.value = ''
  }

  // reactive 包装使模板中 dateRange.startDate 自动解包，v-model 可直接绑定
  return reactive({ startDate, endDate, inRange, clear })
}
