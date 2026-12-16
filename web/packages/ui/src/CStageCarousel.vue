<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue"

// Smooth single-curve rack-focus depth-of-field stage carousel (370):
// - SSR renders Slide 1 crisp for zero-delay LCP & crawlers.
// - Decouples fade, optical focus pull (blur -> 0px) and camera pan/scale into
//   pure 2-endpoint (from -> to) monotonic curves with zero intermediate stops
//   and zero mid-animation `filter: none` GPU surface teardowns.
// - Pre-stages & decodes the next 2400w banner directly on the hidden standby
//   DOM <img> element during idle dwell time, then triggers the transition on a
//   clean requestAnimationFrame boundary.
const props = withDefaults(
  defineProps<{ slides: string[]; width?: number; height?: number; intervalMs?: number }>(),
  { width: 2400, height: 702, intervalMs: 5200 },
)

const rootEl = ref<HTMLElement | null>(null)
const imgA = ref<HTMLImageElement | null>(null)
const imgB = ref<HTMLImageElement | null>(null)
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
let rafId: number | null = null
let observer: IntersectionObserver | null = null
let hiddenByTab = false
let hiddenByScroll = false
let advancing = false
let destroyed = false

watch(
  () => props.slides,
  (next) => {
    clearTimers()
    advancing = false
    currentIndex = 0
    activeSlot.value = "a"
    modeA.value = hydrated.value ? "initial" : "idle"
    modeB.value = "idle"
    srcA.value = next[0] ?? ""
    srcB.value = next[1] ?? next[0] ?? ""
    if (hydrated.value) scheduleNext()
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
  if (rafId !== null && typeof cancelAnimationFrame === "function") {
    cancelAnimationFrame(rafId)
    rafId = null
  }
}

function getSlotImg(slot: "a" | "b"): HTMLImageElement | null {
  return slot === "a" ? imgA.value : imgB.value
}

function prestageStandby(activeIdx: number): void {
  if (destroyed || !hasTwo.value) return
  const upcomingSrc = props.slides[(activeIdx + 1) % props.slides.length]
  if (!upcomingSrc) return
  if (activeSlot.value === "a" && modeB.value === "idle") {
    srcB.value = upcomingSrc
  } else if (activeSlot.value === "b" && modeA.value === "idle") {
    srcA.value = upcomingSrc
  }
}

async function ensureDomImageDecoded(slot: "a" | "b", url: string): Promise<void> {
  if (slot === "a") srcA.value = url
  else srcB.value = url
  await nextTick()
  const el = getSlotImg(slot)
  if (el && typeof el.decode === "function") {
    try {
      await el.decode()
      return
    } catch {
      // Fall back to detached Image load below if element decode rejected before network finished.
    }
  }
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
  const afterEl = getSlotImg(slot)
  if (afterEl && typeof afterEl.decode === "function") {
    await afterEl.decode().catch(() => {})
  }
}

function scheduleNext(): void {
  if (timer !== null) clearTimeout(timer)
  if (destroyed || !hasTwo.value || hiddenByTab || hiddenByScroll) return
  timer = setTimeout(() => {
    timer = null
    void advance()
  }, props.intervalMs)
}

async function advance(): Promise<void> {
  if (destroyed || advancing || !hasTwo.value || hiddenByTab || hiddenByScroll) return
  const nextIndex = (currentIndex + 1) % props.slides.length
  const nextSrc = props.slides[nextIndex]
  if (!nextSrc) return
  advancing = true
  const prevSlot = activeSlot.value
  const nextSlot: "a" | "b" = prevSlot === "a" ? "b" : "a"

  await ensureDomImageDecoded(nextSlot, nextSrc)
  if (destroyed || hiddenByTab || hiddenByScroll) {
    advancing = false
    return
  }

  const commitFrame = () => {
    rafId = null
    if (destroyed) return
    currentIndex = nextIndex
    activeSlot.value = nextSlot
    if (nextSlot === "b") {
      modeB.value = "rack-in"
      modeA.value = "rack-out"
    } else {
      modeA.value = "rack-in"
      modeB.value = "rack-out"
    }
    if (leaveTimer !== null) clearTimeout(leaveTimer)
    // Wait until both the 1.65s focus pull and 1.85s outgoing hold have completely
    // finished before resetting the outgoing slot & pre-staging the following slide.
    leaveTimer = setTimeout(() => {
      leaveTimer = null
      if (destroyed) return
      if (activeSlot.value === nextSlot) {
        if (prevSlot === "a") modeA.value = "idle"
        else modeB.value = "idle"
        prestageStandby(currentIndex)
      }
      advancing = false
    }, 2100)
    scheduleNext()
  }

  if (typeof requestAnimationFrame === "function") {
    rafId = requestAnimationFrame(commitFrame)
  } else {
    commitFrame()
  }
}

function onVisibilityChange(): void {
  hiddenByTab = document.visibilityState === "hidden"
  if (hiddenByTab) {
    if (timer !== null) {
      clearTimeout(timer)
      timer = null
    }
  } else if (timer === null && !advancing) {
    scheduleNext()
  }
}

onMounted(() => {
  const reduced = Boolean(window.matchMedia?.("(prefers-reduced-motion: reduce)").matches)
  if (reduced) return

  hydrated.value = true
  modeA.value = "initial"

  if (!hasTwo.value) return
  prestageStandby(0)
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
        } else if (timer === null && !advancing) {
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
      ref="imgA"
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
      ref="imgB"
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
