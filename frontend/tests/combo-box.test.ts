import { act, createElement, useState } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { ComboBox } from '../src/components/Select'

beforeEach(() => vi.stubGlobal('IS_REACT_ACT_ENVIRONMENT', true))
afterEach(() => vi.unstubAllGlobals())

it('searches localized font aliases, saves the family value, and keeps a cleared input empty', async () => {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  function Picker() {
    const [value, setValue] = useState('')
    return createElement('div', { 'data-family': value }, createElement(ComboBox, {
      value, onChange: setValue, placeholder: '跟随主题', options: [
        { value: '', label: '跟随主题' },
        { value: 'KaiTi', label: '楷体', searchText: '楷體' }
      ]
    }))
  }
  try {
    await act(async () => root.render(createElement(Picker)))
    const input = host.querySelector('input')!
    expect(input.value).toBe('')
    const type = async (text: string) => act(async () => {
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(input, text)
      input.dispatchEvent(new Event('input', { bubbles: true }))
    })
    for (const query of ['楷', 'Kai', '楷體']) {
      await type(query)
      expect(document.querySelector('[role="option"]')?.textContent).toBe('楷体')
    }
    await act(async () => (document.querySelector('[role="option"]') as HTMLElement).click())
    expect(host.firstElementChild?.getAttribute('data-family')).toBe('KaiTi')
    expect(input.value).toBe('楷体')
    await type('')
    expect(input.value).toBe('')
  } finally {
    await act(async () => root.unmount())
    host.remove()
  }
})

it('supports selecting preset image asset directories or typing a custom directory', async () => {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  const options = [
    { value: 'assets', label: 'assets', hint: '当前文档目录', searchText: '默认 文档 目录 assets' },
    { value: '${filename}.assets', label: '${filename}.assets', hint: '按文档名称', searchText: '文档名 文件名 同名 typora assets' }
  ]
  function Picker() {
    const [value, setValue] = useState('assets')
    return createElement('div', { 'data-dir': value }, createElement(ComboBox, {
      value, onChange: setValue, placeholder: 'assets', ariaLabel: '图片目录', options
    }))
  }
  try {
    await act(async () => root.render(createElement(Picker)))
    const input = host.querySelector('input')!
    const toggle = host.querySelector('button.combo-toggle') as HTMLButtonElement
    expect(input.value).toBe('assets')

    // 打开下拉列表，包含 assets 和 ${filename}.assets 两个预设
    await act(async () => toggle.click())
    const rendered = Array.from(document.querySelectorAll('[role="option"] .select-item-label')).map((el) => el.textContent)
    expect(rendered).toEqual(['assets', '${filename}.assets'])

    // 选择 ${filename}.assets
    await act(async () => (document.querySelectorAll('[role="option"]')[1] as HTMLElement).click())
    expect(host.firstElementChild?.getAttribute('data-dir')).toBe('${filename}.assets')
    expect(input.value).toBe('${filename}.assets')

    // 直接输入自定义目录
    await act(async () => {
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(input, 'images/${filename}')
      input.dispatchEvent(new Event('input', { bubbles: true }))
    })
    expect(host.firstElementChild?.getAttribute('data-dir')).toBe('images/${filename}')
  } finally {
    await act(async () => root.unmount())
    host.remove()
  }
})
