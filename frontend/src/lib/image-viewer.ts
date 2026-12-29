export interface PreviewImageItem {
  src: string
  displaySrc: string
  alt?: string
  title?: string
  pos?: number
}

export interface ViewerTransform {
  scale: number
  x: number
  y: number
  rotation: number
}

export const MIN_IMAGE_SCALE = 0.2
export const MAX_IMAGE_SCALE = 8
export const WHEEL_ZOOM_STEP = 1.15
export const BUTTON_ZOOM_STEP = 1.25

export const INITIAL_VIEWER_TRANSFORM: ViewerTransform = {
  scale: 1,
  x: 0,
  y: 0,
  rotation: 0
}

export function clampScale(scale: number): number {
  if (!Number.isFinite(scale)) return 1
  const clamped = Math.min(MAX_IMAGE_SCALE, Math.max(MIN_IMAGE_SCALE, scale))
  return Math.round(clamped * 10000) / 10000
}

/**
 * 以指定视口中心偏移点为锚点缩放；缩回 100% 及以下时自动居中，避免图片拖出视野。
 */
export function zoomAtPoint(
  state: ViewerTransform,
  targetScale: number,
  pointerOffsetX = 0,
  pointerOffsetY = 0
): ViewerTransform {
  const nextScale = clampScale(targetScale)
  if (nextScale === state.scale) return state
  if (nextScale <= 1) {
    return { ...state, scale: nextScale, x: 0, y: 0 }
  }
  const ratio = nextScale / state.scale
  return {
    ...state,
    scale: nextScale,
    x: pointerOffsetX - (pointerOffsetX - state.x) * ratio,
    y: pointerOffsetY - (pointerOffsetY - state.y) * ratio
  }
}

/**
 * 根据滚轮事件计算缩放：鼠标滚轮按固定步进缩放，触控板微幅滚动按比例平滑缩放。
 */
export function zoomByWheel(
  state: ViewerTransform,
  deltaY: number,
  pointerOffsetX = 0,
  pointerOffsetY = 0,
  ctrlKey = false
): ViewerTransform {
  if (!Number.isFinite(deltaY) || deltaY === 0) return state
  let factor: number
  if (Math.abs(deltaY) < 40) {
    const raw = Math.exp(-deltaY * (ctrlKey ? 0.012 : 0.005))
    factor = Math.min(1.35, Math.max(0.75, raw))
  } else {
    factor = deltaY < 0 ? WHEEL_ZOOM_STEP : 1 / WHEEL_ZOOM_STEP
  }
  return zoomAtPoint(state, state.scale * factor, pointerOffsetX, pointerOffsetY)
}

/** 计算使图片以 1:1 原始像素尺寸显示所需的缩放倍率 */
export function computeActualSizeScale(
  naturalWidth: number,
  naturalHeight: number,
  renderedWidth: number,
  renderedHeight: number
): number {
  if (naturalWidth <= 0 || naturalHeight <= 0 || renderedWidth <= 0 || renderedHeight <= 0) return 1
  const ratio = Math.max(naturalWidth / renderedWidth, naturalHeight / renderedHeight)
  return clampScale(ratio)
}

/** 右键菜单坐标约束，避免溢出窗口边界 */
export function clampMenuPosition(
  x: number,
  y: number,
  menuWidth: number,
  menuHeight: number,
  viewportWidth: number,
  viewportHeight: number,
  padding = 8
): { x: number; y: number } {
  const maxX = Math.max(padding, viewportWidth - menuWidth - padding)
  const maxY = Math.max(padding, viewportHeight - menuHeight - padding)
  return {
    x: Math.max(padding, Math.min(x, maxX)),
    y: Math.max(padding, Math.min(y, maxY))
  }
}

export function formatZoomPercent(scale: number): string {
  return `${Math.round(scale * 100)}%`
}
