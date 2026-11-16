import { ref } from 'vue'

/** 树形所需的最小任务字段，Issue/RelatedTask/FocusTask 均满足。 */
export interface TreeItem {
  key: string
  type?: string
  parentKey?: string
  epicKey?: string
}

export interface TreeRow<T extends TreeItem = TreeItem> {
  it: T
  depth: number
  expandable: boolean
}

/**
 * 把一组任务按 子任务(parentKey) → 父任务 → Epic(epicKey) → 顶层 的层级扁平化为行。
 * 仅当父节点/Epic 在同一组内时才挂接，否则该任务作为顶层（分组过滤后的自然降级）。
 * compare 可选：同层内自定义排序（不传则按 key）。
 */
export function buildIssueTree<T extends TreeItem>(
  items: T[],
  collapsed: Set<string>,
  compare?: (a: TreeItem, b: TreeItem) => number
): TreeRow<T>[] {
  const byKey = new Map<string, T>()
  for (const i of items) byKey.set(i.key, i)

  const childrenOf = new Map<string, T[]>()
  const roots: T[] = []
  for (const i of items) {
    const pk = i.parentKey
    if (pk && pk !== i.key && byKey.has(pk)) {
      if (!childrenOf.has(pk)) childrenOf.set(pk, [])
      childrenOf.get(pk)!.push(i)
      continue
    }
    const ek = i.epicKey
    if (ek && ek !== i.key && byKey.has(ek)) {
      if (!childrenOf.has(ek)) childrenOf.set(ek, [])
      childrenOf.get(ek)!.push(i)
      continue
    }
    roots.push(i)
  }

  const sortList = (arr: T[]) => [...arr].sort((a, b) => {
    const ca = childrenOf.get(a.key)?.length ?? 0
    const cb = childrenOf.get(b.key)?.length ?? 0
    if (ca !== cb) return cb - ca // 有子节点的（父任务/Epic）在前
    const by = compare ? compare(a, b) : 0
    return by !== 0 ? by : a.key.localeCompare(b.key)
  })

  const rows: TreeRow<T>[] = []
  const walk = (list: T[], depth: number) => {
    for (const it of sortList(list)) {
      const kids = childrenOf.get(it.key) || []
      rows.push({ it, depth, expandable: kids.length > 0 })
      if (kids.length && !collapsed.has(it.key)) walk(kids, depth + 1)
    }
  }
  walk(roots, 0)
  return rows
}

/**
 * 生成「按用户选中列排序」的比较器，供树形同层排序使用。
 * sortKey/sortDir 来自 useTableSort；focus 列用 focusSet 判断。
 */
export function columnCompare(
  sortKey: string,
  sortDir: 'asc' | 'desc',
  focusSet?: Set<string>
): ((a: TreeItem, b: TreeItem) => number) | undefined {
  if (!sortKey) return undefined
  const val = (i: TreeItem): string | number =>
    sortKey === 'focus' ? (focusSet?.has(i.key) ? 1 : 0) : ((i as any)[sortKey] ?? '')
  return (a, b) => {
    const av = val(a), bv = val(b)
    const na = Number(av), nb = Number(bv)
    const dir = sortDir === 'asc' ? 1 : -1
    if (av !== '' && bv !== '' && !isNaN(na) && !isNaN(nb)) return (na - nb) * dir
    return String(av).localeCompare(String(bv), 'zh-CN') * dir
  }
}

/** 各页面共享的折叠状态与切换（ref 保证响应式）。 */
export function useTreeCollapse() {
  const collapsed = ref<Set<string>>(new Set())
  function toggleNode(key: string) {
    const next = new Set(collapsed.value)
    if (next.has(key)) next.delete(key)
    else next.add(key)
    collapsed.value = next
  }
  return { collapsed, toggleNode }
}
