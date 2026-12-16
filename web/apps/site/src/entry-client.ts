import "@sjtu-ow/styles/dist/site.css"
import { buildURL, createClient, getApiSession, type CallOptions, type Requester } from "@sjtu-ow/api"
import { reactive } from "vue"
import { loadRouteLocation, type RouteLocationNormalized, type RouteLocationResolved } from "vue-router"
import { API } from "./api"
import { createApp } from "./main"
import { Loadbar, progressFromMatrix } from "./loadbar"
import { flat, statusOf, type PageData } from "./router"
import { toast } from "./toasts"
import { VIEWER, type Viewer } from "./viewer"
import { installDropdowns } from "./dropdowns"
import { ANCHOR_LAMBDA, installSmoothScroll } from "./smooth-scroll"
import { PageRedirect, safeNext } from "@sjtu-ow/shared/navigation"
import { permitProgrammaticLeave } from "@sjtu-ow/shared/leave"

document.documentElement.classList.add("js-booting")

const raw = document.getElementById("ow-state")?.textContent ?? "null"
const state = JSON.parse(raw) as { data: PageData | null; viewer?: Viewer }
const page = reactive<PageData>(state.data ?? { title: "" })
const viewer = reactive<Viewer>(state.viewer ?? { user: null })

// Same-origin calls to Go. After every successful write the session is read
// again: the nickname, the letters waiting, the caps.
const getCache = new Map<string, { exp: number; data?: unknown; inflight?: Promise<unknown> }>()
const rawApi = createClient({
  beforeAssign: permitProgrammaticLeave,
  onWrite: () => {
    getCache.clear()
    getApiSession(rawApi, { refresh: true }).then(
      (body) => {
        viewer.user = body.user && typeof body.user.nickname === "string" ? body.user : null
        viewer.site = (body as typeof body & { site?: Viewer["site"] }).site
      },
      () => {},
    )
  },
})
const api: Requester = async <T>(method: string, path: string, options: CallOptions = {}): Promise<T> => {
  if (method !== "GET") {
    getCache.clear()
    try {
      return await rawApi<T>(method, path, options)
    } finally {
      getCache.clear()
    }
  }
  const bypass =
    Boolean(options.signal || options.query?.refresh) ||
    path.startsWith("/api/admin/") ||
    path.startsWith("/api/auth/")
  if (bypass) return rawApi<T>(method, path, options)
  const key = buildURL(path, options)
  const now = performance.now()
  const hit = getCache.get(key)
  if (hit) {
    if (hit.inflight) return (await hit.inflight) as T
    if (now < hit.exp) return structuredClone(hit.data) as T
  }
  const inflight = rawApi<T>(method, path, options).then(
    (res) => {
      if (getCache.size >= 64) getCache.clear()
      getCache.set(key, { exp: performance.now() + 8_000, data: res })
      return res
    },
    (err) => {
      getCache.delete(key)
      throw err
    },
  )
  getCache.set(key, { exp: 0, inflight })
  return structuredClone(await inflight) as T
}

const { app, router } = createApp(false)
app.provide("page-data", page)
app.provide(VIEWER, viewer)
app.provide(API, api)
installDropdowns()

// The route loadbar: not on the first (server-rendered) page, only on
// navigations from one page to another.
const bar = new Loadbar(document.documentElement, () =>
  progressFromMatrix(getComputedStyle(document.querySelector(".c-loadbar") ?? document.body).transform),
)
let navigation = 0
type AnyResolvedRoute = RouteLocationNormalized | RouteLocationResolved
const earlyLoads = new WeakMap<RouteLocationNormalized, Promise<PageData>>()
const pointerPrefetches = new Map<string, { exp: number; promise: Promise<PageData> }>()
function authBlocked(to: AnyResolvedRoute): boolean {
  return (to.meta.auth === "member" && viewer.user === null) || Boolean(to.meta.guest && viewer.user !== null)
}
function loadPage(to: AnyResolvedRoute): Promise<PageData> {
  return Promise.resolve().then(() => to.meta.load!({
    params: flat(to.params), query: flat(to.query), url: to.fullPath,
    api, viewer: async () => viewer, fetch, apiBase: "",
  }))
}

router.beforeEach((to, from) => {
  navigation++
  if (!from.matched.length) return
  bar.start()
  if (to.meta.earlyLoad && to.meta.load && !authBlocked(to)) {
    const warm = pointerPrefetches.get(to.fullPath)
    pointerPrefetches.delete(to.fullPath)
    const pending = warm && performance.now() < warm.exp ? warm.promise : loadPage(to)
    void pending.catch(() => {})
    earlyLoads.set(to, pending)
  }
})
router.afterEach((_to, from) => {
  if (from.matched.length) bar.arrive()
})
// A chunk that is not there any more a new build went out while this tab was
// open or a page whose code broke: load the address whole, once
//.
router.onError((_err, to) => {
  bar.stop()
  if (!to) return
  // At most once a minute per address, or a chunk that is really broken
  // would reload forever.
  const key = "ow-reload:" + to.fullPath
  try {
    const last = Number(sessionStorage.getItem(key) ?? 0)
    if (Date.now() - last < 60_000) return
    sessionStorage.setItem(key, String(Date.now()))
  } catch {
    return
  }
  window.location.assign(to.fullPath)
})

function resolvePrefetchTarget(event: Event): RouteLocationResolved | null {
  if (!(event.target instanceof Element)) return null
  const link = event.target.closest<HTMLAnchorElement>("a[href]")
  if (!link || link.download || (link.target && link.target !== "_self") || link.relList.contains("external")) return null
  let url: URL
  try {
    url = new URL(link.href, location.href)
  } catch {
    return null
  }
  if (url.origin !== location.origin || /^\/(?:api|admin|accounts\/logout)(?:\/|$)/.test(url.pathname)) return null
  const target = router.resolve(url.pathname + url.search)
  if (!target.matched.length || !target.meta.earlyLoad || target.fullPath === router.currentRoute.value.fullPath || authBlocked(target)) return null
  return target
}
const warmedChunks = new Set<string>()
function warmChunk(event: Event): void {
  const target = resolvePrefetchTarget(event)
  if (!target || warmedChunks.has(target.matched[target.matched.length - 1]!.path)) return
  warmedChunks.add(target.matched[target.matched.length - 1]!.path)
  void loadRouteLocation(target).catch(() => {})
}
function warmDataOnPress(event: PointerEvent): void {
  if (event.button !== 0 || event.metaKey || event.ctrlKey || event.altKey || event.shiftKey) return
  const target = resolvePrefetchTarget(event)
  if (!target || !target.meta.load) return
  void loadRouteLocation(target).catch(() => {})
  const existing = pointerPrefetches.get(target.fullPath)
  if (existing && performance.now() < existing.exp) return
  const promise = loadPage(target)
  void promise.catch(() => {})
  pointerPrefetches.set(target.fullPath, { exp: performance.now() + 4_000, promise })
}

function onInternalLinkClick(event: MouseEvent): void {
  if (
    event.defaultPrevented ||
    event.button !== 0 ||
    event.metaKey ||
    event.ctrlKey ||
    event.altKey ||
    event.shiftKey
  ) {
    return
  }
  if (!(event.target instanceof Element)) return
  const link = event.target.closest<HTMLAnchorElement>("a[href]")
  if (!link || link.hasAttribute("download") || (link.target && link.target !== "_self") || link.relList.contains("external")) {
    return
  }
  let url: URL
  try {
    url = new URL(link.href, location.href)
  } catch {
    return
  }
  if (url.origin !== location.origin || /^\/(?:api|admin|accounts\/logout)(?:\/|$)/.test(url.pathname)) return
  // Keep in-page #anchor jumps smooth via our weighted damped scroll engine when installed.
  if (url.pathname === location.pathname && url.search === location.search && url.hash) {
    const id = decodeURIComponent(url.hash.slice(1))
    const target = id ? document.getElementById(id) : null
    if (target && !window.matchMedia?.("(prefers-reduced-motion: reduce)")?.matches) {
      event.preventDefault()
      const margin = Number.parseFloat(getComputedStyle(target).scrollMarginTop) || 96
      const destY = target.getBoundingClientRect().top + window.scrollY - margin
      history.pushState(history.state, "", url.pathname + url.search + url.hash)
      smoothScroll.scrollTo(destY, { lambda: ANCHOR_LAMBDA })
    }
    return
  }
  const dest = url.pathname + url.search + url.hash
  const resolved = router.resolve(dest)
  if (!resolved.matched.length || authBlocked(resolved)) return
  event.preventDefault()
  void router.push(dest)
}

const smoothScroll = installSmoothScroll()

router.afterEach(() => {
  requestAnimationFrame(() => smoothScroll.sync())
})

router.isReady().then(() => {
  // createSSRApp: this hydrates the server's DOM (main.ts).
  app.mount("#app")
  document.documentElement.classList.remove("js-booting")
  document.documentElement.classList.add("js-ready")
  document.addEventListener("pointerover", warmChunk, { passive: true })
  document.addEventListener("focusin", warmChunk, { passive: true })
  document.addEventListener("touchstart", warmChunk, { passive: true })
  document.addEventListener("pointerdown", warmDataOnPress, { passive: true })
  document.addEventListener("click", onInternalLinkClick)
}).catch(() => {
  document.documentElement.classList.remove("js-booting")
})

// A whole-page load for what only the server paints: the login redirect and
// the error pages, with their real status codes.
function leave(url: string): false {
  bar.stop()
  window.location.assign(url)
  return false
}

router.beforeResolve(async (to, from) => {
  if (!from.matched.length) return
  if (to.meta.auth === "member" && viewer.user === null) {
    return leave("/accounts/login/?next=" + encodeURIComponent(to.fullPath))
  }
  if (to.meta.guest && viewer.user !== null) return leave(safeNext(to.query.next))
  const load = to.meta.load
  if (!load) return
  const current = navigation
  let data: PageData
  try {
    data = await (earlyLoads.get(to) ?? loadPage(to))
    if (current !== navigation) return false
    if (data.document) return leave(to.fullPath)
  } catch (err) {
    if (current !== navigation) return false
    if (err instanceof PageRedirect) return leave(err.location)
    const status = statusOf(err)
    // 401: the client has already sent the browser to the login page.
    if (status === 401) return false
    // Not reachable at all: stay on this page and say so.
    if (status === 0 || status === undefined || status >= 500) {
      bar.stop()
      toast(status === 0 ? "网络连不上，请稍后再试" : "暂时无法加载，请稍后再试", "error")
      return false
    }
    return leave(to.fullPath)
  }
  // Replace, not merge: keys from the previous page must not linger.
  for (const key of Object.keys(page)) {
    if (!(key in data)) delete page[key]
  }
  Object.assign(page, data)
})
