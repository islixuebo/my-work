import { createApp } from 'vue'
import App from './App.vue'
import { router } from './router'
import './styles/global.css'
import { color, shadow, motion } from './styles/tokens'

// 设计令牌作为 CSS 变量唯一来源（global.css 中的 :root 值作为无 JS 时的兜底）
const vars: Record<string, string> = {
  '--brand': color.brand, '--brand-hover': color.brandHover, '--brand-pressed': color.brandPressed,
  '--brand-subtle': color.brandSubtle, '--text-primary': color.textPrimary, '--text-secondary': color.textSecondary,
  '--text-disabled': color.textDisabled, '--stroke': color.stroke, '--divider': color.divider,
  '--surface': color.surface, '--canvas': color.canvas, '--hover': color.hover,
  '--success': color.success, '--warning': color.warning, '--danger': color.danger, '--danger-subtle': color.dangerSubtle,
  '--ai-accent': color.aiAccent, '--ai-accent-subtle': color.aiAccentSubtle,
  '--shadow-card': shadow.card, '--shadow-dialog': shadow.dialog, '--motion': motion,
}
for (const [k, v] of Object.entries(vars)) document.documentElement.style.setProperty(k, v)

// 说明：项目目标为 Vue Vapor Mode。截至当前（Vue 3.5 稳定 / 3.6 RC），
// npm 官方包尚未提供稳定的 `vue/vapor` createVaporApp 入口与 vite 编译插件，
// 故先以标准 createApp 运行（组件代码与 Vapor 兼容）。待官方 Vapor 工具链稳定后，
// 仅需替换本文件的 createApp -> createVaporApp（from 'vue/vapor'）即可启用。
router.isReady().then(() => createApp(App).use(router).mount('#app'))
