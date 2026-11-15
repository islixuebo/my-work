import { createApp } from 'vue'
import App from './App.vue'

// 说明：项目目标为 Vue Vapor Mode。截至当前（Vue 3.5 稳定 / 3.6 RC），
// npm 官方包尚未提供稳定的 `vue/vapor` createVaporApp 入口与 vite 编译插件，
// 故先以标准 createApp 运行（组件代码与 Vapor 兼容）。待官方 Vapor 工具链稳定后，
// 仅需替换本文件的 createApp -> createVaporApp（from 'vue/vapor'）即可启用。
createApp(App).mount('#app')
