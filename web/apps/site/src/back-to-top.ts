import { ANCHOR_LAMBDA, getActiveSmoothScroll } from "./smooth-scroll"

export const BACK_TO_TOP_THRESHOLD = 360

export function shouldShowBackToTop(scrollY: number, threshold = BACK_TO_TOP_THRESHOLD): boolean {
  return Number.isFinite(scrollY) && scrollY > threshold
}

export function scrollWindowToTop(win?: Pick<Window, "scrollTo" | "matchMedia">): void {
  if (!win) {
    const smooth = getActiveSmoothScroll()
    if (smooth) {
      smooth.scrollTo(0, { lambda: ANCHOR_LAMBDA })
      return
    }
    if (typeof window === "undefined") return
    win = window
  }
  const calm = Boolean(win.matchMedia?.("(prefers-reduced-motion: reduce)")?.matches)
  win.scrollTo({ top: 0, behavior: calm ? "auto" : "smooth" })
}
