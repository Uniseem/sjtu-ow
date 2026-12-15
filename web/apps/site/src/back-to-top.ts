export const BACK_TO_TOP_THRESHOLD = 360

export function shouldShowBackToTop(scrollY: number, threshold = BACK_TO_TOP_THRESHOLD): boolean {
  return Number.isFinite(scrollY) && scrollY > threshold
}

export function scrollWindowToTop(win: Pick<Window, "scrollTo" | "matchMedia"> | undefined = typeof window !== "undefined" ? window : undefined): void {
  if (!win) return
  const calm = Boolean(win.matchMedia?.("(prefers-reduced-motion: reduce)")?.matches)
  win.scrollTo({ top: 0, behavior: calm ? "auto" : "smooth" })
}
