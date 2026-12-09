import { useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react'
import { createPortal } from 'react-dom'
import {
  ChevronDown,
  ChevronRight,
  ChevronsDownUp,
  ChevronsUpDown,
  ListFilter,
  LocateFixed
} from 'lucide-react'
import { basename } from '../lib/assets'
import {
  DEFAULT_OUTLINE_RANGE,
  HEADING_LEVELS,
  OUTLINE_LEVEL_PRESETS,
  buildOutlineModel,
  collapseAllNodes,
  expandAllNodes,
  expandAncestorsForNode,
  formatOutlineRange,
  getVisibleOutlineNodes,
  isFullLevelRange,
  isSameLevelRange,
  resolveDisplayedActiveKey,
  resolveFilteredActiveNode,
  type HeadingLevel,
  type OutlineHeading,
  type OutlineLevelRange
} from '../lib/outline'

export interface OutlinePanelProps {
  headings: OutlineHeading[]
  activeHeadingIndex: number
  belowFiles: boolean
  activePath?: string
  levelRange: OutlineLevelRange
  onLevelRangeChange(range: OutlineLevelRange): void
  collapsedKeys: ReadonlySet<string>
  onCollapsedKeysChange(next: Set<string>): void
  onHeadingClick(index: number): void
}

const POPOVER_WIDTH = 228
const POPOVER_EST_HEIGHT = 232
const POPOVER_GAP = 6

export function OutlinePanel({
  headings,
  activeHeadingIndex,
  belowFiles,
  activePath,
  levelRange,
  onLevelRangeChange,
  collapsedKeys,
  onCollapsedKeysChange,
  onHeadingClick
}: OutlinePanelProps) {
  const [filterOpen, setFilterOpen] = useState(false)
  const [popoverStyle, setPopoverStyle] = useState<React.CSSProperties>({})
  const [pendingLocate, setPendingLocate] = useState<{ key: string; seq: number } | null>(null)
  const [locatedKey, setLocatedKey] = useState<string | null>(null)

  const filterBtnRef = useRef<HTMLButtonElement>(null)
  const popoverRef = useRef<HTMLDivElement>(null)
  const rowRefs = useRef<Map<string, HTMLDivElement>>(new Map())
  const locateTimer = useRef<number>(undefined)

  const model = useMemo(() => buildOutlineModel(headings, levelRange), [headings, levelRange])
  const visibleNodes = useMemo(() => getVisibleOutlineNodes(model.nodes, collapsedKeys), [model.nodes, collapsedKeys])

  const filtered = !isFullLevelRange(levelRange)
  const rangeLabel = formatOutlineRange(levelRange)
  const canCollapseAll = model.collapsibleKeys.some((k) => !collapsedKeys.has(k))
  const canExpandAll = model.collapsibleKeys.some((k) => collapsedKeys.has(k))

  const locateTarget = useMemo(
    () => resolveFilteredActiveNode(model, activeHeadingIndex),
    [model, activeHeadingIndex]
  )
  const displayedActiveKey = useMemo(
    () => resolveDisplayedActiveKey(model, collapsedKeys, activeHeadingIndex),
    [model, collapsedKeys, activeHeadingIndex]
  )

  useLayoutEffect(() => {
    if (!filterOpen) return
    const place = () => {
      const btn = filterBtnRef.current
      if (!btn) return
      const rect = btn.getBoundingClientRect()
      const below = window.innerHeight - rect.bottom - POPOVER_GAP - 8
      const above = rect.top - POPOVER_GAP - 8
      const up = below < POPOVER_EST_HEIGHT && above > below
      const left = Math.max(8, Math.min(rect.left, window.innerWidth - POPOVER_WIDTH - 8))
      setPopoverStyle({
        left,
        width: POPOVER_WIDTH,
        ...(up ? { bottom: window.innerHeight - rect.top + POPOVER_GAP } : { top: rect.bottom + POPOVER_GAP })
      })
    }
    place()
    window.addEventListener('resize', place)
    window.addEventListener('scroll', place, true)
    return () => {
      window.removeEventListener('resize', place)
      window.removeEventListener('scroll', place, true)
    }
  }, [filterOpen])

  useEffect(() => {
    if (!filterOpen) return
    const onMouseDown = (e: MouseEvent) => {
      const target = e.target as Node
      if (filterBtnRef.current?.contains(target) || popoverRef.current?.contains(target)) return
      setFilterOpen(false)
    }
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setFilterOpen(false)
    }
    const onBlur = () => setFilterOpen(false)
    window.addEventListener('mousedown', onMouseDown, true)
    window.addEventListener('keydown', onKeyDown)
    window.addEventListener('blur', onBlur)
    return () => {
      window.removeEventListener('mousedown', onMouseDown, true)
      window.removeEventListener('keydown', onKeyDown)
      window.removeEventListener('blur', onBlur)
    }
  }, [filterOpen])

  useEffect(() => {
    if (!pendingLocate) return
    const el = rowRefs.current.get(pendingLocate.key)
    if (!el) return
    el.scrollIntoView?.({ behavior: 'smooth', block: 'center' })
    setLocatedKey(pendingLocate.key)
    window.clearTimeout(locateTimer.current)
    locateTimer.current = window.setTimeout(() => setLocatedKey(null), 900)
    setPendingLocate(null)
  }, [pendingLocate, visibleNodes])

  useEffect(() => () => window.clearTimeout(locateTimer.current), [])

  const toggleNode = (key: string) => {
    const next = new Set(collapsedKeys)
    if (next.has(key)) next.delete(key)
    else next.add(key)
    onCollapsedKeysChange(next)
  }

  const handleCollapseAll = () => {
    if (!canCollapseAll) return
    onCollapsedKeysChange(collapseAllNodes(model, collapsedKeys))
  }

  const handleExpandAll = () => {
    if (!canExpandAll) return
    onCollapsedKeysChange(expandAllNodes(model, collapsedKeys))
  }

  const handleLocateCurrent = () => {
    if (!locateTarget) return
    const next = expandAncestorsForNode(model, collapsedKeys, locateTarget.key)
    if (next.size !== collapsedKeys.size) {
      onCollapsedKeysChange(next)
    }
    setPendingLocate((prev) => ({ key: locateTarget.key, seq: (prev?.seq ?? 0) + 1 }))
  }

  const setMinLevel = (min: HeadingLevel) => {
    onLevelRangeChange({ min, max: (Math.max(min, levelRange.max) as HeadingLevel) })
  }

  const setMaxLevel = (max: HeadingLevel) => {
    onLevelRangeChange({ min: (Math.min(levelRange.min, max) as HeadingLevel), max })
  }

  const filterButton = (
    <button
      ref={filterBtnRef}
      type="button"
      className={`outline-filter-btn${filtered || filterOpen ? ' active' : ''}`}
      aria-haspopup="dialog"
      aria-expanded={filterOpen}
      aria-label={`按标题层级过滤，当前：${rangeLabel}`}
      title={`按标题层级过滤（当前：${rangeLabel}）`}
      onClick={() => setFilterOpen((v) => !v)}
    >
      <ListFilter size={13} />
      <span>{rangeLabel}</span>
      <ChevronDown size={11} />
    </button>
  )

  return (
    <section className={`sidebar-outline${belowFiles ? ' below-files' : ''}`} aria-label="当前文档大纲">
      <div className={`sidebar-outline-head${belowFiles ? '' : ' tab-mode'}`}>
        {belowFiles ? (
          <span className="outline-section-title" title={activePath ? basename(activePath) : '当前文档'}>
            大纲
          </span>
        ) : (
          filterButton
        )}
        <span className="grow" />
        <div className="outline-actions">
          {belowFiles && filterButton}
          <button
            type="button"
            className="icon-btn sm"
            title={locateTarget ? `定位到当前标题：${locateTarget.text || '（空标题）'}` : '当前阅读位置没有匹配的大纲标题'}
            aria-label="定位当前标题"
            disabled={!locateTarget}
            onClick={handleLocateCurrent}
          >
            <LocateFixed size={14} />
          </button>
          <button
            type="button"
            className="icon-btn sm"
            title="全部折叠"
            aria-label="全部折叠"
            disabled={!canCollapseAll}
            onClick={handleCollapseAll}
          >
            <ChevronsDownUp size={14} />
          </button>
          <button
            type="button"
            className="icon-btn sm"
            title="全部展开"
            aria-label="全部展开"
            disabled={!canExpandAll}
            onClick={handleExpandAll}
          >
            <ChevronsUpDown size={14} />
          </button>
        </div>
      </div>

      <div className="outline">
        {!headings.length ? (
          <div className="sidebar-empty">文档中还没有标题</div>
        ) : !model.nodes.length ? (
          <div className="sidebar-empty outline-empty">
            <p>当前层级范围（{rangeLabel}）下没有标题</p>
            <button type="button" className="btn sm ghost" onClick={() => onLevelRangeChange(DEFAULT_OUTLINE_RANGE)}>
              显示全部标题
            </button>
          </div>
        ) : (
          visibleNodes.map((node) => {
            const label = node.text || '（空标题）'
            const isCollapsed = node.hasChildren && collapsedKeys.has(node.key)
            const isActive = displayedActiveKey === node.key
            const isLocated = locatedKey === node.key
            return (
              <div
                key={node.key}
                ref={(el) => {
                  if (el) rowRefs.current.set(node.key, el)
                  else rowRefs.current.delete(node.key)
                }}
                className={`outline-row${isActive ? ' active' : ''}${isLocated ? ' located' : ''}`}
                style={{ paddingLeft: 6 + node.depth * 12 }}
                data-heading-index={node.index}
                data-level={node.level}
              >
                {node.hasChildren ? (
                  <button
                    type="button"
                    className="outline-toggle"
                    aria-expanded={!isCollapsed}
                    aria-label={isCollapsed ? `展开「${label}」的下级标题` : `折叠「${label}」的下级标题`}
                    title={isCollapsed ? `展开下级标题（共 ${node.descendantCount} 项）` : '折叠下级标题'}
                    onClick={() => toggleNode(node.key)}
                  >
                    <ChevronRight size={13} className={`tree-chevron${isCollapsed ? '' : ' open'}`} />
                  </button>
                ) : (
                  <span className="outline-toggle-space" aria-hidden="true" />
                )}
                <button
                  type="button"
                  className="outline-item"
                  title={label}
                  onClick={() => onHeadingClick(node.index)}
                >
                  {label}
                </button>
                {isCollapsed && (
                  <span className="outline-count" title={`已折叠 ${node.descendantCount} 个下级标题`}>
                    {node.descendantCount}
                  </span>
                )}
              </div>
            )
          })
        )}
      </div>

      {filterOpen &&
        createPortal(
          <div
            ref={popoverRef}
            className="outline-filter-popover"
            role="dialog"
            aria-label="按标题层级过滤"
            style={popoverStyle}
          >
            <div className="outline-filter-section">
              <div className="outline-filter-title">快捷过滤</div>
              <div className="outline-preset-grid">
                {OUTLINE_LEVEL_PRESETS.map((preset) => {
                  const active = isSameLevelRange(levelRange, preset.range)
                  return (
                    <button
                      key={preset.id}
                      type="button"
                      className={`outline-preset-btn${active ? ' active' : ''}`}
                      aria-pressed={active}
                      onClick={() => {
                        onLevelRangeChange(preset.range)
                        setFilterOpen(false)
                      }}
                    >
                      {preset.label}
                    </button>
                  )
                })}
              </div>
            </div>

            <div className="menu-sep" />

            <div className="outline-filter-section">
              <div className="outline-filter-head">
                <span className="outline-filter-title">自定义范围</span>
                <span className="outline-range-badge">{rangeLabel}</span>
              </div>
              <div className="outline-level-row">
                <span className="outline-level-label">起始</span>
                <div className="outline-level-pills" role="group" aria-label="起始标题层级">
                  {HEADING_LEVELS.map((lv) => {
                    const selected = levelRange.min === lv
                    const inRange = lv >= levelRange.min && lv <= levelRange.max
                    return (
                      <button
                        key={lv}
                        type="button"
                        className={`outline-level-pill${selected ? ' selected' : inRange ? ' in-range' : ''}`}
                        aria-pressed={selected}
                        onClick={() => setMinLevel(lv)}
                      >
                        H{lv}
                      </button>
                    )
                  })}
                </div>
              </div>
              <div className="outline-level-row">
                <span className="outline-level-label">截止</span>
                <div className="outline-level-pills" role="group" aria-label="截止标题层级">
                  {HEADING_LEVELS.map((lv) => {
                    const selected = levelRange.max === lv
                    const inRange = lv >= levelRange.min && lv <= levelRange.max
                    return (
                      <button
                        key={lv}
                        type="button"
                        className={`outline-level-pill${selected ? ' selected' : inRange ? ' in-range' : ''}`}
                        aria-pressed={selected}
                        onClick={() => setMaxLevel(lv)}
                      >
                        H{lv}
                      </button>
                    )
                  })}
                </div>
              </div>
            </div>

            {headings.length > 0 && (
              <>
                <div className="menu-sep" />
                <div className="outline-filter-foot">
                  <span>
                    显示 {model.nodes.length} / {model.totalCount} 个标题
                  </span>
                  {filtered && (
                    <button
                      type="button"
                      className="outline-reset-btn"
                      onClick={() => {
                        onLevelRangeChange(DEFAULT_OUTLINE_RANGE)
                        setFilterOpen(false)
                      }}
                    >
                      重置
                    </button>
                  )}
                </div>
              </>
            )}
          </div>,
          document.body
        )}
    </section>
  )
}
