import { ref, computed, type Ref } from 'vue'

/**
 * 通用表头排序：传入数据 ref 与取值函数，返回排序状态、sortBy、sorted。
 * valueOf 可处理特殊列（如「关注」用 focusSet 判断）。
 */
export function useTableSort<T>(
  items: Ref<T[]>,
  valueOf: (item: T, key: string) => string | number = (item: any, key) => item[key]
) {
  const sortKey = ref<string>('')
  const sortDir = ref<'asc' | 'desc'>('asc')

  function sortBy(key: string) {
    if (sortKey.value === key) {
      sortDir.value = sortDir.value === 'asc' ? 'desc' : 'asc'
    } else {
      sortKey.value = key
      sortDir.value = 'asc'
    }
  }

  function icon(key: string): string {
    if (sortKey.value !== key) return '↕'
    return sortDir.value === 'asc' ? '↑' : '↓'
  }

  const sorted = computed(() => {
    if (!sortKey.value) return items.value
    const arr = [...items.value]
    const k = sortKey.value
    const dir = sortDir.value === 'asc' ? 1 : -1
    arr.sort((a, b) => {
      const av = valueOf(a, k) ?? ''
      const bv = valueOf(b, k) ?? ''
      const na = Number(av), nb = Number(bv)
      if (av !== '' && bv !== '' && !isNaN(na) && !isNaN(nb)) return (na - nb) * dir
      return String(av).localeCompare(String(bv), 'zh-CN') * dir
    })
    return arr
  })

  return { sortKey, sortDir, sortBy, icon, sorted }
}
