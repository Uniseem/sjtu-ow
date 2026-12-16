<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue"

// Rack-focus depth-of-field stage carousel (347/352 visual + 366 GPU pipeline):
// - SSR renders Slide 1 sharp for zero-delay LCP & crawlers.
// - On hydration, locks focus with a shallow depth-of-field pull + gentle pan,
//   then pre-decodes each incoming 2400w banner off-thread before racking it
//   from defocused bokeh (blur + scale) into crisp sharpness (filter: none)
//   while the outgoing banner softly defocuses out.
// - Only 2 <img> layers ever exist in DOM; pauses automatically offscreen/hidden.
const props = withDefaults(
  defineProps<{ slides: string[]; width?: number; height?: number; intervalMs?: number }>(),
  { width: 2400, height: 702, intervalMs: 5000 },
)

const rootEl = ref<HTMLElement | null>(null)
const hydrated = ref(false)
const activeSlot = ref<"a" | "b">("a")
const modeA = ref<"idle" | "initial" | "rack-in" | "rack-out">("idle")
const modeB = ref<"idle" | "initial" | "rack-in" | "rack-out">("idle")
const srcA = ref(props.slides[0] ?? "")
const srcB = ref(props.slides[1] ?? props.slides[0] ?? "")
const hasTwo = computed(() => props.slides.length > 1)

let currentIndex = 0
let timer: ReturnType<typeof setTimeout> | null = null
let leaveTimer: ReturnType<typeof setTimeout> | null = null
let observer: IntersectionObserver | null = null
let hiddenByTab = false
let hiddenByScroll = false
let destroyed = false

watch(
  () => props.slides,
  (next) => {
    currentIndex = 0
    activeSlot.value = "a"
    modeA.value = hydrated.value ? "initial" : "idle"
    modeB.value = "idle"
    srcA.value = next[0] ?? ""
    srcB.value = next[1] ?? next[0] ?? ""
  },
)

function clearTimers(): void {
  if (timer !== null) {
    clearTimeout(timer)
    timer = null
  }
  if (leaveTimer !== null) {
    clearTimeout(leaveTimer)
    leaveTimer = null
  }
}

function scheduleNext(): void {
  if (timer !== null) clearTimeout(timer)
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
    modeB.value = "rack-in"
    modeA.value = "rack-out"
    if (leaveTimer !== null) clearTimeout(leaveTimer)
    leaveTimer = setTimeout(() => {
      if (activeSlot.value === "b") modeA.value = "idle"
      leaveTimer = null
    }, 1200)
  } else {
    srcA.value = nextSrc
    activeSlot.value = "a"
    modeA.value = "rack-in"
    modeB.value = "rack-out"
    if (leaveTimer !== null) clearTimeout(leaveTimer)
    leaveTimer = setTimeout(() => {
      if (activeSlot.value === "a") modeB.value = "idle"
      leaveTimer = null
    }, 1200)
  }
  scheduleNext()
}

function onVisibilityChange(): void {
  hiddenByTab = document.visibilityState === "hidden"
  if (hiddenByTab) {
    if (timer !== null) {
      clearTimeout(timer)
      timer = null
    }
  } else {
    scheduleNext()
  }
}

onMounted(() => {
  const reduced = Boolean(window.matchMedia?.("(prefers-reduced-motion: reduce)").matches)
  if (reduced) return

  hydrated.value = true
  modeA.value = "initial"

  if (!hasTwo.value) return
  document.addEventListener("visibilitychange", onVisibilityChange)

  if (typeof IntersectionObserver !== "undefined" && rootEl.value) {
    observer = new IntersectionObserver(
      (entries) => {
        const entry = entries[0]
        if (!entry) return
        hiddenByScroll = !entry.isIntersecting
        if (hiddenByScroll) {
          if (timer !== null) {
            clearTimeout(timer)
            timer = null
          }
        } else if (timer === null) {
          scheduleNext()
        }
      },
      { threshold: 0.04 },
    )
    observer.observe(rootEl.value)
  }

  scheduleNext()
})

onBeforeUnmount(() => {
  destroyed = true
  clearTimers()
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
      :class="{
        'is-active': activeSlot === 'a',
        'is-initial': modeA === 'initial',
        'is-racking': modeA === 'rack-in',
        'is-leaving': modeA === 'rack-out',
      }"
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
      :class="{
        'is-active': activeSlot === 'b',
        'is-initial': modeB === 'initial',
        'is-racking': modeB === 'rack-in',
        'is-leaving': modeB === 'rack-out',
      }"
      :src="srcB"
      alt=""
      :width="width"
      :height="height"
      decoding="async"
    >
  </div>
</template>
