// Cross-browser clipboard write helper (Chrome, Edge, Firefox, Safari) with
// readonly offscreen textarea fallback when Clipboard API or HTTPS is absent.
export async function copyToClipboard(text: string): Promise<boolean> {
  if (!text || typeof document === "undefined") return false
  if (typeof navigator !== "undefined" && navigator.clipboard?.writeText && (typeof window === "undefined" || window.isSecureContext !== false)) {
    try {
      await navigator.clipboard.writeText(text)
      return true
    } catch {
      // Fall through to execCommand fallback.
    }
  }
  const area = document.createElement("textarea")
  area.value = text
  area.setAttribute("readonly", "")
  area.className = "sr-only"
  document.body.appendChild(area)
  area.select()
  let ok = false
  try {
    ok = Boolean(document.execCommand?.("copy"))
  } catch {
    ok = false
  } finally {
    area.remove()
  }
  return ok
}
