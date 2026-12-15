import { reactive } from "vue"

// Toasts ( c-toast): small notes that pop over the page and
// go away on their own. The list lives outside the components so anything
// can call toast; the container in App.vue paints what is in it.
export type ToastKind = "info" | "success" | "error" | "warning"

export type ToastPhase = "visible" | "leaving"
export type Toast = { id: number; text: string; kind: ToastKind; phase: ToastPhase; tag?: string }

export const toasts = reactive<Toast[]>([])

const LINGER = 4500
const REMOVE_AFTER = 200 // 180ms exit, plus one paint before removing the node.
let next = 1
const taggedTimers = new Map<string, () => void>()

export function beginToastLifetime(leave: () => void, remove: () => void): () => void {
  let exiting: ReturnType<typeof setTimeout> | undefined
  const visible = setTimeout(() => { leave(); exiting = setTimeout(remove, REMOVE_AFTER) }, LINGER)
  return () => { clearTimeout(visible); if (exiting !== undefined) clearTimeout(exiting) }
}

export function toast(text: string, kind: ToastKind = "info", tag?: string) {
  if (tag) {
    taggedTimers.get(tag)?.()
    taggedTimers.delete(tag)
    const prevIdx = toasts.findIndex((t) => t.tag === tag)
    if (prevIdx >= 0) toasts.splice(prevIdx, 1)
  }
  const item = reactive<Toast>({ id: next++, text, kind, phase: "visible", tag })
  toasts.push(item)
  const stop = beginToastLifetime(() => { item.phase = "leaving" }, () => {
    if (tag) taggedTimers.delete(tag)
    const at = toasts.indexOf(item)
    if (at >= 0) toasts.splice(at, 1)
  })
  if (tag) taggedTimers.set(tag, stop)
}
