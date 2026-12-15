<script setup lang="ts">
import { inject, onBeforeUnmount, onMounted, ref } from "vue"
import { RouterView, useRoute, useRouter } from "vue-router"
import PageFrame from "./components/PageFrame.vue"
import CContextMenu from "./components/CContextMenu.vue"
import CookieConsent from "./components/CookieConsent.vue"
import SiteFooter from "./components/SiteFooter.vue"
import SiteHeader from "./components/SiteHeader.vue"
import Toasts from "./components/Toasts.vue"
import WeChatHint from "./components/WeChatHint.vue"
import { useDocumentMeta } from "./meta"
import {
  consumeSeamSnapshot,
  hasNightTopCurtain,
  isViewportAtTop,
  seamOf,
  writeSeamSnapshot,
  type SeamSpec,
} from "./seams"

useDocumentMeta()

const route = useRoute()
const router = useRouter()
const pageData = inject<Record<string, unknown>>("page-data", {})

// Initialised synchronously from the route & payload so SSR and hydration match.
const activeSeam = ref<SeamSpec>(seamOf(route.path))
const activeNightTop = ref<boolean>(hasNightTopCurtain(route.path, pageData))
const activeTopMorph = ref<boolean>(false)
const stageEl = ref<HTMLDivElement | null>(null)

type NavSnapshot = {
  atTop: boolean
  key: string
  nightTop: boolean
  hasCurtain: boolean
  headHeight: number
  seamL: string
  seamR: string
  footerL: string
  footerR: string
  seamColor: string
  glintColor: string
  surfaceColor: string
}

let pendingNav: NavSnapshot | null = null
let hydrated = false
let cleanupListeners: (() => void) | null = null

const MORPH_VARS = [
  "--curtain-offset",
  "--seam-l",
  "--seam-r",
  "--footer-l",
  "--footer-r",
  "--seam-color",
  "--seam-glint-color",
  "--curtain-top-bg",
] as const

function syncStageClasses(el: HTMLElement, prevKey: string, nextSeam: SeamSpec, nextNightTop: boolean): void {
  if (prevKey !== nextSeam.key) {
    el.classList.remove(`c-route-stage--${prevKey}`)
    el.classList.add(`c-route-stage--${nextSeam.key}`)
  }
  el.classList.toggle("is-curtain-night-top", nextNightTop)
  el.setAttribute("data-seam-dir", nextSeam.dir)
  activeSeam.value = nextSeam
  activeNightTop.value = nextNightTop
}

function runTopContinuousMorph(
  el: HTMLElement,
  prev: NavSnapshot,
  nextSeam: SeamSpec,
  nextNightTop: boolean,
): void {
  const newHead = el.querySelector<HTMLElement>("#main > header:first-child")
  const newCurtain = el.querySelector<HTMLElement>("#main > .c-curtain")
  const alignHeight = Boolean(prev.hasCurtain && newHead && newCurtain)

  activeTopMorph.value = true
  el.classList.add("is-top-morph")
  el.style.transition = "none"
  el.style.setProperty("--curtain-offset", "0px")
  const newHeadHeight = alignHeight && newHead ? newHead.getBoundingClientRect().height : 0
  const delta = alignHeight ? prev.headHeight - newHeadHeight : 0

  syncStageClasses(el, prev.key, nextSeam, nextNightTop)

  if (alignHeight) el.style.setProperty("--curtain-offset", `${delta.toFixed(2)}px`)
  if (prev.seamL) el.style.setProperty("--seam-l", prev.seamL)
  if (prev.seamR) el.style.setProperty("--seam-r", prev.seamR)
  if (prev.footerL) el.style.setProperty("--footer-l", prev.footerL)
  if (prev.footerR) el.style.setProperty("--footer-r", prev.footerR)
  if (prev.seamColor) el.style.setProperty("--seam-color", prev.seamColor)
  if (prev.glintColor) el.style.setProperty("--seam-glint-color", prev.glintColor)
  if (prev.surfaceColor) el.style.setProperty("--curtain-top-bg", prev.surfaceColor)

  // Commit the exact frame-0 geometry & colours before re-enabling @property transitions.
  void window.getComputedStyle(el).getPropertyValue("--curtain-top-bg")

  el.style.removeProperty("transition")
  for (const prop of MORPH_VARS) {
    el.style.removeProperty(prop)
  }
}

function onPageMounted(): void {
  if (!hydrated) return
  const el = stageEl.value
  const prev = pendingNav
  pendingNav = null
  const nextSeam = seamOf(route.path)
  const nextNightTop = hasNightTopCurtain(route.path, pageData)

  if (!el) {
    activeSeam.value = nextSeam
    activeNightTop.value = nextNightTop
    return
  }

  // Same route visual state (e.g. /news/ -> /news/?category=guides): hold steady.
  if (prev && prev.key === nextSeam.key && prev.nightTop === nextNightTop) {
    return
  }

  const reduced = Boolean(window.matchMedia?.("(prefers-reduced-motion: reduce)").matches)

  // Top-of-page switch: glide position, slope and colour continuously with 0px jump.
  if (prev && prev.atTop && !reduced) {
    runTopContinuousMorph(el, prev, nextSeam, nextNightTop)
    return
  }

  // Non-top switch: keep the standard scroll-to-top + slope easing behaviour.
  activeTopMorph.value = false
  el.classList.remove("is-top-morph")
  el.style.removeProperty("--curtain-offset")
  syncStageClasses(el, activeSeam.value.key, nextSeam, nextNightTop)
}

onMounted(() => {
  hydrated = true
  const el = stageEl.value
  if (!el) return

  const reduced = Boolean(window.matchMedia?.("(prefers-reduced-motion: reduce)").matches)

  // Bridge any full-document navigation fallback using the same top vs non-top rule.
  const prev = consumeSeamSnapshot(activeSeam.value.key)
  if (prev && !reduced) {
    if (prev.atTop) {
      runTopContinuousMorph(
        el,
        {
          atTop: true,
          key: activeSeam.value.key,
          nightTop: activeNightTop.value,
          hasCurtain: Boolean(prev.hasCurtain),
          headHeight: prev.headHeight ?? 0,
          seamL: prev.left,
          seamR: prev.right,
          footerL: prev.footerL ?? "",
          footerR: prev.footerR ?? "",
          seamColor: prev.seamColor ?? "",
          glintColor: prev.glintColor ?? "",
          surfaceColor: prev.surfaceColor ?? "",
        },
        activeSeam.value,
        activeNightTop.value,
      )
    } else {
      el.style.transition = "none"
      el.style.setProperty("--seam-l", prev.left)
      el.style.setProperty("--seam-r", prev.right)
      void window.getComputedStyle(el).getPropertyValue("--seam-l")
      el.style.removeProperty("transition")
      el.style.removeProperty("--seam-l")
      el.style.removeProperty("--seam-r")
    }
  }

  const captureNavSnapshot = (): NavSnapshot | null => {
    const cs = window.getComputedStyle(el)
    const head = el.querySelector<HTMLElement>("#main > header:first-child")
    const curtain = el.querySelector<HTMLElement>("#main > .c-curtain")
    const seamL = cs.getPropertyValue("--seam-l").trim()
    const seamR = cs.getPropertyValue("--seam-r").trim()
    if (!seamL || !seamR) return null
    return {
      atTop: isViewportAtTop(window.scrollY),
      key: activeSeam.value.key,
      nightTop: activeNightTop.value,
      hasCurtain: Boolean(head && curtain),
      headHeight: head ? head.getBoundingClientRect().height : 0,
      seamL,
      seamR,
      footerL: cs.getPropertyValue("--footer-l").trim(),
      footerR: cs.getPropertyValue("--footer-r").trim(),
      seamColor: cs.getPropertyValue("--seam-color").trim(),
      glintColor: cs.getPropertyValue("--seam-glint-color").trim(),
      surfaceColor: cs.getPropertyValue("--curtain-top-bg").trim(),
    }
  }

  const offBeforeEach = router.beforeEach((_to, from) => {
    if (!from.matched.length) return
    pendingNav = captureNavSnapshot()
  })

  const recordDocumentSnapshot = () => {
    const snap = captureNavSnapshot()
    if (!snap) return
    writeSeamSnapshot({
      key: snap.key,
      left: snap.seamL,
      right: snap.seamR,
      footerL: snap.footerL,
      footerR: snap.footerR,
      seamColor: snap.seamColor,
      glintColor: snap.glintColor,
      surfaceColor: snap.surfaceColor,
      atTop: snap.atTop,
      hasCurtain: snap.hasCurtain,
      headHeight: snap.headHeight,
      ts: Date.now(),
    })
  }

  window.addEventListener("pagehide", recordDocumentSnapshot)

  // Fallback scroll parallax driver for engines without CSS scroll() timelines
  // (e.g. Firefox / older Safari). Scoped strictly to the sticky head element
  // rather than .c-route-stage so scrolling never invalidates foreground styles.
  let offScroll: (() => void) | null = null
  const supportsScrollTimeline = Boolean(window.CSS?.supports?.("animation-timeline", "scroll()"))
  if (!supportsScrollTimeline && !reduced) {
    let raf = 0
    let lastVal = ""
    let lastHead: HTMLElement | null = null
    const syncScroll = () => {
      raf = 0
      const head = el.querySelector<HTMLElement>("#main > header:first-child, #main > .c-hero:first-child")
      if (!head) return
      const progress = Math.min(1, Math.max(0, window.scrollY / 560))
      const formatted = (Math.round(progress * 200) / 200).toFixed(3)
      if (head !== lastHead || formatted !== lastVal) {
        lastHead = head
        lastVal = formatted
        head.style.setProperty("--head-scroll", formatted)
      }
    }
    const onScroll = () => {
      if (!raf) raf = window.requestAnimationFrame(syncScroll)
    }
    syncScroll()
    window.addEventListener("scroll", onScroll, { passive: true })
    offScroll = () => {
      window.removeEventListener("scroll", onScroll)
      if (raf) window.cancelAnimationFrame(raf)
    }
  }

  cleanupListeners = () => {
    offBeforeEach()
    window.removeEventListener("pagehide", recordDocumentSnapshot)
    offScroll?.()
  }
})

onBeforeUnmount(() => {
  cleanupListeners?.()
  cleanupListeners = null
})
</script>
<template>
  <a href="#main" class="sr-only focus:not-sr-only focus:fixed focus:top-2 focus:left-2 focus:z-50 focus:bg-surface focus:px-4 focus:py-2">跳到正文</a>
  <WeChatHint />
  <div
    ref="stageEl"
    class="c-route-stage flex flex-1 flex-col"
    :class="[`c-route-stage--${activeSeam.key}`, { 'is-curtain-night-top': activeNightTop, 'is-top-morph': activeTopMorph }]"
    :data-seam-dir="activeSeam.dir"
  >
    <SiteHeader />
    <RouterView v-slot="{ Component, route: currentRoute }">
      <PageFrame v-if="Component" :key="currentRoute.fullPath">
        <component :is="Component" @vue:mounted="onPageMounted" />
      </PageFrame>
    </RouterView>
    <SiteFooter />
  </div>
  <CookieConsent />
  <Toasts />
  <CContextMenu />
</template>
