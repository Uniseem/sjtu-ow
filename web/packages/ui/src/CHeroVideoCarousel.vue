<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from "vue"
import type { HeroVideoSlide } from "@sjtu-ow/shared/pictures"

const props = defineProps<{
  videos: readonly HeroVideoSlide[]
}>()

const rootEl = ref<HTMLElement | null>(null)
const videoA = ref<HTMLVideoElement | null>(null)
const videoB = ref<HTMLVideoElement | null>(null)

const clientReady = ref(false)
const activeSlot = ref<"a" | "b" | null>(null)
const currentIndex = ref(0)

const firstPoster = computed(() => props.videos[0]?.poster ?? "")

let slotIndexA = 0
let slotIndexB = 1
let pausedByVisibility = false
let pausedByScroll = false
let watchdogTimer: ReturnType<typeof setTimeout> | null = null
let observer: IntersectionObserver | null = null
let advancing = false

function clearWatchdog(): void {
  if (watchdogTimer !== null) {
    clearTimeout(watchdogTimer)
    watchdogTimer = null
  }
}

function getSlotEl(slot: "a" | "b"): HTMLVideoElement | null {
  return slot === "a" ? videoA.value : videoB.value
}

function armWatchdog(slot: "a" | "b"): void {
  clearWatchdog()
  watchdogTimer = setTimeout(() => {
    if (activeSlot.value === slot && !pausedByVisibility && !pausedByScroll) {
      advanceFrom(slot)
    }
  }, 8500)
}

function preloadStandby(standby: "a" | "b", idx: number): void {
  const el = getSlotEl(standby)
  const item = props.videos[idx]
  if (!el || !item) return
  if (standby === "a") slotIndexA = idx
  else slotIndexB = idx
  if (el.getAttribute("src") !== item.src) {
    el.setAttribute("src", item.src)
    el.setAttribute("poster", item.poster)
    el.load()
  }
}

function playSlot(slot: "a" | "b", idx: number): void {
  const el = getSlotEl(slot)
  const item = props.videos[idx]
  if (!el || !item) return
  currentIndex.value = idx
  if (el.getAttribute("src") !== item.src) {
    el.setAttribute("src", item.src)
    el.setAttribute("poster", item.poster)
    el.load()
  } else {
    try {
      el.currentTime = 0
    } catch {
      // Ignore seek before metadata ready.
    }
  }
  el.muted = true
  const p = el.play()
  if (p && typeof p.then === "function") {
    p.then(() => {
      activeSlot.value = slot
      armWatchdog(slot)
      if (props.videos.length > 1) {
        const standby: "a" | "b" = slot === "a" ? "b" : "a"
        const nextIdx = (idx + 1) % props.videos.length
        preloadStandby(standby, nextIdx)
      }
    }).catch(() => {
      // Autoplay blocked (e.g. strict power-saver): fall back cleanly to poster rotation.
      armWatchdog(slot)
    })
  }
}

function advanceFrom(slot: "a" | "b"): void {
  if (advancing || props.videos.length < 2) {
    const single = getSlotEl(slot)
    if (single && !pausedByVisibility && !pausedByScroll) {
      single.currentTime = 0
      void single.play().catch(() => {})
      armWatchdog(slot)
    }
    return
  }
  advancing = true
  const nextSlot: "a" | "b" = slot === "a" ? "b" : "a"
  const nextIdx = slot === "a" ? slotIndexB : slotIndexA
  const prevEl = getSlotEl(slot)
  playSlot(nextSlot, nextIdx)
  setTimeout(() => {
    if (prevEl && activeSlot.value === nextSlot) {
      prevEl.pause()
    }
    advancing = false
  }, 950)
}

function onEnded(slot: "a" | "b"): void {
  if (activeSlot.value !== slot) return
  advanceFrom(slot)
}

function syncPlaybackPause(): void {
  const shouldPause = pausedByVisibility || pausedByScroll
  const cur = activeSlot.value ? getSlotEl(activeSlot.value) : null
  if (!cur) return
  if (shouldPause) {
    clearWatchdog()
    cur.pause()
  } else if (activeSlot.value) {
    const slot = activeSlot.value
    void cur.play().then(() => armWatchdog(slot)).catch(() => {})
  }
}

function onVisibilityChange(): void {
  pausedByVisibility = document.visibilityState === "hidden"
  syncPlaybackPause()
}

onMounted(() => {
  if (!props.videos.length) return
  const reduced = Boolean(window.matchMedia?.("(prefers-reduced-motion: reduce)").matches)
  if (reduced) return

  clientReady.value = true
  requestAnimationFrame(() => {
    slotIndexA = 0
    slotIndexB = props.videos.length > 1 ? 1 : 0
    playSlot("a", 0)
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
  clearWatchdog()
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
    <template v-if="clientReady">
      <video
        ref="videoA"
        class="c-hero-video__layer"
        :class="{ 'is-active': activeSlot === 'a' }"
        muted
        playsinline
        preload="auto"
        tabindex="-1"
        @ended="onEnded('a')"
      />
      <video
        ref="videoB"
        class="c-hero-video__layer"
        :class="{ 'is-active': activeSlot === 'b' }"
        muted
        playsinline
        preload="metadata"
        tabindex="-1"
        @ended="onEnded('b')"
      />
    </template>
  </div>
</template>
