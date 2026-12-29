// @vitest-environment jsdom
import { act, createElement } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ImageLightbox } from '../src/components/ImageLightbox'
import { ImageView } from '../src/components/ImageView'
import {
  INITIAL_VIEWER_TRANSFORM,
  MAX_IMAGE_SCALE,
  MIN_IMAGE_SCALE,
  clampMenuPosition,
  clampScale,
  computeActualSizeScale,
  formatZoomPercent,
  zoomAtPoint,
  zoomByWheel
} from '../src/lib/image-viewer'

vi.mock('@tiptap/react', () => ({
  NodeViewWrapper: ({ children, className }: { children: React.ReactNode; className?: string }) =>
    createElement('div', { className }, children)
}))

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

describe('image-viewer math helpers', () => {
  it('clamps scale within valid bounds and formats percentage', () => {
    expect(clampScale(0.01)).toBe(MIN_IMAGE_SCALE)
    expect(clampScale(99)).toBe(MAX_IMAGE_SCALE)
    expect(clampScale(Number.NaN)).toBe(1)
    expect(formatZoomPercent(1.254)).toBe('125%')
  })

  it('zooms around cursor anchor when magnifying and re-centers when zooming back to <= 1', () => {
    // Cursor 100px right, 50px down from center; zoom 1x -> 2x
    const zoomed = zoomAtPoint(INITIAL_VIEWER_TRANSFORM, 2, 100, 50)
    expect(zoomed.scale).toBe(2)
    expect(zoomed.x).toBe(-100)
    expect(zoomed.y).toBe(-50)

    // Zooming further 2x -> 4x around the same point keeps the point fixed
    const zoomedMore = zoomAtPoint(zoomed, 4, 100, 50)
    expect(zoomedMore.scale).toBe(4)
    expect(zoomedMore.x).toBe(-300)
    expect(zoomedMore.y).toBe(-150)

    // Zooming back to 1x or below centers the image
    const reset = zoomAtPoint(zoomedMore, 1, 100, 50)
    expect(reset.scale).toBe(1)
    expect(reset.x).toBe(0)
    expect(reset.y).toBe(0)
  })

  it('handles both discrete mouse wheel ticks and smooth trackpad deltas', () => {
    const up = zoomByWheel(INITIAL_VIEWER_TRANSFORM, -120, 0, 0)
    expect(up.scale).toBeGreaterThan(1)

    const down = zoomByWheel(up, 120, 0, 0)
    expect(down.scale).toBeCloseTo(1, 3)

    const trackpadUp = zoomByWheel(INITIAL_VIEWER_TRANSFORM, -10, 0, 0, true)
    expect(trackpadUp.scale).toBeGreaterThan(1)
    expect(trackpadUp.scale).toBeLessThan(up.scale)
  })

  it('computes 1:1 actual size scale and clamps context menu coordinates', () => {
    expect(computeActualSizeScale(2000, 1000, 1000, 500)).toBe(2)
    expect(computeActualSizeScale(0, 1000, 1000, 500)).toBe(1)

    expect(clampMenuPosition(950, 750, 180, 220, 1000, 800)).toEqual({ x: 812, y: 572 })
    expect(clampMenuPosition(-20, -10, 180, 220, 1000, 800)).toEqual({ x: 8, y: 8 })
  })
})

describe('ImageLightbox UI interactions', () => {
  let host: HTMLDivElement
  let root: Root

  beforeEach(() => {
    host = document.createElement('div')
    document.body.appendChild(host)
    root = createRoot(host)
  })

  afterEach(() => {
    act(() => root.unmount())
    host.remove()
  })

  it('supports wheel zoom, toolbar controls, multi-image navigation, and Escape/backdrop close', () => {
    const onClose = vi.fn()
    const images = [
      { src: 'a.png', displaySrc: '/mg-asset/a.png', alt: '第一张图' },
      { src: 'b.png', displaySrc: '/mg-asset/b.png', alt: '第二张图' }
    ]

    act(() => {
      root.render(createElement(ImageLightbox, { images, initialIndex: 0, onClose }))
    })

    const dialog = document.body.querySelector('.image-lightbox') as HTMLElement
    expect(dialog).toBeTruthy()
    expect(dialog.querySelector('.image-lightbox-scale')?.textContent).toBe('100%')
    expect(dialog.querySelector('.image-lightbox-caption')?.textContent).toBe('第一张图')
    expect(dialog.querySelector('.image-lightbox-counter')?.textContent).toBe('1 / 2')

    // Wheel up zooms in and prevents default scroll
    const stage = dialog.querySelector('.image-lightbox-stage') as HTMLElement
    const wheelEvent = new WheelEvent('wheel', { deltaY: -120, cancelable: true })
    act(() => {
      stage.dispatchEvent(wheelEvent)
    })
    expect(wheelEvent.defaultPrevented).toBe(true)
    expect(dialog.querySelector('.image-lightbox-scale')?.textContent).toBe('115%')

    // Click zoom in button
    const zoomInBtn = dialog.querySelector('button[aria-label="放大"]') as HTMLButtonElement
    act(() => zoomInBtn.click())
    expect(dialog.querySelector('.image-lightbox-scale')?.textContent).toBe('144%')

    // Rotate with keyboard 'r'
    act(() => {
      window.dispatchEvent(new KeyboardEvent('keydown', { key: 'r' }))
    })
    const img = dialog.querySelector('.image-lightbox-img') as HTMLImageElement
    expect(img.style.transform).toContain('rotate(90deg)')

    // Reset with keyboard '0'
    act(() => {
      window.dispatchEvent(new KeyboardEvent('keydown', { key: '0' }))
    })
    expect(dialog.querySelector('.image-lightbox-scale')?.textContent).toBe('100%')
    expect(img.style.transform).toContain('rotate(0deg)')

    // Next image with ArrowRight
    act(() => {
      window.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowRight' }))
    })
    expect(dialog.querySelector('.image-lightbox-caption')?.textContent).toBe('第二张图')
    expect(dialog.querySelector('.image-lightbox-counter')?.textContent).toBe('2 / 2')

    // Escape closes
    act(() => {
      window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    })
    expect(onClose).toHaveBeenCalledTimes(1)

    // Backdrop click closes
    act(() => {
      stage.click()
    })
    expect(onClose).toHaveBeenCalledTimes(2)
  })
})

describe('ImageView triggers', () => {
  let host: HTMLDivElement
  let root: Root

  beforeEach(() => {
    host = document.createElement('div')
    document.body.appendChild(host)
    root = createRoot(host)
    ;(window as unknown as { markgo: unknown }).markgo = {
      image: {
        uploadToHost: vi.fn(),
        download: vi.fn(),
        uploadPaths: vi.fn(),
        reveal: vi.fn()
      },
      fs: { pickImage: vi.fn() },
      shell: { openExternal: vi.fn() }
    }
  })

  afterEach(() => {
    act(() => root.unmount())
    host.remove()
  })

  it('opens image preview via double-click, right-click context menu, and toolbar button', () => {
    const onPreviewImage = vi.fn()
    const props = {
      node: { attrs: { src: 'https://example.com/demo.png', alt: '示例图', title: '' } },
      updateAttributes: vi.fn(),
      deleteNode: vi.fn(),
      selected: false,
      editor: { isEditable: true },
      extension: { options: { onPreviewImage } },
      getPos: () => 12
    } as unknown as Parameters<typeof ImageView>[0]

    act(() => {
      root.render(createElement(ImageView, props))
    })

    const img = host.querySelector('img') as HTMLImageElement
    expect(img).toBeTruthy()

    // 1. Double-click on image
    act(() => {
      img.dispatchEvent(new MouseEvent('dblclick', { bubbles: true, cancelable: true }))
    })
    expect(onPreviewImage).toHaveBeenCalledTimes(1)
    expect(onPreviewImage).toHaveBeenLastCalledWith({
      pos: 12,
      src: 'https://example.com/demo.png',
      alt: '示例图',
      title: ''
    })

    // 2. Right-click context menu -> 放大查看
    const frame = host.querySelector('.image-frame') as HTMLElement
    act(() => {
      frame.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, cancelable: true, clientX: 120, clientY: 140 }))
    })
    const menu = document.body.querySelector('.image-context-menu') as HTMLElement
    expect(menu).toBeTruthy()
    const zoomMenuItem = Array.from(menu.querySelectorAll('button')).find((b) => b.textContent?.includes('放大查看')) as HTMLButtonElement
    expect(zoomMenuItem).toBeTruthy()
    act(() => {
      zoomMenuItem.click()
    })
    expect(onPreviewImage).toHaveBeenCalledTimes(2)
    expect(document.body.querySelector('.image-context-menu')).toBeNull()

    // 3. Hover toolbar zoom button
    const zoomBtn = host.querySelector('.image-toolbar button[title*="放大查看"]') as HTMLButtonElement
    expect(zoomBtn).toBeTruthy()
    act(() => {
      zoomBtn.click()
    })
    expect(onPreviewImage).toHaveBeenCalledTimes(3)
  })
})
