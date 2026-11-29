import { createRouter, createWebHashHistory } from 'vue-router'

// 路由只承载当前 tab 状态；页面组件仍由 App.vue 按 tab 渲染。
// Hash 模式使静态部署刷新时无需服务端 fallback。
const paths = ['home', 'my', 'plan', 'digital', 'requirements', 'meeting', 'sine', 'sinedb', 'users', 'aiaccounts', 'credentials', 'config'] as const
export type TabKey = typeof paths[number]
type TabPath = `/${TabKey}`

const Empty = { render: () => null }

export const router = createRouter({
  history: createWebHashHistory(),
  routes: [
    { path: '/', redirect: '/home' },
    ...paths.map(p => ({ path: '/' + p, component: Empty })),
    { path: '/:pathMatch(.*)*', redirect: '/home' }
  ]
})

export function isTabPath(path: string): path is TabPath {
  return paths.some(p => '/' + p === path)
}

export function tabFromPath(path: string): TabKey {
  return isTabPath(path) ? (path.slice(1) as TabKey) : 'home'
}

export function pathFromTab(tab: TabKey): TabPath {
  return '/' + tab as TabPath
}
