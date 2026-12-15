<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue"

// Zero-lag GPU-composited stage carousel (361):
// - SSR & initial hydration render ONLY the first slide (no 10-image network
//   burst, no offscreen VRAM explosion, zero filter: blur rasterization).
// - On the client, preloads and decodes the next slide off-thread before
//   crossfading between two reusable <img> layers with pure opacity + scale3d.
// - Automatically pauses when scrolled out of view or when the tab is hidden.
const props = withDefaults(
  defineProps<{ slides: string[]; width?: number; height?: number; intervalMs?: number }>(),
  { width: 2400, height: 702, intervalMs: 5600 },
)

const rootEl = ref<HTMLElement | null>(null)
const hydrated = ref(false)
const activeSlot = ref<"a" | "b">("a")
const srcA = ref(props.slides[0] ?? "")
const srcB = ref(props.slides[1] ?? props.slides[0] ?? "")
const hasTwo = computed(() => props.slides.length > 1)

let currentIndex = 0
let timer: ReturnType<typeof setTimeout> | null = null
let observer: IntersectionObserver | null = null
let hiddenByTab = false
let hiddenByScroll = false
let destroyed = false

watch(
  () => props.slides,
  (next) => {
    currentIndex = 0
    activeSlot.value = "a"
    srcA.value = next[0] ?? ""
    srcB.value = next[1] ?? next[0] ?? ""
  },
)

function clearTimer(): void {
  if (timer !== null) {
    clearTimeout(timer)
    timer = null
  }
}

function scheduleNext(): void {
  clearTimer()
  if (destroyed || !hasTwo.value || hiddenByTab || hiddenByScroll) return
  timer = setTimeout(() => {
    void advance()
  }, props.intervalMs)
}

async function preloadImage(url: string): Promise<void> {
  if (typeof Image === "undefined" || !url) return
  await new Promise<void>((resolve) => {
    const img = new Image()
    img.decoding = "async"
    img.onload = () => {
      if (typeof img.decode === "function") {
        img.decode().then(() => resolve(), () => resolve())
      } else {
        resolve()
      }
    }
    img.onerror = () => resolve()
    img.src = url
  })
}

async function advance(): Promise<void> {
  if (destroyed || !hasTwo.value || hiddenByTab || hiddenByScroll) return
  const nextIndex = (currentIndex + 1) % props.slides.length
  const nextSrc = props.slides[nextIndex]
  if (!nextSrc) return
  await preloadImage(nextSrc)
  if (destroyed || hiddenByTab || hiddenByScroll) return
  currentIndex = nextIndex
  if (activeSlot.value === "a") {
    srcB.value = nextSrc
    activeSlot.value = "b"
  } else {
    srcA.value = nextSrc
    activeSlot.value = "a"
  }
  scheduleNext()
}

function onVisibilityChange(): void {
  hiddenByTab = document.visibilityState === "hidden"
  if (hiddenByTab) clearTimer()
  else scheduleNext()
}

onMounted(() => {
  if (!hasTwo.value) return
  const reduced = Boolean(window.matchMedia?.("(prefers-reduced-motion: reduce)").matches)
  if (reduced) return

  hydrated.value = true
  document.addEventListener("visibilitychange", onVisibilityChange)

  if (typeof IntersectionObserver !== "undefined" && rootEl.value) {
    observer = new IntersectionObserver(
      (entries) => {
        const entry = entries[0]
        if (!entry) return
        hiddenByScroll = !entry.isIntersecting
        if (hiddenByScroll) clearTimer()
        else if (timer === null) scheduleNext()
      },
      { threshold: 0.04 },
    )
    observer.observe(rootEl.value)
  }

  scheduleNext()
})

onBeforeUnmount(() => {
  destroyed = true
  clearTimer()
  document.removeEventListener("visibilitychange", onVisibilityChange)
  observer?.disconnect()
  observer = null
})
</script>

<template>
  <div ref="rootEl" class="c-stage-carousel" aria-hidden="true">
    <img
      v-if="srcA"
      class="c-stage-carousel__slide"
      :class="{ 'is-active': activeSlot === 'a' }"
      :src="srcA"
      alt=""
      :width="width"
      :height="height"
      fetchpriority="high"
      decoding="async"
    >
    <img
      v-if="hydrated && hasTwo && srcB"
      class="c-stage-carousel__slide"
      :class="{ 'is-active': activeSlot === 'b' }"
      :src="srcB"
      alt=""
      :width="width"
      :height="height"
      decoding="async"
    >
  </div>
</template>
