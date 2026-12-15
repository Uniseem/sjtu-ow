<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from "vue"
import CIcon from "@sjtu-ow/ui/CIcon.vue"
import { BACK_TO_TOP_THRESHOLD, scrollWindowToTop, shouldShowBackToTop } from "../back-to-top"

const props = withDefaults(
  defineProps<{
    threshold?: number
  }>(),
  {
    threshold: BACK_TO_TOP_THRESHOLD,
  },
)

const visible = ref(false)
let cleanup: (() => void) | null = null

function scrollToTop(): void {
  scrollWindowToTop()
}

onMounted(() => {
  let raf = 0
  const sync = () => {
    raf = 0
    const next = shouldShowBackToTop(window.scrollY, props.threshold)
    if (next !== visible.value) visible.value = next
  }
  const onScroll = () => {
    if (!raf) raf = window.requestAnimationFrame(sync)
  }
  sync()
  window.addEventListener("scroll", onScroll, { passive: true })
  cleanup = () => {
    window.removeEventListener("scroll", onScroll)
    if (raf) window.cancelAnimationFrame(raf)
  }
})

onBeforeUnmount(() => {
  cleanup?.()
  cleanup = null
})
</script>

<template>
  <button
    type="button"
    class="c-backtop"
    :class="{ 'is-visible': visible }"
    :tabindex="visible ? 0 : -1"
    :aria-hidden="!visible || undefined"
    aria-label="回到顶部"
    title="回到顶部"
    data-back-to-top
    @click="scrollToTop"
  >
    <CIcon name="arrow-up" />
    <span class="c-backtop__label">回到顶部</span>
  </button>
</template>
