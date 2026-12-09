import { act, createElement, useState } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { OutlinePanel } from '../src/components/OutlinePanel'
import {
  DEFAULT_OUTLINE_RANGE,
  buildOutlineModel,
  collapseAllNodes,
  expandAllNodes,
  expandAncestorsForNode,
  formatOutlineRange,
  getVisibleOutlineNodes,
  normalizeLevelRange,
  resolveDisplayedActiveKey,
  resolveFilteredActiveNode,
  type OutlineHeading,
  type OutlineLevelRange
} from '../src/lib/outline'

const API_DOC_HEADINGS: OutlineHeading[] = [
  { level: 1, text: 'API 手册' }, // 0
  { level: 2, text: '用户模块' }, // 1
  { level: 3, text: 'GET /users' }, // 2
  { level: 4, text: '请求参数' }, // 3
  { level: 4, text: '响应示例' }, // 4
  { level: 5, text: '错误码' }, // 5
  { level: 3, text: 'POST /users' }, // 6
  { level: 4, text: '请求参数' }, // 7
  { level: 2, text: '订单模块' }, // 8
  { level: 3, text: 'GET /orders' } // 9
]

describe('outline tree and filter logic', () => {
  it('builds hierarchical tree with stable unique keys even for duplicate titles and skipped levels', () => {
    const headings: OutlineHeading[] = [
      { level: 1, text: 'Root' },
      { level: 3, text: 'Skipped H2' },
      { level: 4, text: 'Detail' },
      { level: 4, text: 'Detail' },
      { level: 2, text: 'Second Branch' },
      { level: 4, text: 'Detail' }
    ]
    const model = buildOutlineModel(headings)

    expect(model.nodes.map((n) => ({ text: n.text, depth: n.depth, desc: n.descendantCount, hasChildren: n.hasChildren }))).toEqual([
      { text: 'Root', depth: 0, desc: 5, hasChildren: true },
      { text: 'Skipped H2', depth: 1, desc: 2, hasChildren: true },
      { text: 'Detail', depth: 2, desc: 0, hasChildren: false },
      { text: 'Detail', depth: 2, desc: 0, hasChildren: false },
      { text: 'Second Branch', depth: 1, desc: 1, hasChildren: true },
      { text: 'Detail', depth: 2, desc: 0, hasChildren: false }
    ])
    // Duplicate titles produce distinct keys
    expect(new Set(model.allKeys).size).toBe(headings.length)
  })

  it('supports single-node folding, nested folding, and preserves inner collapsed state when parent toggles', () => {
    const model = buildOutlineModel(API_DOC_HEADINGS)
    const usersKey = model.nodeByIndex.get(1)!.key
    const getUsersKey = model.nodeByIndex.get(2)!.key

    // Collapse H3 "GET /users" -> hides its H4/H5 children (indices 3, 4, 5)
    let collapsed = new Set<string>([getUsersKey])
    expect(getVisibleOutlineNodes(model.nodes, collapsed).map((n) => n.index)).toEqual([0, 1, 2, 6, 7, 8, 9])

    // Collapse parent H2 "用户模块" as well -> hides indices 2..7
    collapsed = new Set<string>([usersKey, getUsersKey])
    expect(getVisibleOutlineNodes(model.nodes, collapsed).map((n) => n.index)).toEqual([0, 1, 8, 9])

    // Re-expand H2 "用户模块" -> H3 "GET /users" stays collapsed
    collapsed.delete(usersKey)
    expect(getVisibleOutlineNodes(model.nodes, collapsed).map((n) => n.index)).toEqual([0, 1, 2, 6, 7, 8, 9])
  })

  it('filters by heading level range while preserving original heading indices and stable keys', () => {
    const full = buildOutlineModel(API_DOC_HEADINGS, DEFAULT_OUTLINE_RANGE)
    const h1ToH3 = buildOutlineModel(API_DOC_HEADINGS, { min: 1, max: 3 })

    expect(h1ToH3.nodes.map((n) => n.index)).toEqual([0, 1, 2, 6, 8, 9])
    // Under H1-H3, H3 nodes no longer have visible children
    expect(h1ToH3.nodeByIndex.get(2)!.hasChildren).toBe(false)
    expect(h1ToH3.nodeByIndex.get(1)!.descendantCount).toBe(2)
    // Keys remain identical across filter changes
    expect(h1ToH3.nodeByIndex.get(2)!.key).toBe(full.nodeByIndex.get(2)!.key)

    // Custom range H2-H3 excludes H1 and H4/H5, promoting H2 to depth 0
    const h2ToH3 = buildOutlineModel(API_DOC_HEADINGS, { min: 2, max: 3 })
    expect(h2ToH3.nodes.map((n) => ({ index: n.index, depth: n.depth }))).toEqual([
      { index: 1, depth: 0 },
      { index: 2, depth: 1 },
      { index: 6, depth: 1 },
      { index: 8, depth: 0 },
      { index: 9, depth: 1 }
    ])
  })

  it('supports collapse all and expand all across collapsible nodes', () => {
    const model = buildOutlineModel(API_DOC_HEADINGS)
    const allCollapsed = collapseAllNodes(model, new Set())
    // Only root H1 remains visible
    expect(getVisibleOutlineNodes(model.nodes, allCollapsed).map((n) => n.index)).toEqual([0])

    // Expanding H1 reveals direct H2 children while keeping them collapsed
    allCollapsed.delete(model.nodeByIndex.get(0)!.key)
    expect(getVisibleOutlineNodes(model.nodes, allCollapsed).map((n) => n.index)).toEqual([0, 1, 8])

    const allExpanded = expandAllNodes(model, allCollapsed)
    expect(getVisibleOutlineNodes(model.nodes, allExpanded).length).toBe(API_DOC_HEADINGS.length)
  })

  it('resolves active heading through level filters and collapsed ancestors and expands ancestors on locate', () => {
    const h1ToH3 = buildOutlineModel(API_DOC_HEADINGS, { min: 1, max: 3 })
    // Reading H5 "错误码" (index 5) falls back to its H3 ancestor "GET /users" (index 2)
    const filteredActive = resolveFilteredActiveNode(h1ToH3, 5)
    expect(filteredActive?.index).toBe(2)

    // If H2 "用户模块" is collapsed, displayed highlight falls back to H2
    const usersKey = h1ToH3.nodeByIndex.get(1)!.key
    const collapsed = new Set<string>([h1ToH3.nodeByIndex.get(0)!.key, usersKey])
    expect(resolveDisplayedActiveKey(h1ToH3, collapsed, 5)).toBe(h1ToH3.nodeByIndex.get(0)!.key)

    // Expanding ancestors for H3 "GET /users" uncollapses H1 and H2
    const expanded = expandAncestorsForNode(h1ToH3, collapsed, filteredActive!.key)
    expect(expanded.has(h1ToH3.nodeByIndex.get(0)!.key)).toBe(false)
    expect(expanded.has(usersKey)).toBe(false)
  })

  it('normalizes and formats level ranges cleanly', () => {
    expect(normalizeLevelRange({ min: 4, max: 2 })).toEqual({ min: 2, max: 4 })
    expect(formatOutlineRange({ min: 1, max: 6 })).toBe('全部')
    expect(formatOutlineRange({ min: 1, max: 3 })).toBe('H1–H3')
    expect(formatOutlineRange({ min: 3, max: 3 })).toBe('H3')
  })
})

describe('OutlinePanel UI interactions', () => {
  beforeEach(() => vi.stubGlobal('IS_REACT_ACT_ENVIRONMENT', true))
  afterEach(() => vi.unstubAllGlobals())

  function mountPanel(opts: { headings?: OutlineHeading[]; activeHeadingIndex?: number; belowFiles?: boolean; onHeadingClick?: (i: number) => void } = {}) {
    const host = document.createElement('div')
    document.body.append(host)
    const root = createRoot(host)
    const onHeadingClick = opts.onHeadingClick ?? vi.fn()

    function Harness() {
      const [levelRange, setLevelRange] = useState<OutlineLevelRange>(DEFAULT_OUTLINE_RANGE)
      const [collapsedKeys, setCollapsedKeys] = useState<Set<string>>(() => new Set())
      return createElement(OutlinePanel, {
        headings: opts.headings ?? API_DOC_HEADINGS,
        activeHeadingIndex: opts.activeHeadingIndex ?? -1,
        belowFiles: opts.belowFiles ?? false,
        activePath: '/docs/api.md',
        levelRange,
        onLevelRangeChange: setLevelRange,
        collapsedKeys,
        onCollapsedKeysChange: setCollapsedKeys,
        onHeadingClick
      })
    }

    return {
      host,
      onHeadingClick,
      async render() {
        await act(async () => root.render(createElement(Harness)))
      },
      async cleanup() {
        await act(async () => root.unmount())
        host.remove()
      }
    }
  }

  it('folds/expands individual nodes, collapses/expands all, and clicks jump to original heading index', async () => {
    const onHeadingClick = vi.fn()
    const ui = mountPanel({ onHeadingClick })
    try {
      await ui.render()
      expect(ui.host.querySelectorAll('.outline-row')).toHaveLength(10)

      // Fold H3 "GET /users" (index 2) without triggering navigation
      const getUsersRow = ui.host.querySelector('[data-heading-index="2"]')!
      const toggleBtn = getUsersRow.querySelector<HTMLButtonElement>('.outline-toggle')!
      await act(async () => toggleBtn.click())
      expect(onHeadingClick).not.toHaveBeenCalled()
      expect(ui.host.querySelectorAll('.outline-row')).toHaveLength(7)
      expect(getUsersRow.querySelector('.outline-count')?.textContent).toBe('3')

      // Click heading text for "GET /orders" (original index 9)
      const ordersBtn = ui.host.querySelector<HTMLButtonElement>('[data-heading-index="9"] .outline-item')!
      await act(async () => ordersBtn.click())
      expect(onHeadingClick).toHaveBeenCalledWith(9)

      // Collapse all
      const collapseAllBtn = ui.host.querySelector<HTMLButtonElement>('button[aria-label="全部折叠"]')!
      const expandAllBtn = ui.host.querySelector<HTMLButtonElement>('button[aria-label="全部展开"]')!
      expect(collapseAllBtn.disabled).toBe(false)
      expect(expandAllBtn.disabled).toBe(false)

      await act(async () => collapseAllBtn.click())
      expect(ui.host.querySelectorAll('.outline-row')).toHaveLength(1)
      expect(collapseAllBtn.disabled).toBe(true)
      expect(expandAllBtn.disabled).toBe(false)

      // Expand all
      await act(async () => expandAllBtn.click())
      expect(ui.host.querySelectorAll('.outline-row')).toHaveLength(10)
      expect(collapseAllBtn.disabled).toBe(false)
      expect(expandAllBtn.disabled).toBe(true)
    } finally {
      await ui.cleanup()
    }
  })

  it('filters by preset and custom level range and resets empty filter state', async () => {
    const onHeadingClick = vi.fn()
    const ui = mountPanel({ onHeadingClick, belowFiles: true })
    try {
      await ui.render()
      expect(ui.host.querySelector('.outline-section-title')?.textContent).toBe('大纲')

      const filterBtn = ui.host.querySelector<HTMLButtonElement>('.outline-filter-btn')!
      expect(filterBtn.textContent).toContain('全部')

      // Open filter popover and pick H1–H3 preset
      await act(async () => filterBtn.click())
      const h1h3Preset = Array.from(document.querySelectorAll<HTMLButtonElement>('.outline-preset-btn')).find((b) => b.textContent === 'H1–H3')!
      await act(async () => h1h3Preset.click())

      expect(filterBtn.textContent).toContain('H1–H3')
      expect(ui.host.querySelectorAll('.outline-row')).toHaveLength(6)
      // Clicking filtered heading still passes original document index (index 9)
      await act(async () => ui.host.querySelector<HTMLButtonElement>('[data-heading-index="9"] .outline-item')!.click())
      expect(onHeadingClick).toHaveBeenCalledWith(9)

      // Open filter popover and select custom range H6–H6 (no matches -> shows empty reset state)
      await act(async () => filterBtn.click())
      const minGroup = document.querySelector('[aria-label="起始标题层级"]')!
      const h6Min = Array.from(minGroup.querySelectorAll<HTMLButtonElement>('button')).find((b) => b.textContent === 'H6')!
      await act(async () => h6Min.click())

      expect(ui.host.querySelector('.outline-empty')?.textContent).toContain('H6')
      const resetBtn = ui.host.querySelector<HTMLButtonElement>('.outline-empty button')!
      await act(async () => resetBtn.click())
      expect(ui.host.querySelectorAll('.outline-row')).toHaveLength(10)
    } finally {
      await ui.cleanup()
    }
  })

  it('locates current active heading by expanding collapsed ancestors', async () => {
    const scrollIntoView = vi.fn()
    const ui = mountPanel({ activeHeadingIndex: 5 })
    try {
      await ui.render()
      // Collapse all first
      await act(async () => ui.host.querySelector<HTMLButtonElement>('button[aria-label="全部折叠"]')!.click())
      expect(ui.host.querySelectorAll('.outline-row')).toHaveLength(1)
      // Root H1 gets active highlight while active H5 is collapsed inside it
      expect(ui.host.querySelector('[data-heading-index="0"]')?.classList.contains('active')).toBe(true)

      // Locate current heading -> expands ancestors (H1, H2, H3, H4) and reveals index 5
      const origScroll = HTMLElement.prototype.scrollIntoView
      HTMLElement.prototype.scrollIntoView = scrollIntoView
      try {
        const locateBtn = ui.host.querySelector<HTMLButtonElement>('button[aria-label="定位当前标题"]')!
        expect(locateBtn.disabled).toBe(false)
        await act(async () => locateBtn.click())
      } finally {
        HTMLElement.prototype.scrollIntoView = origScroll
      }

      const activeRow = ui.host.querySelector('[data-heading-index="5"]')
      expect(activeRow).not.toBeNull()
      expect(activeRow?.classList.contains('active')).toBe(true)
      expect(scrollIntoView).toHaveBeenCalled()
    } finally {
      await ui.cleanup()
    }
  })
})
