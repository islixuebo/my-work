# Fluent Design 视觉重构 — 设计规范文档

- 日期：2026-11-17
- 状态：待实施（本文档是视觉重构的唯一权威依据，AI 开发时**必须**按本文档的令牌与组件规范执行）
- 范围：`web/` 前端全部页面的视觉层重构；**不改任何业务逻辑、接口与数据结构**
- 技术约束：Vue 3.5 + Vite，现有样式以内联 style 为主。本次**不引入** Fluent UI 组件库，用「设计令牌 + 共享样式常量」纯手工实现 Fluent 风格

---

## 1. Fluent Design 核心原则（落地取舍）

| 原则 | 在本项目的落地方式 |
|---|---|
| Light（光线） | 白色卡片 + 浅灰画布分层，唯一品牌蓝作为焦点光源 |
| Depth（深度） | 两级阴影：卡片轻投影、弹窗重投影；不用毛玻璃（性能与可读性优先） |
| Motion（动效） | 仅交互动效：hover 100ms、弹窗淡入 150ms，缓动 `cubic-bezier(0.33,0,0.67,1)` |
| Material（材质） | 不用 Acrylic 拟物材质，用「纯色 + 细边框」等效 |
| Scale（尺度） | 4px 间距栅格；信息密度优先（个人工具，非展示型产品） |

## 2. 设计令牌（Design Tokens）

**实施产物**：新建 `web/src/styles/tokens.ts` 导出以下常量，全站引用，禁止散落硬编码色值。

### 2.1 色彩

```ts
export const color = {
  // 品牌（Fluent 2 品牌蓝）
  brand: '#0F6CBD',
  brandHover: '#115EA3',
  brandPressed: '#0C3B5E',
  brandSubtle: '#EBF3FC',      // 选中底 / 信息底
  brandSubtleHover: '#DEECF9',

  // 中性色
  textPrimary: '#242424',      // 主文字
  textSecondary: '#616161',    // 次要文字（表头、说明）
  textDisabled: '#BDBDBD',
  stroke: '#D1D1D1',           // 控件边框
  divider: '#E0E0E0',          // 分隔线（更浅的用 #F0F0F0）
  surface: '#FFFFFF',          // 卡片/控件表面
  canvas: '#F5F5F5',           // 页面画布
  hover: '#F5F5F5',            // 通用悬停底
  selected: '#EBF3FC',         // 列表选中底（也可用 #F5F5F5+左侧品牌条，见 3.2）

  // 语义色
  success: '#0E700E',
  warning: '#BC4B00',
  danger: '#C50F1F',
  dangerSubtle: '#FDF3F4',

  // 功能保留色（非 Fluent 标准色，项目自定义）
  aiAccent: '#6264A7',         // AI 功能专用紫（周报/摘要/风险分析）
  aiAccentSubtle: '#F5F4FB',
  focusStar: '#D97706',        // ★ 关注标识，保留现有琥珀色
}
```

### 2.2 字体

```ts
export const font = {
  family: `'Segoe UI', 'Segoe UI Web (中文)', -apple-system, 'PingFang SC', 'Microsoft YaHei', sans-serif`,
  // 字阶（已按本项目信息密度定稿，不得自行改回大字号）
  title:  '18px',   // 页面标题 h2，600
  heading:'14px',   // 区块/分组标题 h3，600
  body:   '13px',   // 正文、按钮、输入框、筛选标签
  caption:'12px',   // 表格单元格、AI 输出正文
  small:  '11px',   // 表头、辅助说明、时间戳
  micro:  '10px',   // 排序图标等最小元素
  kpi:    '20px',   // KPI 卡片大数字，600
}
```

### 2.3 圆角 / 阴影 / 间距 / 动效

```ts
export const radius = { control: '4px', card: '8px' }        // 按钮/输入 4px；卡片/弹窗/表格容器 8px
export const spacing = { unit: 4 }                            // 所有 padding/gap 取 4 的倍数
export const shadow = {
  card:  '0 1px 2px rgba(0,0,0,.14), 0 0 2px rgba(0,0,0,.12)',          // 卡片
  dialog:'0 8px 16px rgba(0,0,0,.14), 0 0 2px rgba(0,0,0,.12)',         // 弹窗
}
export const motion = '100ms cubic-bezier(0.33,0,0.67,1)'     // hover 等 micro-interaction
```

## 3. 组件规范

### 3.1 全局框架（App.vue）

- 顶栏：高 56px 不变，背景 `surface`，底边 1px `divider`；站点标题 `title` 字阶
- 侧栏：宽 180px 不变，背景 `surface`，右边 1px `divider`
  - 菜单项：`body` 字阶，默认 `textPrimary`；hover 底 `hover`；选中 = **左侧 3px `brand` 竖条 + 底 `hover` + 文字 `brand` + 600**
  - 「项目管理」分组标题 600；子项保持缩进 26px
- 画布：`canvas` 背景

### 3.2 卡片（section/分组容器）

- 背景 `surface`、边框 1px `divider`、圆角 `card`、阴影 `card`、内边距 16px
- 分组标题（Epic/核对分组）：`heading` 字阶、色 `brand`；右侧条数说明 `small`、`textSecondary`

### 3.3 按钮

| 类型 | 常态 | hover | pressed | 用途 |
|---|---|---|---|---|
| Primary | 底 `brand`、白字、无边框 | `brandHover` | `brandPressed` | 保存、生成基线 |
| Secondary | 白底、1px `stroke` 边框、`textPrimary` | 底 `hover` | 底 `#EBEBEB` | 测试连接、刷新、AI 风险分析 |
| Subtle | 无边框无底、`textPrimary` | 底 `hover` | — | 清除、收起摘要、行内小操作 |
| AI 按钮 | 同 Secondary 但描边与文字用 `aiAccent` | 底 `aiAccentSubtle` | — | AI 摘要/周报/风险分析 |

- 统一：圆角 `control`、字号 `body`、padding `5px 14px`（小按钮 `3px 10px`）、禁用 opacity 0.4 + cursor not-allowed
- 所有按钮加 `transition: background-color 100ms, border-color 100ms`

### 3.4 输入框 / 下拉（MultiSelect）

- 输入框：白底、1px `stroke`、圆角 `control`、字号 `body`、padding 6px 10px；**focus**：边框 `brand` + `box-shadow: 0 2px 0 0 var(brand)`（底边 2px 品牌条效果）
- MultiSelect 触发按钮：同 Secondary；已选值时文字与边框用 `brand`
- 下拉面板：白底、1px `stroke`、圆角 `card`、阴影 `dialog`；选项 hover 底 `hover`；「无选项」用 `textSecondary`+`small`

### 3.5 表格（全站列表统一）

- 容器：白底、1px `divider`、圆角 `card`、`table-layout:fixed` + colgroup 列宽保持现状
- 表头：底 `#FAFAFA`、字 `caption`（12px，与单元格统一）/600、色 `textSecondary`、padding 6px 12px
- 单元格：字 `caption`、padding 8px 12px；截断列 ellipsis + `title` 悬停（现状保留）
- 行：分隔线 1px `#F0F0F0`；**行 hover 整行底 `hover`**（当前缺失，需补）
- 状态文字：完成 `success`、逾期 `danger` + 600、其余 `textPrimary`
- 链接（Key）：`brand`，hover 加下划线

### 3.6 状态徽标（已配置/未配置等）

- 圆角胶囊（999px）、padding 2px 10px、字号 `small`
- 成功：底 `#F0FDF4`、字 `success`、边 `#BBF7D0`；警告：底 `#FFF8F0`、字 `warning`、边 `#F8D8C0`
- 现有 badge() 函数改用令牌值

### 3.7 Tab（配置管理页）

- 页签：`body` 字阶；未选中 `textSecondary`；选中 `brand` + 600 + 底部 2px `brand` 下划线
- 页签右侧状态圆点：7px，已配置 `success` / 未配置 `warning`

### 3.8 对话框（EditIssueDialog 等）

- 遮罩 `rgba(0,0,0,.4)`；面板白底、圆角 `card`、阴影 `dialog`、宽 min(560px, 92vw)
- 入场动效：opacity 0→1 + scale .98→1，150ms
- 弹窗内标题 `heading`/600；经办人建议浮层样式同下拉面板

### 3.9 消息提示（操作反馈）

- 成功：字 `success`；失败：字 `danger`，可加 `dangerSubtle` 底；字号 `body`
- AI 生成中：文字用 `aiAccent`，如「DeepSeek 正在生成周报，请稍候…」

## 4. 旧值 → 新值 迁移速查表（AI 批量替换用）

| 旧值 | 新值 | 说明 |
|---|---|---|
| `#1a73e8`（品牌蓝） | `#0F6CBD` | 链接、选中、主按钮、Epic 标题 |
| `#e8f0fe`（选中底） | `#F5F5F5` + 左侧 3px 品牌条 | 侧栏选中 |
| `#7c3aed` / `#d8b4fe` / `#faf5ff`（AI 紫） | `#6264A7` / `#B6B3DC` / `#F5F4FB` | AI 按钮、摘要面板、周报框 |
| `#f5f6f8`（画布） | `#F5F5F5` | body 背景 |
| `#e5e6eb`（边框） | `#E0E0E0` | 卡片/表格边框、分隔线 |
| `#f0f1f2`（行分隔） | `#F0F0F0` | 行分隔线 |
| `#374151` / `#1f2329`（正文） | `#242424` | 主文字 |
| `#6b7280` / `#9ca3af`（次要） | `#616161` / `#BDBDBD` | 次要/占位文字 |
| `#b91c1c` / `#fef2f2` / `#fecaca`（错误） | `#C50F1F` / `#FDF3F4` / `#F1B9B9` | 错误提示、逾期 |
| `#15803d`（成功） | `#0E700E` | 完成状态、成功消息 |
| `#b45309` / `#fffbeb` / `#fcd34d`（琥珀警示） | `#BC4B00` / `#FFF8F0` / `#F8D8C0` | 关注区块、警告消息 |
| `borderRadius:6 / 8 / 10` | 控件 4 / 容器 8 | 按钮输入 4，卡片弹窗表格容器 8 |
| `#d97706`（★） | 保留 | 关注标识色不迁移 |

**字号不迁移**：§2.2 字阶已是定稿（刚完成的全站缩字），Fluent 迁移只动颜色/圆角/阴影/间距，不动字号。

## 5. 分阶段实施计划（AI 执行顺序）

1. **令牌层**：新建 `web/src/styles/tokens.ts`（§2 全部常量）+ `web/src/styles/global.css`（body 字体栈与画布色、`*{box-sizing:border-box}`、`a` 全局色、按钮/输入通用 transition），在 `main.ts` 引入
2. **框架层**：App.vue 顶栏/侧栏按 §3.1 重构（选中态加左侧品牌竖条）
3. **组件层**：MultiSelect（§3.4）、EditIssueDialog（§3.8）、HomePage 的 KPI 卡片（白底+`card` 阴影+圆角 8）
4. **页面层**（逐页替换，每页替换后 `vue-tsc` 通过再下一页）：HomePage → WeekPlanPage → DigitalProjectsPage → RequirementsPage → MyTasksPage → MeetingPage → AiAccountsPage → ConfigPage
5. **清理**：全站 grep 速查表旧值（`#1a73e8|#7c3aed|borderRadius:10` 等）应归零（★ 色 `#d97706` 除外）

**替换纪律**：
- 只动视觉（颜色/圆角/阴影/间距/边框），不动结构与逻辑
- 值必须引用 tokens 常量或与令牌一致的硬编码（过渡期允许硬编码，最终以 grep 归零为准）
- 每步完成后运行 `npx vue-tsc --noEmit` 必须通过

## 6. 验收清单

- [ ] 全站无 `#1a73e8`/`#7c3aed` 等速查表旧值残留（★ 除外）
- [ ] 主按钮 hover 有 100ms 渐变；表格行 hover 有底色
- [ ] 输入框 focus 出现品牌色底边条
- [ ] 卡片统一 8px 圆角 + 轻投影；弹窗重投影
- [ ] 侧栏选中项有左侧 3px 品牌竖条
- [ ] AI 相关元素全部为 `#6264A7` 紫系
- [ ] 字号与 §2.2 完全一致（列表 12px/表头 11px 不回弹）
- [ ] `vue-tsc --noEmit` 通过；所有页面功能手测无回归

## 7. 明确不做（Scope 界定）

- 不引入 `@fluentui/*` 任何组件库；不引入 Tailwind/UnoCSS
- 不加暗色主题、不加 Acrylic 毛玻璃、不加复杂微动效（视差/涟漪）
- 不改布局结构（侧栏宽度、表格列宽、页面栅格均保持现状）
- 不改任何 API、store、业务逻辑
