import { useCallback, useEffect, useRef, useState } from 'react'
import { createPortal } from 'react-dom'
import { ChevronLeft, ChevronRight, RotateCcw, RotateCw, X, ZoomIn, ZoomOut } from 'lucide-react'
import {
  BUTTON_ZOOM_STEP,
  INITIAL_VIEWER_TRANSFORM,
  MAX_IMAGE_SCALE,
  MIN_IMAGE_SCALE,
  computeActualSizeScale,
  formatZoomPercent,
  zoomAtPoint,
  zoomByWheel,
  type PreviewImageItem,
  type ViewerTransform
} from '../lib/image-viewer'

interface Props {
  images: PreviewImageItem[]
  initialIndex: number
  onClose(): void
}

/**
 * 图片浮层查看器：支持滚轮锚点缩放、拖拽平移、双击切换放大、1:1 原图尺寸、旋转与多图切换。
 */
export function ImageLightbox({ images, initialIndex, onClose }: Props) {
  const safeInitial = Math.max(0, Math.min(initialIndex, Math.max(0, images.length - 1)))
  const [index, setIndex] = useState(safeInitial)
  const [transform, setTransform] = useState<ViewerTransform>(INITIAL_VIEWER_TRANSFORM)
  const [dragging, setDragging] = useState(false)
  const [naturalSize, setNaturalSize] = useState<{ width: number; height: number } | null>(null)

  const stageRef = useRef<HTMLDivElement>(null)
  const imgRef = useRef<HTMLImageElement>(null)
  const dragRef = useRef<{
    pointerId: number
    startX: number
    startY: number
    originX: number
    originY: number
    moved: boolean
  } | null>(null)
  const suppressBackdropClickRef = useRef(false)

  const current = images[index] ?? images[0]
  const hasMultiple = images.length > 1

  const resetTransform = useCallback(() => {
    setTransform(INITIAL_VIEWER_TRANSFORM)
  }, [])

  const goTo = useCallback(
    (nextIndex: number) => {
      if (!images.length) return
      const wrapped = (nextIndex + images.length) % images.length
      setIndex(wrapped)
      setTransform(INITIAL_VIEWER_TRANSFORM)
      setNaturalSize(null)
    },
    [images.length]
  )

  const zoomIn = useCallback(() => {
    setTransform((prev) => zoomAtPoint(prev, prev.scale * BUTTON_ZOOM_STEP))
  }, [])

  const zoomOut = useCallback(() => {
    setTransform((prev) => zoomAtPoint(prev, prev.scale / BUTTON_ZOOM_STEP))
  }, [])

  const rotate = useCallback(() => {
    setTransform((prev) => ({ ...prev, rotation: (prev.rotation + 90) % 360 }))
  }, [])

  const getActualScale = useCallback(() => {
    const img = imgRef.current
    if (!img) return 2
    // offsetWidth/offsetHeight 不受 CSS transform scale 影响，代表适应视口时的基准渲染尺寸
    const baseW = img.offsetWidth
    const baseH = img.offsetHeight
    const natW = img.naturalWidth || naturalSize?.width || 0
    const natH = img.naturalHeight || naturalSize?.height || 0
    if (!baseW || !baseH || !natW || !natH) return 2
    return computeActualSizeScale(natW, natH, baseW, baseH)
  }, [naturalSize])

  const zoomActual = useCallback(() => {
    const target = getActualScale()
    setTransform((prev) => zoomAtPoint(prev, target))
  }, [getActualScale])

  // 滚轮缩放：使用原生非 passive 监听，确保彻底阻止底层文档滚动
  useEffect(() => {
    const stage = stageRef.current
    if (!stage) return
    const onWheel = (e: WheelEvent) => {
      e.preventDefault()
      e.stopPropagation()
      const rect = stage.getBoundingClientRect()
      const offsetX = e.clientX - (rect.left + rect.width / 2)
      const offsetY = e.clientY - (rect.top + rect.height / 2)
      setTransform((prev) => zoomByWheel(prev, e.deltaY, offsetX, offsetY, e.ctrlKey || e.metaKey))
    }
    stage.addEventListener('wheel', onWheel, { passive: false })
    return () => stage.removeEventListener('wheel', onWheel)
  }, [])

  // 键盘快捷键（捕获阶段拦截，避免穿透到编辑器）
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        e.preventDefault()
        e.stopPropagation()
        onClose()
      } else if (e.key === '+' || e.key === '=') {
        e.preventDefault()
        zoomIn()
      } else if (e.key === '-' || e.key === '_') {
        e.preventDefault()
        zoomOut()
      } else if (e.key === '0') {
        e.preventDefault()
        resetTransform()
      } else if (e.key === '1') {
        e.preventDefault()
        zoomActual()
      } else if (e.key === 'r' || e.key === 'R') {
        e.preventDefault()
        rotate()
      } else if (e.key === 'ArrowLeft' && hasMultiple) {
        e.preventDefault()
        goTo(index - 1)
      } else if (e.key === 'ArrowRight' && hasMultiple) {
        e.preventDefault()
        goTo(index + 1)
      }
    }
    window.addEventListener('keydown', onKeyDown, true)
    return () => window.removeEventListener('keydown', onKeyDown, true)
  }, [onClose, zoomIn, zoomOut, resetTransform, zoomActual, rotate, hasMultiple, goTo, index])

  if (!current) return null

  const onImagePointerDown = (e: React.PointerEvent<HTMLImageElement>) => {
    if (e.button !== 0) return
    e.preventDefault()
    e.stopPropagation()
    e.currentTarget.setPointerCapture?.(e.pointerId)
    dragRef.current = {
      pointerId: e.pointerId,
      startX: e.clientX,
      startY: e.clientY,
      originX: transform.x,
      originY: transform.y,
      moved: false
    }
    setDragging(true)
  }

  const onImagePointerMove = (e: React.PointerEvent<HTMLImageElement>) => {
    const drag = dragRef.current
    if (!drag || drag.pointerId !== e.pointerId) return
    const dx = e.clientX - drag.startX
    const dy = e.clientY - drag.startY
    if (!drag.moved && Math.hypot(dx, dy) > 4) {
      drag.moved = true
    }
    if (drag.moved) {
      setTransform((prev) => ({ ...prev, x: drag.originX + dx, y: drag.originY + dy }))
    }
  }

  const endDrag = (e: React.PointerEvent<HTMLImageElement>) => {
    const drag = dragRef.current
    if (!drag || drag.pointerId !== e.pointerId) return
    if (drag.moved) {
      suppressBackdropClickRef.current = true
      window.setTimeout(() => {
        suppressBackdropClickRef.current = false
      }, 0)
    }
    dragRef.current = null
    setDragging(false)
    if (e.currentTarget.hasPointerCapture?.(e.pointerId)) {
      e.currentTarget.releasePointerCapture(e.pointerId)
    }
  }

  const onImageDoubleClick = (e: React.MouseEvent<HTMLImageElement>) => {
    e.stopPropagation()
    const stage = stageRef.current
    if (!stage) return
    const rect = stage.getBoundingClientRect()
    const offsetX = e.clientX - (rect.left + rect.width / 2)
    const offsetY = e.clientY - (rect.top + rect.height / 2)
    setTransform((prev) => {
      if (Math.abs(prev.scale - 1) > 0.05 || prev.x !== 0 || prev.y !== 0) {
        return { ...prev, scale: 1, x: 0, y: 0 }
      }
      const actual = getActualScale()
      const target = actual > 1.25 ? actual : 2
      return zoomAtPoint(prev, target, offsetX, offsetY)
    })
  }

  const caption = current.alt || current.title || ''
  const isDefaultTransform = transform.scale === 1 && transform.x === 0 && transform.y === 0 && transform.rotation === 0

  return createPortal(
    <div
      className="image-lightbox"
      role="dialog"
      aria-modal="true"
      aria-label={caption ? `查看图片：${caption}` : '查看图片'}
      onContextMenu={(e) => e.preventDefault()}
    >
      <div
        ref={stageRef}
        className={`image-lightbox-stage${dragging ? ' dragging' : ''}${transform.scale > 1 ? ' zoomed' : ''}`}
        onClick={(e) => {
          if (suppressBackdropClickRef.current) return
          if (e.target === e.currentTarget) onClose()
        }}
      >
        <img
          ref={imgRef}
          className="image-lightbox-img"
          src={current.displaySrc}
          alt={current.alt || ''}
          title={current.title || undefined}
          draggable={false}
          style={{
            transform: `translate3d(${transform.x}px, ${transform.y}px, 0) scale(${transform.scale}) rotate(${transform.rotation}deg)`
          }}
          onLoad={(e) => {
            const img = e.currentTarget
            if (img.naturalWidth && img.naturalHeight) {
              setNaturalSize({ width: img.naturalWidth, height: img.naturalHeight })
            }
          }}
          onPointerDown={onImagePointerDown}
          onPointerMove={onImagePointerMove}
          onPointerUp={endDrag}
          onPointerCancel={endDrag}
          onDoubleClick={onImageDoubleClick}
        />
      </div>

      <button
        type="button"
        className="image-lightbox-close"
        onClick={onClose}
        title="关闭 (Esc)"
        aria-label="关闭图片查看器"
      >
        <X size={18} />
      </button>

      {hasMultiple && (
        <>
          <button
            type="button"
            className="image-lightbox-nav prev"
            onClick={() => goTo(index - 1)}
            title="上一张 (←)"
            aria-label="上一张图片"
          >
            <ChevronLeft size={22} />
          </button>
          <button
            type="button"
            className="image-lightbox-nav next"
            onClick={() => goTo(index + 1)}
            title="下一张 (→)"
            aria-label="下一张图片"
          >
            <ChevronRight size={22} />
          </button>
        </>
      )}

      <div className="image-lightbox-bar" onClick={(e) => e.stopPropagation()}>
        <button
          type="button"
          onClick={zoomOut}
          disabled={transform.scale <= MIN_IMAGE_SCALE}
          title="缩小 (-)"
          aria-label="缩小"
        >
          <ZoomOut size={15} />
        </button>
        <button
          type="button"
          className="image-lightbox-scale"
          onClick={resetTransform}
          title="重置为适应窗口 (0)"
          aria-label="重置缩放"
        >
          {formatZoomPercent(transform.scale)}
        </button>
        <button
          type="button"
          onClick={zoomIn}
          disabled={transform.scale >= MAX_IMAGE_SCALE}
          title="放大 (+)"
          aria-label="放大"
        >
          <ZoomIn size={15} />
        </button>
        <span className="image-lightbox-sep" />
        <button
          type="button"
          className="image-lightbox-text-btn"
          onClick={zoomActual}
          title="原始尺寸 1:1 (1)"
          aria-label="原始尺寸"
        >
          1:1
        </button>
        <button type="button" onClick={rotate} title="顺时针旋转 90° (R)" aria-label="顺时针旋转">
          <RotateCw size={14} />
        </button>
        <button
          type="button"
          onClick={resetTransform}
          disabled={isDefaultTransform}
          title="适应窗口 / 还原 (0)"
          aria-label="还原视图"
        >
          <RotateCcw size={14} />
        </button>
        {hasMultiple && (
          <>
            <span className="image-lightbox-sep" />
            <span className="image-lightbox-counter">
              {index + 1} / {images.length}
            </span>
          </>
        )}
      </div>

      {(caption || naturalSize) && (
        <div className="image-lightbox-meta" onClick={(e) => e.stopPropagation()}>
          {caption && <span className="image-lightbox-caption" title={caption}>{caption}</span>}
          {naturalSize && (
            <span className="image-lightbox-dim">
              {naturalSize.width} × {naturalSize.height}
            </span>
          )}
        </div>
      )}
    </div>,
    document.body
  )
}
