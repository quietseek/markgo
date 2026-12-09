export type HeadingLevel = 1 | 2 | 3 | 4 | 5 | 6

export const HEADING_LEVELS: HeadingLevel[] = [1, 2, 3, 4, 5, 6]

export interface OutlineHeading {
  level: number
  text: string
}

export interface OutlineLevelRange {
  min: HeadingLevel
  max: HeadingLevel
}

export const DEFAULT_OUTLINE_RANGE: OutlineLevelRange = { min: 1, max: 6 }

export interface OutlineLevelPreset {
  id: string
  label: string
  range: OutlineLevelRange
}

export const OUTLINE_LEVEL_PRESETS: OutlineLevelPreset[] = [
  { id: 'all', label: '全部', range: { min: 1, max: 6 } },
  { id: 'h1-h2', label: 'H1–H2', range: { min: 1, max: 2 } },
  { id: 'h1-h3', label: 'H1–H3', range: { min: 1, max: 3 } },
  { id: 'h1-h4', label: 'H1–H4', range: { min: 1, max: 4 } }
]

export interface OutlineNode {
  /** 原始文档中的标题序号（与编辑区标题 DOM 顺序一致） */
  index: number
  /** 基于完整标题树生成的稳定键，切换过滤范围或正文微调时尽量保留折叠状态 */
  key: string
  level: number
  text: string
  /** 在当前过滤后的大纲树中的缩进层级（从 0 开始） */
  depth: number
  /** 在当前过滤后的大纲树中的父节点键 */
  parentKey: string | null
  /** 在当前过滤后的大纲树中的全部下级标题数量 */
  descendantCount: number
  hasChildren: boolean
}

export interface OutlineModel {
  totalCount: number
  allKeys: string[]
  allParents: (number | null)[]
  nodes: OutlineNode[]
  nodeByIndex: Map<number, OutlineNode>
  nodeByKey: Map<string, OutlineNode>
  collapsibleKeys: string[]
}

function clampLevel(level: number): HeadingLevel {
  const n = Math.round(level)
  if (n <= 1) return 1
  if (n >= 6) return 6
  return n as HeadingLevel
}

export function normalizeLevelRange(range: { min: number; max: number }): OutlineLevelRange {
  const min = clampLevel(range.min)
  const max = clampLevel(range.max)
  return min <= max ? { min, max } : { min: max, max: min }
}

export function isFullLevelRange(range: OutlineLevelRange): boolean {
  return range.min === 1 && range.max === 6
}

export function isSameLevelRange(a: OutlineLevelRange, b: OutlineLevelRange): boolean {
  return a.min === b.min && a.max === b.max
}

export function formatOutlineRange(range: OutlineLevelRange): string {
  if (isFullLevelRange(range)) return '全部'
  if (range.min === range.max) return `H${range.min}`
  return `H${range.min}–H${range.max}`
}

/**
 * 构建大纲树模型：
 * 1. 先基于完整标题列表生成层级路径键与父子索引，确保切换层级过滤时折叠键保持稳定；
 * 2. 再按层级范围过滤并重建可视大纲树，仅对当前视图下确实有下级的节点提供折叠能力。
 */
export function buildOutlineModel(headings: readonly OutlineHeading[], rawRange: OutlineLevelRange = DEFAULT_OUTLINE_RANGE): OutlineModel {
  const range = normalizeLevelRange(rawRange)
  const allKeys: string[] = []
  const allParents: (number | null)[] = []
  const fullStack: { index: number; level: number; key: string }[] = []
  const siblingCounts = new Map<string, number>()

  for (let index = 0; index < headings.length; index++) {
    const h = headings[index]
    const level = clampLevel(h.level)
    while (fullStack.length > 0 && fullStack[fullStack.length - 1].level >= level) {
      fullStack.pop()
    }
    const parent = fullStack[fullStack.length - 1] ?? null
    const parentKey = parent ? parent.key : ''
    const base = `${parentKey}/${level}:${h.text.trim()}`
    const occurrence = siblingCounts.get(base) ?? 0
    siblingCounts.set(base, occurrence + 1)
    const key = `${base}#${occurrence}`

    allKeys.push(key)
    allParents.push(parent ? parent.index : null)
    fullStack.push({ index, level, key })
  }

  const nodes: OutlineNode[] = []
  const nodeByIndex = new Map<number, OutlineNode>()
  const nodeByKey = new Map<string, OutlineNode>()
  const filteredStack: OutlineNode[] = []

  for (let index = 0; index < headings.length; index++) {
    const h = headings[index]
    const level = clampLevel(h.level)
    if (level < range.min || level > range.max) continue

    while (filteredStack.length > 0 && filteredStack[filteredStack.length - 1].level >= level) {
      filteredStack.pop()
    }
    const parent = filteredStack[filteredStack.length - 1] ?? null
    const node: OutlineNode = {
      index,
      key: allKeys[index],
      level,
      text: h.text,
      depth: filteredStack.length,
      parentKey: parent ? parent.key : null,
      descendantCount: 0,
      hasChildren: false
    }
    for (const ancestor of filteredStack) {
      ancestor.descendantCount += 1
      ancestor.hasChildren = true
    }
    nodes.push(node)
    nodeByIndex.set(index, node)
    nodeByKey.set(node.key, node)
    filteredStack.push(node)
  }

  const collapsibleKeys = nodes.filter((n) => n.hasChildren).map((n) => n.key)

  return {
    totalCount: headings.length,
    allKeys,
    allParents,
    nodes,
    nodeByIndex,
    nodeByKey,
    collapsibleKeys
  }
}

/** 返回折叠状态生效后当前应渲染的大纲节点列表 */
export function getVisibleOutlineNodes(nodes: readonly OutlineNode[], collapsed: ReadonlySet<string>): OutlineNode[] {
  const visible: OutlineNode[] = []
  let collapsedDepth: number | null = null

  for (const node of nodes) {
    if (collapsedDepth !== null) {
      if (node.depth > collapsedDepth) continue
      collapsedDepth = null
    }
    visible.push(node)
    if (node.hasChildren && collapsed.has(node.key)) {
      collapsedDepth = node.depth
    }
  }

  return visible
}

/** 将文档中正在阅读的标题序号映射到当前过滤后的大纲节点（若自身被过滤，回退到最近的可见祖先标题） */
export function resolveFilteredActiveNode(model: OutlineModel, activeHeadingIndex: number): OutlineNode | null {
  if (activeHeadingIndex < 0 || activeHeadingIndex >= model.allParents.length) return null
  let cursor: number | null = activeHeadingIndex
  while (cursor !== null) {
    const matched = model.nodeByIndex.get(cursor)
    if (matched) return matched
    cursor = model.allParents[cursor] ?? null
  }
  return null
}

/** 返回当前在大纲中应当高亮的节点键（若目标节点被祖先折叠，则高亮最外层的已折叠祖先） */
export function resolveDisplayedActiveKey(
  model: OutlineModel,
  collapsed: ReadonlySet<string>,
  activeHeadingIndex: number
): string | null {
  const target = resolveFilteredActiveNode(model, activeHeadingIndex)
  if (!target) return null

  const chain: OutlineNode[] = []
  let cursor: OutlineNode | undefined = target
  while (cursor) {
    chain.push(cursor)
    cursor = cursor.parentKey ? model.nodeByKey.get(cursor.parentKey) : undefined
  }
  chain.reverse()

  for (const node of chain) {
    if (node.key === target.key) return target.key
    if (node.hasChildren && collapsed.has(node.key)) return node.key
  }
  return target.key
}

/** 展开目标节点的全部祖先，确保目标节点在大纲中可见 */
export function expandAncestorsForNode(
  model: OutlineModel,
  collapsed: ReadonlySet<string>,
  targetKey: string
): Set<string> {
  const target = model.nodeByKey.get(targetKey)
  if (!target) return new Set(collapsed)

  const next = new Set(collapsed)
  let parentKey = target.parentKey
  while (parentKey) {
    next.delete(parentKey)
    parentKey = model.nodeByKey.get(parentKey)?.parentKey ?? null
  }
  return next
}

/** 折叠当前过滤视图下所有可折叠节点 */
export function collapseAllNodes(model: OutlineModel, collapsed: ReadonlySet<string>): Set<string> {
  const next = new Set(collapsed)
  for (const key of model.collapsibleKeys) {
    next.add(key)
  }
  return next
}

/** 展开当前过滤视图下所有已折叠节点 */
export function expandAllNodes(model: OutlineModel, collapsed: ReadonlySet<string>): Set<string> {
  if (collapsed.size === 0) return new Set()
  const next = new Set(collapsed)
  for (const key of model.collapsibleKeys) {
    next.delete(key)
  }
  return next
}
