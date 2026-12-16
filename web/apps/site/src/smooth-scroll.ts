// 380: Frame-rate-independent heavy damped wheel scrolling (Lenis-style exponential decay).
// Works directly with native window.scrollTo({ behavior: "instant" }) so position: sticky,
// .c-curtain parallax, scrollbar dragging, keyboard paging and #anchor links keep working.

export const WHEEL_LAMBDA = 3.6
export const TRACKPAD_LAMBDA = 7.5
export const ANCHOR_LAMBDA = 4.4
export const WHEEL_MULTIPLIER = 0.9
export const TRACKPAD_MULTIPLIER = 0.94
export const MAX_WHEEL_STEP = 260
export const TRACKPAD_DELTA_THRESHOLD = 40
export const SETTLE_EPSILON_PX = 0.5

export type WheelKind = "wheel" | "trackpad"

export function normalizeWheelDelta(input: {
  deltaY: number
  deltaMode?: number
  lineHeight?: number
  pageHeight?: number
}): number {
  const raw = input.deltaY
  if (!Number.isFinite(raw) || raw === 0) return 0
  const mode = input.deltaMode ?? 0
  if (mode === 1) return raw * (input.lineHeight ?? 40)
  if (mode === 2) return raw * (input.pageHeight ?? 900) * 0.85
  return raw
}

export function classifyWheelInput(deltaMode: number, rawDeltaY: number): WheelKind {
  if (deltaMode === 0 && Math.abs(rawDeltaY) < TRACKPAD_DELTA_THRESHOLD) {
    return "trackpad"
  }
  return "wheel"
}

export function clampWheelStep(px: number, kind: WheelKind): number {
  const mult = kind === "wheel" ? WHEEL_MULTIPLIER : TRACKPAD_MULTIPLIER
  const scaled = px * mult
  if (Math.abs(scaled) > MAX_WHEEL_STEP) {
    return Math.sign(scaled) * MAX_WHEEL_STEP
  }
  return scaled
}

/** Frame-rate-independent exponential damping (matches identical decay at 60Hz & 120Hz). */
export function dampScroll(current: number, target: number, lambda: number, dtSeconds: number): number {
  if (!Number.isFinite(current) || !Number.isFinite(target)) return 0
  const dt = Math.min(Math.max(dtSeconds, 0), 0.05)
  if (dt === 0) return current
  const factor = 1 - Math.exp(-lambda * dt)
  const next = current + (target - current) * factor
  if (Math.abs(target - next) < SETTLE_EPSILON_PX) return target
  return next
}

export type WheelNestingResult = "page" | "inner" | "modal"

function asElementNode(node: unknown): Element | null {
  if (!node || typeof node !== "object") return null
  if ("tagName" in node && typeof (node as { tagName?: unknown }).tagName === "string") {
    return node as Element
  }
  if ("parentElement" in node) {
    const parent = (node as { parentElement?: unknown }).parentElement
    if (parent && typeof parent === "object" && "tagName" in parent) return parent as Element
  }
  return null
}

export function inspectWheelTarget(
  target: EventTarget | null,
  deltaY: number,
  rootEl: Element | null,
  getStyle: (el: Element) => Pick<CSSStyleDeclaration, "overflowY" | "overflow"> = (el) => window.getComputedStyle(el),
): WheelNestingResult {
  let cur = asElementNode(target)

  while (cur && cur !== rootEl && cur.tagName !== "HTML" && cur.tagName !== "BODY") {
    const cs = getStyle(cur)
    const oy = cs.overflowY || cs.overflow || ""
    if ((oy === "auto" || oy === "scroll" || oy === "overlay") && cur.scrollHeight > cur.clientHeight + 1) {
      const canUp = deltaY < 0 && cur.scrollTop > 0.5
      const canDown = deltaY > 0 && cur.scrollTop + cur.clientHeight < cur.scrollHeight - 0.5
      if (canUp || canDown) return "inner"
    }
    if (cur.getAttribute("aria-modal") === "true" || (cur.tagName === "DIALOG" && cur.hasAttribute("open"))) {
      return "modal"
    }
    cur = cur.parentElement
  }
  return "page"
}

export type SmoothScrollController = {
  scrollTo: (top: number, opts?: { immediate?: boolean; lambda?: number }) => void
  sync: () => void
  destroy: () => void
}

let activeController: SmoothScrollController | null = null

export function getActiveSmoothScroll(): SmoothScrollController | null {
  return activeController
}

function clampPageY(y: number): number {
  const max = Math.max(0, document.documentElement.scrollHeight - window.innerHeight)
  if (!Number.isFinite(y)) return 0
  return Math.min(max, Math.max(0, y))
}

export function installSmoothScroll(): SmoothScrollController {
  if (typeof window === "undefined" || typeof document === "undefined") {
    return { scrollTo: () => {}, sync: () => {}, destroy: () => {} }
  }
  activeController?.destroy()

  const root = document.documentElement
  const mq = window.matchMedia?.("(prefers-reduced-motion: reduce)")
  let reduced = Boolean(mq?.matches)
  let currentY = window.scrollY
  let targetY = currentY
  let activeLambda = WHEEL_LAMBDA
  let rafId = 0
  let lastFrameAt = 0
  let expectedY = currentY
  let applyingFrame = false

  const syncClass = () => {
    root.classList.toggle("ow-smooth-wheel", !reduced)
  }
  syncClass()

  const stopAnim = () => {
    if (rafId) {
      window.cancelAnimationFrame(rafId)
      rafId = 0
    }
    lastFrameAt = 0
  }

  const sync = () => {
    stopAnim()
    currentY = window.scrollY
    targetY = currentY
    expectedY = currentY
  }

  const step = (now: number) => {
    rafId = 0
    if (reduced) {
      sync()
      return
    }
    // Clamp maxY live in case images/cards expanded document height mid-glide.
    targetY = clampPageY(targetY)
    const dt = lastFrameAt ? (now - lastFrameAt) / 1000 : 1 / 60
    lastFrameAt = now
    const nextY = dampScroll(currentY, targetY, activeLambda, dt)
    currentY = nextY
    expectedY = nextY
    applyingFrame = true
    window.scrollTo({ top: nextY, left: window.scrollX, behavior: "instant" as ScrollBehavior })
    applyingFrame = false
    // Browser clamps scrollY to max integer/fractional scroll range cleanly:
    expectedY = window.scrollY

    if (Math.abs(targetY - currentY) >= SETTLE_EPSILON_PX) {
      rafId = window.requestAnimationFrame(step)
    } else {
      if (Math.abs(targetY - window.scrollY) >= 0.5) {
        applyingFrame = true
        window.scrollTo({ top: targetY, left: window.scrollX, behavior: "instant" as ScrollBehavior })
        applyingFrame = false
      }
      currentY = window.scrollY
      targetY = currentY
      expectedY = currentY
      lastFrameAt = 0
    }
  }

  const ensureRunning = () => {
    if (!rafId && !reduced) {
      lastFrameAt = performance.now()
      rafId = window.requestAnimationFrame(step)
    }
  }

  const scrollTo: SmoothScrollController["scrollTo"] = (top, opts) => {
    const dest = clampPageY(top)
    if (reduced || opts?.immediate) {
      stopAnim()
      window.scrollTo({ top: dest, left: window.scrollX, behavior: "instant" as ScrollBehavior })
      currentY = window.scrollY
      targetY = currentY
      expectedY = currentY
      return
    }
    if (!rafId) {
      currentY = window.scrollY
    }
    targetY = dest
    activeLambda = opts?.lambda ?? ANCHOR_LAMBDA
    ensureRunning()
  }

  const onWheel = (event: WheelEvent) => {
    if (reduced || event.defaultPrevented || event.ctrlKey || event.metaKey || event.altKey || event.shiftKey) {
      return
    }
    if (Math.abs(event.deltaX) > Math.abs(event.deltaY)) return
    const deltaPx = normalizeWheelDelta({
      deltaY: event.deltaY,
      deltaMode: event.deltaMode,
      pageHeight: window.innerHeight,
    })
    if (deltaPx === 0) return

    const nesting = inspectWheelTarget(event.target, deltaPx, root)
    if (nesting !== "page") return

    event.preventDefault()
    if (!rafId) {
      currentY = window.scrollY
      targetY = currentY
    }
    const kind = classifyWheelInput(event.deltaMode, event.deltaY)
    activeLambda = kind === "wheel" ? WHEEL_LAMBDA : TRACKPAD_LAMBDA
    targetY = clampPageY(targetY + clampWheelStep(deltaPx, kind))
    ensureRunning()
  }

  const onScroll = () => {
    if (applyingFrame) return
    // Native scroll diverged from our animation (scrollbar drag, Space/PgDn, Ctrl+F, router).
    if (!rafId || Math.abs(window.scrollY - expectedY) > 2.5) {
      sync()
    }
  }

  const onReducedChange = () => {
    reduced = Boolean(mq?.matches)
    syncClass()
    if (reduced) sync()
  }

  window.addEventListener("wheel", onWheel, { passive: false })
  window.addEventListener("scroll", onScroll, { passive: true })
  mq?.addEventListener?.("change", onReducedChange)

  const controller: SmoothScrollController = {
    scrollTo,
    sync,
    destroy: () => {
      stopAnim()
      root.classList.remove("ow-smooth-wheel")
      window.removeEventListener("wheel", onWheel)
      window.removeEventListener("scroll", onScroll)
      mq?.removeEventListener?.("change", onReducedChange)
      if (activeController === controller) activeController = null
    },
  }
  activeController = controller
  return controller
}
