// 全局单元格悬浮提示：悬停 td/th 显示完整内容，并支持一键复制。
// 用事件委托实现，所有页面的表格自动生效。
let tip: HTMLDivElement | null = null
let body: HTMLDivElement
let copyBtn: HTMLButtonElement
let currentTd: HTMLElement | null = null
let currentText = ''
let hideTimer: ReturnType<typeof setTimeout> | null = null

function build() {
  tip = document.createElement('div')
  tip.style.cssText = 'position:fixed;z-index:9999;background:#fff;border:1px solid #d1d5db;border-radius:8px;box-shadow:0 4px 16px rgba(0,0,0,.15);padding:8px 10px;font-size:13px;color:#1f2329;max-width:520px;display:none;line-height:1.6'
  body = document.createElement('div')
  body.style.cssText = 'white-space:pre-wrap;word-break:break-all;max-height:300px;overflow:auto'
  copyBtn = document.createElement('button')
  copyBtn.textContent = '复制'
  copyBtn.style.cssText = 'margin-top:6px;padding:3px 10px;border:1px solid #1a73e8;background:#fff;color:#1a73e8;border-radius:6px;cursor:pointer;font-size:12px'
  copyBtn.onclick = async () => {
    try {
      await navigator.clipboard.writeText(currentText)
      copyBtn.textContent = '已复制 ✓'
    } catch {
      copyBtn.textContent = '复制失败'
    }
    setTimeout(() => { copyBtn.textContent = '复制' }, 1500)
  }
  tip.appendChild(body)
  tip.appendChild(copyBtn)
  // 鼠标移入气泡不消失，移出才隐藏
  tip.addEventListener('mouseenter', () => { if (hideTimer) { clearTimeout(hideTimer); hideTimer = null } })
  tip.addEventListener('mouseleave', hide)
  document.body.appendChild(tip)
}

function hide() {
  if (tip) tip.style.display = 'none'
  currentTd = null
}

function show(target: HTMLElement, text: string) {
  if (!tip) build()
  if (currentTd === target && tip!.style.display !== 'none') return // 同一单元格内移动不重排
  currentTd = target
  currentText = text
  body!.textContent = text
  tip!.style.display = 'block'
  const r = target.getBoundingClientRect()
  const tw = tip!.offsetWidth
  const th = tip!.offsetHeight
  let left = Math.min(Math.max(8, r.left), window.innerWidth - tw - 8)
  let top = r.top - th - 8
  if (top < 8) top = Math.min(r.bottom + 8, window.innerHeight - th - 8)
  tip!.style.left = left + 'px'
  tip!.style.top = top + 'px'
}

function scheduleHide() {
  if (hideTimer) clearTimeout(hideTimer)
  hideTimer = setTimeout(() => { hide(); hideTimer = null }, 150)
}

export function installCellTip() {
  if (typeof document === 'undefined' || (document.body as any).__cellTipInstalled) return
  ;(document.body as any).__cellTipInstalled = true
  document.addEventListener('mouseover', (e) => {
    const el = (e.target as HTMLElement | null)?.closest?.('td, th') as HTMLElement | null
    if (!el) { scheduleHide(); return }
    if (hideTimer) { clearTimeout(hideTimer); hideTimer = null }
    // title 属性里通常存的就是完整文本，优先取用；移除属性避免原生 tooltip 双重显示
    const attr = el.getAttribute('title')
    const full = (attr ?? el.textContent ?? '').trim()
    if (attr !== null) el.removeAttribute('title')
    if (!full) { hide(); return }
    show(el, full)
  })
}
