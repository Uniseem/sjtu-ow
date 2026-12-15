<script setup lang="ts">
import { computed } from "vue"
import { imageUrl } from "@sjtu-ow/shared/media"
import { HOME_KEY_ART, sectionCarousel, type Section } from "@sjtu-ow/shared/pictures"
import CStageCarousel from "./CStageCarousel.vue"
// An uploaded banner when the back office set one; otherwise the home page
// shows the heroes key art and each section a carousel of its official hero
// banners.
const props = withDefaults(defineProps<{ section: Section; imageId?: number | null; imageClass?: string }>(), { imageClass: "c-pagehead__img" })
const slides = computed(() => (props.section === "home" ? [] : sectionCarousel(props.section)))
</script>
<template>
  <img v-if="imageId" :class="imageClass" :src="imageUrl(imageId, section === 'home' ? 'fill-2400x1350' : 'fill-2400x640')" alt="" :width="2400" :height="section === 'home' ? 1350 : 640">
  <img v-else-if="section === 'home'" :class="imageClass" :src="HOME_KEY_ART.src" :srcset="HOME_KEY_ART.srcset" sizes="100vw" alt="" :width="HOME_KEY_ART.width" :height="HOME_KEY_ART.height" fetchpriority="high">
  <CStageCarousel v-else :slides="slides" />
</template>
