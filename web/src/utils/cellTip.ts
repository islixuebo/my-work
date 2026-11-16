// 全局单元格交互：悬停 td/th 显示完整文本气泡；点击单元格即复制完整文本（toast 反馈）。
// 用事件委托实现，所有页面的表格自动生效。
let tip: HTMLDivElement | null = null
let toast: HTMLDivElement | null = null
let toastTimer: ReturnType<typeof setTimeout> | null = null
let currentTd: HTMLElement | null = null
let hideTimer: ReturnType<typeof setTimeout> | null = null

function buildTip() {
  tip = document.createElement('div')
  tip.style.cssText = 'position:fixed;z-index:9999;background:#FFFFFF;border:1px solid #D1D1D1;border-radius:8px;box-shadow:0 8px 16px rgba(0,0,0,.14),0 0 2px rgba(0,0,0,.12);padding:8px 10px;font-size:13px;color:#242424;max-width:520px;display:none;line-height:1.6;white-space:pre-wrap;word-break:break-all;max-height:300px;overflow:auto'
  tip.addEventListener('mouseenter', () => { if (hideTimer) { clearTimeout(hideTimer); hideTimer = null } })
  tip.addEventListener('mouseleave', hide)
  document.body.appendChild(tip)
}

function buildToast() {
  toast = document.createElement('div')
  toast.style.cssText = 'position:fixed;z-index:10000;left:50%;bottom:36px;transform:translateX(-50%);background:#242424;color:#FFFFFF;border-radius:8px;padding:8px 16px;font-size:13px;display:none;box-shadow:0 8px 16px rgba(0,0,0,.14),0 0 2px rgba(0,0,0,.12)'
  document.body.appendChild(toast)
}

function showToast(msg: string) {
  if (!toast) buildToast()
  toast!.textContent = msg
  toast!.style.display = 'block'
  if (toastTimer) clearTimeout(toastTimer)
  toastTimer = setTimeout(() => { toast!.style.display = 'none'; toastTimer = null }, 1200)
}

// 剪贴板写入：非安全上下文没有 navigator.clipboard，降级用 execCommand
async function copyText(text: string) {
  if (!text) return
  let ok = false
  try {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(text)
      ok = true
    }
  } catch { /* 降级 */ }
  if (!ok) {
    try {
      const ta = document.createElement('textarea')
      ta.value = text
      ta.style.cssText = 'position:fixed;left:-9999px;top:0'
      document.body.appendChild(ta)
      ta.select()
      ok = document.execCommand('copy')
      document.body.removeChild(ta)
    } catch { ok = false }
  }
  showToast(ok ? '已复制 ✓' : '复制失败')
}

function hide() {
  if (tip) tip.style.display = 'none'
  currentTd = null
}

function show(target: HTMLElement, text: string) {
  if (!tip) buildTip()
  if (currentTd === target && tip!.style.display !== 'none') return // 同一单元格内移动不重排
  currentTd = target
  tip!.textContent = text
  tip!.style.display = 'block'
  const r = target.getBoundingClientRect()
  const tw = tip!.offsetWidth
  const th = tip!.offsetHeight
  const left = Math.min(Math.max(8, r.left), window.innerWidth - tw - 8)
  let top = r.top - th - 8
  if (top < 8) top = Math.min(r.bottom + 8, window.innerHeight - th - 8)
  tip!.style.left = left + 'px'
  tip!.style.top = top + 'px'
}

function scheduleHide() {
  if (hideTimer) clearTimeout(hideTimer)
  hideTimer = setTimeout(() => { hide(); hideTimer = null }, 150)
}

// 可复制单元格：有实际文本（≥2字符）且不含操作按钮（★/✎ 等图标格跳过）
function copyable(el: HTMLElement): string {
  const full = (el.textContent ?? '').trim()
  if (full.length < 2 || el.querySelector('button')) return ''
  return full
}

export function installCellTip() {
  if (typeof document === 'undefined' || (document.body as any).__cellTipInstalled) return
  ;(document.body as any).__cellTipInstalled = true
  document.addEventListener('mouseover', (e) => {
    const el = (e.target as HTMLElement | null)?.closest?.('td, th') as HTMLElement | null
    if (!el) { scheduleHide(); return }
    if (hideTimer) { clearTimeout(hideTimer); hideTimer = null }
    const full = copyable(el)
    if (!full) { hide(); return }
    // 移除单元格上的原生 title，避免浏览器提示与气泡双重显示
    if (el.hasAttribute('title')) el.removeAttribute('title')
    show(el, full)
  })
  // 点击单元格复制完整文本；点在链接上时不复制（链接自身有跳转行为）
  document.addEventListener('click', (e) => {
    const target = e.target as HTMLElement | null
    if (!target || target.closest('a, button')) return
    const el = target.closest?.('td, th') as HTMLElement | null
    if (!el) return
    const full = copyable(el)
    if (full) copyText(full)
  })
}
