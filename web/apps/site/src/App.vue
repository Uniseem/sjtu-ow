<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from "vue"
import { RouterView, useRoute } from "vue-router"
import PageFrame from "./components/PageFrame.vue"
import CContextMenu from "./components/CContextMenu.vue"
import SiteFooter from "./components/SiteFooter.vue"
import SiteHeader from "./components/SiteHeader.vue"
import Toasts from "./components/Toasts.vue"
import WeChatHint from "./components/WeChatHint.vue"
import { useDocumentMeta } from "./meta"
import { consumeSeamSnapshot, seamOf, writeSeamSnapshot } from "./seams"

useDocumentMeta()

const route = useRoute()
const seam = computed(() => seamOf(route.path))
const stageEl = ref<HTMLDivElement | null>(null)

let cleanupListeners: (() => void) | null = null

onMounted(() => {
  const el = stageEl.value
  if (!el) return

  const reduced = Boolean(window.matchMedia?.("(prefers-reduced-motion: reduce)").matches)

  // Bridge full-document <a> navigations (e.g. PostCard -> ArticleDetail or
  // footer links) so the diagonal curtain eases from the previous page's exact
  // angle instead of snapping or replaying a fake flip.
  const prev = consumeSeamSnapshot(seam.value.key)
  if (prev && !reduced) {
    el.style.transition = "none"
    el.style.setProperty("--seam-l", prev.left)
    el.style.setProperty("--seam-r", prev.right)
    void window.getComputedStyle(el).getPropertyValue("--seam-l")
    el.style.removeProperty("transition")
    el.style.removeProperty("--seam-l")
    el.style.removeProperty("--seam-r")
  }

  const recordSnapshot = () => {
    const cs = window.getComputedStyle(el)
    const left = cs.getPropertyValue("--seam-l").trim()
    const right = cs.getPropertyValue("--seam-r").trim()
    if (!left || !right) return
    writeSeamSnapshot({ key: seam.value.key, left, right, ts: Date.now() })
  }

  window.addEventListener("pagehide", recordSnapshot)

  // Fallback scroll parallax driver for engines without CSS scroll() timelines.
  let offScroll: (() => void) | null = null
  const supportsScrollTimeline = Boolean(window.CSS?.supports?.("animation-timeline", "scroll()"))
  if (!supportsScrollTimeline && !reduced) {
    let raf = 0
    const syncScroll = () => {
      raf = 0
      const progress = Math.min(1, Math.max(0, window.scrollY / 560))
      el.style.setProperty("--head-scroll", progress.toFixed(4))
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
    window.removeEventListener("pagehide", recordSnapshot)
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
  <div ref="stageEl" class="c-route-stage flex flex-1 flex-col" :class="`c-route-stage--${seam.key}`" :data-seam-dir="seam.dir">
    <SiteHeader />
    <RouterView v-slot="{ Component, route: currentRoute }">
      <PageFrame v-if="Component" :key="currentRoute.fullPath"><component :is="Component" /></PageFrame>
    </RouterView>
    <SiteFooter />
  </div>
  <Toasts />
  <CContextMenu />
</template>
