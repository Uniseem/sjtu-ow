<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from "vue"
import { shouldReplayHeroClip, type HeroVideoSlide } from "@sjtu-ow/shared/pictures"

const props = defineProps<{
  videos: readonly HeroVideoSlide[]
}>()

const rootEl = ref<HTMLElement | null>(null)
const videoA = ref<HTMLVideoElement | null>(null)
const videoB = ref<HTMLVideoElement | null>(null)

// 378: SSR outputs only the lightweight 85 KB poster so first paint and JS
// hydration are never starved by MP4 streams; video slots mount on client
// after hydration and stagger standby preloading.
const clientReady = ref(false)
const activeSlot = ref<"a" | "b">("a")
const currentIndex = ref(0)

const firstPoster = computed(() => props.videos[0]?.poster ?? "")
const slotASrc = ref(props.videos[0]?.src ?? "")
const slotAPoster = ref(props.videos[0]?.poster ?? "")
// 380: Keep standby slot B empty on mount until preloadStandby() runs (~3.5s after hydration)
// so the second video clip never steals initial load bandwidth.
const slotBSrc = ref("")
const slotBPoster = ref("")

let slotIndexA = 0
let slotIndexB = -1
let pausedByVisibility = false
let pausedByScroll = false
let reducedMotion = false
let watchdogTimer: ReturnType<typeof setTimeout> | null = null
let pausePrevTimer: ReturnType<typeof setTimeout> | null = null
let standbyTimer: ReturnType<typeof setTimeout> | null = null
let observer: IntersectionObserver | null = null
let removeGestureUnlock: (() => void) | null = null
let advancing = false

function clearTimers(): void {
  if (watchdogTimer !== null) {
    clearTimeout(watchdogTimer)
    watchdogTimer = null
  }
  if (pausePrevTimer !== null) {
    clearTimeout(pausePrevTimer)
    pausePrevTimer = null
  }
  if (standbyTimer !== null) {
    clearTimeout(standbyTimer)
    standbyTimer = null
  }
}

function getSlotEl(slot: "a" | "b"): HTMLVideoElement | null {
  return slot === "a" ? videoA.value : videoB.value
}

function ensureMutedAttributes(el: HTMLVideoElement): void {
  el.defaultMuted = true
  el.muted = true
  el.playsInline = true
}

function armWatchdog(slot: "a" | "b", delayMs = 8200): void {
  if (watchdogTimer !== null) clearTimeout(watchdogTimer)
  watchdogTimer = setTimeout(() => {
    if (!pausedByVisibility && !pausedByScroll && !reducedMotion) {
      advanceFrom(slot)
    }
  }, delayMs)
}

function assignSlotSource(slot: "a" | "b", idx: number): void {
  const item = props.videos[idx]
  const el = getSlotEl(slot)
  if (!item) return
  if (slot === "a") {
    slotIndexA = idx
    if (slotASrc.value !== item.src) {
      slotASrc.value = item.src
      slotAPoster.value = item.poster
      if (el) {
        el.src = item.src
        el.poster = item.poster
        el.load()
      }
    }
  } else {
    slotIndexB = idx
    if (slotBSrc.value !== item.src) {
      slotBSrc.value = item.src
      slotBPoster.value = item.poster
      if (el) {
        el.src = item.src
        el.poster = item.poster
        el.load()
      }
    }
  }
}

function preloadStandby(active: "a" | "b", activeIdx: number): void {
  if (props.videos.length < 2) return
  const standby: "a" | "b" = active === "a" ? "b" : "a"
  const nextIdx = (activeIdx + 1) % props.videos.length
  assignSlotSource(standby, nextIdx)
  const standbyEl = getSlotEl(standby)
  if (standbyEl && standbyEl.preload !== "auto") {
    standbyEl.preload = "auto"
    if (standbyEl.readyState < 2) standbyEl.load()
  }
}

function installGestureUnlock(): void {
  if (removeGestureUnlock || typeof window === "undefined") return
  const events = ["pointerdown", "touchstart", "keydown"] as const
  const unlock = () => {
    removeGestureUnlock?.()
    removeGestureUnlock = null
    if (pausedByVisibility || pausedByScroll || reducedMotion) return
    const cur = getSlotEl(activeSlot.value)
    if (cur && cur.paused) {
      ensureMutedAttributes(cur)
      void cur.play().catch(() => {})
    }
  }
  for (const ev of events) window.addEventListener(ev, unlock, { passive: true, once: true })
  removeGestureUnlock = () => {
    for (const ev of events) window.removeEventListener(ev, unlock)
  }
}

function revealSlot(slot: "a" | "b", idx: number, prevSlot?: "a" | "b"): void {
  currentIndex.value = idx
  activeSlot.value = slot
  armWatchdog(slot)
  if (standbyTimer !== null) clearTimeout(standbyTimer)
  standbyTimer = setTimeout(() => {
    standbyTimer = null
    if (!pausedByVisibility && !pausedByScroll && !reducedMotion && activeSlot.value === slot) {
      preloadStandby(slot, idx)
    }
  }, prevSlot ? 1200 : 3500)
  if (prevSlot && prevSlot !== slot) {
    if (pausePrevTimer !== null) clearTimeout(pausePrevTimer)
    pausePrevTimer = setTimeout(() => {
      const prevEl = getSlotEl(prevSlot)
      if (prevEl && activeSlot.value === slot) prevEl.pause()
      advancing = false
      pausePrevTimer = null
    }, 940)
  } else {
    advancing = false
  }
}

function startSlot(slot: "a" | "b", idx: number, prevSlot?: "a" | "b"): void {
  assignSlotSource(slot, idx)
  const el = getSlotEl(slot)
  if (!el) {
    advancing = false
    return
  }
  ensureMutedAttributes(el)
  if (prevSlot) {
    try {
      el.currentTime = 0
    } catch {
      // Metadata not yet ready; browser starts at 0 once loaded.
    }
  }
  if (!el.paused && el.readyState >= 2 && !prevSlot) {
    revealSlot(slot, idx)
    return
  }
  const p = el.play()
  if (p && typeof p.then === "function") {
    p.then(() => {
      revealSlot(slot, idx, prevSlot)
    }).catch(() => {
      // OS Battery Saver / autoplay policy blocked ungestured video: still swap
      // posters smoothly on schedule and unlock video on first user gesture.
      installGestureUnlock()
      revealSlot(slot, idx, prevSlot)
    })
  } else {
    revealSlot(slot, idx, prevSlot)
  }
}

function advanceFrom(slot: "a" | "b"): void {
  if (reducedMotion || pausedByVisibility || pausedByScroll) return
  if (props.videos.length < 2) {
    const single = getSlotEl(slot)
    if (single) {
      try { single.currentTime = 0 } catch {}
      ensureMutedAttributes(single)
      void single.play().catch(() => installGestureUnlock())
      armWatchdog(slot)
    }
    return
  }
  if (advancing) return
  const nextSlot: "a" | "b" = slot === "a" ? "b" : "a"
  const curIdx = slot === "a" ? slotIndexA : slotIndexB
  const nextIdx = (curIdx + 1) % props.videos.length
  assignSlotSource(nextSlot, nextIdx)
  const curEl = getSlotEl(slot)
  const nextEl = getSlotEl(nextSlot)
  if (curEl && nextEl && shouldReplayHeroClip(curEl.readyState, nextEl.readyState)) {
    if (nextEl.preload !== "auto") {
      nextEl.preload = "auto"
      nextEl.load()
    }
    try { curEl.currentTime = 0 } catch {}
    ensureMutedAttributes(curEl)
    void curEl.play().catch(() => installGestureUnlock())
    armWatchdog(slot)
    return
  }
  advancing = true
  startSlot(nextSlot, nextIdx, slot)
}

function onEnded(slot: "a" | "b"): void {
  if (activeSlot.value !== slot) return
  advanceFrom(slot)
}

function syncPlaybackPause(): void {
  if (reducedMotion) return
  const shouldPause = pausedByVisibility || pausedByScroll
  const cur = getSlotEl(activeSlot.value)
  if (!cur) return
  if (shouldPause) {
    clearTimers()
    advancing = false
    cur.pause()
  } else {
    ensureMutedAttributes(cur)
    const slot = activeSlot.value
    void cur.play().then(() => armWatchdog(slot)).catch(() => {
      installGestureUnlock()
      armWatchdog(slot)
    })
  }
}

function onVisibilityChange(): void {
  pausedByVisibility = document.visibilityState === "hidden"
  syncPlaybackPause()
}

onMounted(() => {
  if (!props.videos.length) return
  reducedMotion = Boolean(window.matchMedia?.("(prefers-reduced-motion: reduce)").matches)
  if (reducedMotion) {
    videoA.value?.pause()
    return
  }

  clientReady.value = true
  requestAnimationFrame(() => {
    if (videoB.value) ensureMutedAttributes(videoB.value)
    startSlot("a", 0)
  })

  document.addEventListener("visibilitychange", onVisibilityChange)

  if (typeof IntersectionObserver !== "undefined" && rootEl.value) {
    observer = new IntersectionObserver(
      (entries) => {
        const entry = entries[0]
        if (!entry) return
        pausedByScroll = !entry.isIntersecting
        syncPlaybackPause()
      },
      { threshold: 0.05 },
    )
    observer.observe(rootEl.value)
  }
})

onBeforeUnmount(() => {
  clearTimers()
  removeGestureUnlock?.()
  removeGestureUnlock = null
  document.removeEventListener("visibilitychange", onVisibilityChange)
  observer?.disconnect()
  observer = null
  videoA.value?.pause()
  videoB.value?.pause()
})
</script>

<template>
  <div ref="rootEl" class="c-hero-video" aria-hidden="true" data-hero-video>
    <img
      v-if="firstPoster"
      class="c-hero-video__poster"
      :src="videos[currentIndex]?.poster || firstPoster"
      alt=""
      width="1600"
      height="900"
      fetchpriority="high"
      decoding="async"
    >
    <video
      v-if="clientReady && videos[0]"
      ref="videoA"
      class="c-hero-video__layer"
      :class="{ 'is-active': activeSlot === 'a' }"
      :src="slotASrc"
      :poster="slotAPoster"
      autoplay
      muted
      playsinline
      preload="metadata"
      tabindex="-1"
      @ended="onEnded('a')"
    ></video>
    <video
      v-if="clientReady && videos.length > 1"
      ref="videoB"
      class="c-hero-video__layer"
      :class="{ 'is-active': activeSlot === 'b' }"
      :src="slotBSrc || undefined"
      :poster="slotBPoster || undefined"
      muted
      playsinline
      preload="metadata"
      tabindex="-1"
      @ended="onEnded('b')"
    ></video>
  </div>
</template>
