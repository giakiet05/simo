import { useRef, type MouseEvent, type PointerEvent } from 'react'

/** A pointer that moved less than this is a click. */
const threshold = 5

/** Lets a mouse drag a box that scrolls sideways. Touch and wheels scroll by themselves. */
export function useDragScroll<T extends HTMLElement>() {
  const start = useRef<{ x: number; left: number } | null>(null)
  const release = () => {
    start.current = null
  }
  return {
    onPointerDown: (event: PointerEvent<T>) => {
      if (event.pointerType === 'mouse') start.current = { x: event.clientX, left: event.currentTarget.scrollLeft }
    },
    onPointerMove: (event: PointerEvent<T>) => {
      if (!start.current) return
      const moved = start.current.x - event.clientX
      const box = event.currentTarget
      // Capturing only a real drag keeps clicks on what is inside the box.
      if (Math.abs(moved) > threshold && !box.hasPointerCapture(event.pointerId)) box.setPointerCapture(event.pointerId)
      if (box.hasPointerCapture(event.pointerId)) box.scrollLeft = start.current.left + moved
    },
    onPointerUp: release,
    onPointerCancel: release,
  }
}

/** Calls onSwipe with -1 for a drag to the right (the item before) and 1 for one to the left. */
export function useSwipe<T extends HTMLElement>(onSwipe?: (step: -1 | 1) => void) {
  const start = useRef<{ x: number; y: number } | null>(null)
  const swiped = useRef(false)
  if (!onSwipe) return {}
  return {
    onPointerDown: (event: PointerEvent<T>) => {
      start.current = { x: event.clientX, y: event.clientY }
      swiped.current = false
    },
    onPointerUp: (event: PointerEvent<T>) => {
      if (!start.current) return
      const [x, y] = [event.clientX - start.current.x, event.clientY - start.current.y]
      start.current = null
      if (Math.abs(x) <= 40 || Math.abs(x) <= Math.abs(y)) return
      swiped.current = true
      onSwipe(x > 0 ? -1 : 1)
    },
    // The browser still sends a click where the drag ends; it must not pick what is there.
    onClickCapture: (event: MouseEvent<T>) => {
      if (swiped.current) event.stopPropagation()
      swiped.current = false
    },
    onPointerCancel: () => {
      start.current = null
    },
  }
}
