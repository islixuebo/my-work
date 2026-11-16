// Fluent Design 设计令牌（规范见 docs/superpowers/specs/2026-11-17-fluent-design-redesign.md）
// 全站视觉值以本文件为权威来源；临时内联硬编码须与此处保持一致。

export const color = {
  brand: '#0F6CBD',
  brandHover: '#115EA3',
  brandPressed: '#0C3B5E',
  brandSubtle: '#EBF3FC',
  brandSubtleHover: '#DEECF9',

  textPrimary: '#242424',
  textSecondary: '#616161',
  textDisabled: '#BDBDBD',
  stroke: '#D1D1D1',
  divider: '#E0E0E0',
  surface: '#FFFFFF',
  canvas: '#F5F5F5',
  hover: '#F5F5F5',
  selected: '#EBF3FC',

  success: '#0E700E',
  warning: '#BC4B00',
  danger: '#C50F1F',
  dangerSubtle: '#FDF3F4',

  aiAccent: '#6264A7',
  aiAccentSubtle: '#F5F4FB',
  focusStar: '#D97706',
} as const

export const font = {
  family: "'Segoe UI', 'Segoe UI Web (中文)', -apple-system, 'PingFang SC', 'Microsoft YaHei', sans-serif",
  title: '18px',
  heading: '14px',
  body: '13px',
  caption: '12px',
  small: '11px',
  micro: '10px',
  kpi: '20px',
} as const

export const radius = { control: '4px', card: '8px' } as const

export const spacing = { unit: 4 } as const

export const shadow = {
  card: '0 1px 2px rgba(0,0,0,.14), 0 0 2px rgba(0,0,0,.12)',
  dialog: '0 8px 16px rgba(0,0,0,.14), 0 0 2px rgba(0,0,0,.12)',
} as const

export const motion = '100ms cubic-bezier(0.33,0,0.67,1)' as const
