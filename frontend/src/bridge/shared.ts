export function toBase64(data: ArrayBuffer): string {
  const bytes = new Uint8Array(data)
  let binary = ''
  for (let i = 0; i < bytes.length; i += 0x8000) binary += String.fromCharCode(...bytes.subarray(i, i + 0x8000))
  return btoa(binary)
}

/** 富文本复制：优先异步剪贴板接口，不支持时退回选区复制 */
export async function writeHtml(html: string, text: string) {
  if (typeof ClipboardItem !== 'undefined' && navigator.clipboard?.write) {
    try {
      await navigator.clipboard.write([
        new ClipboardItem({
          'text/html': new Blob([html], { type: 'text/html' }),
          'text/plain': new Blob([text], { type: 'text/plain' })
        })
      ])
      return
    } catch {
      // 继续尝试选区复制
    }
  }
  const holder = document.createElement('div')
  holder.contentEditable = 'true'
  holder.style.cssText = 'position:fixed;left:-99999px;top:0;opacity:0'
  holder.innerHTML = html
  document.body.appendChild(holder)
  const selection = window.getSelection()
  const saved = selection && selection.rangeCount ? selection.getRangeAt(0) : null
  const range = document.createRange()
  range.selectNodeContents(holder)
  selection?.removeAllRanges()
  selection?.addRange(range)
  const ok = document.execCommand('copy')
  selection?.removeAllRanges()
  if (saved) selection?.addRange(saved)
  holder.remove()
  if (!ok) throw new Error('无法写入剪贴板')
}

export async function writeImage(dataUrl: string) {
  const blob = await (await fetch(dataUrl)).blob()
  await navigator.clipboard.write([new ClipboardItem({ [blob.type || 'image/png']: blob })])
}

export const DESKTOP_SHORTCUTS: { key: string; shift?: boolean; action: string }[] = [
  { key: 'n', action: 'new-file' },
  { key: 'n', shift: true, action: 'new-window' },
  { key: 'o', action: 'open-file' },
  { key: 'o', shift: true, action: 'open-folder' },
  { key: 's', action: 'save' },
  { key: 's', shift: true, action: 'save-as' },
  { key: ',', action: 'settings' },
  { key: 'f', action: 'find' },
  { key: 'h', action: 'replace' },
  { key: '\\', action: 'toggle-sidebar' },
  { key: '/', action: 'toggle-source' },
  { key: 'f', shift: true, action: 'toggle-focus' },
  { key: 'j', action: 'toggle-ai' },
  { key: 'c', shift: true, action: 'copy-wechat' },
  { key: 'e', shift: true, action: 'publish-wechat' },
  { key: 'p', shift: true, action: 'export' }
]

/** 浏览器中避开 Cmd/Ctrl+N、W、T 等保留键 */
export const WEB_SHORTCUTS: { key: string; shift?: boolean; action: string }[] = [
  { key: 's', action: 'save' },
  { key: 's', shift: true, action: 'save-as' },
  { key: ',', action: 'settings' },
  { key: 'f', action: 'find' },
  { key: 'h', action: 'replace' },
  { key: '\\', action: 'toggle-sidebar' },
  { key: '/', action: 'toggle-source' },
  { key: 'f', shift: true, action: 'toggle-focus' },
  { key: 'j', action: 'toggle-ai' },
  { key: 'c', shift: true, action: 'copy-wechat' },
  { key: 'e', shift: true, action: 'publish-wechat' },
  { key: 'p', shift: true, action: 'export' }
]
