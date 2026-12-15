<script setup lang="ts">
import { computed } from "vue"
import { imageUrl } from "@sjtu-ow/shared/media"
import { HOME_HERO_VIDEOS, sectionCarousel, type Section } from "@sjtu-ow/shared/pictures"
import CHeroVideoCarousel from "./CHeroVideoCarousel.vue"
import CStageCarousel from "./CStageCarousel.vue"
// An uploaded banner when the back office set one; otherwise the home page
// rotates compressed official Overwatch masthead video chapters and each
// section rotates its 10 official 2400w hero banners.
const props = withDefaults(defineProps<{ section: Section; imageId?: number | null; imageClass?: string }>(), { imageClass: "c-pagehead__img" })
const slides = computed(() => (props.section === "home" ? [] : sectionCarousel(props.section)))
</script>
<template>
  <img v-if="imageId" :class="imageClass" :src="imageUrl(imageId, section === 'home' ? 'fill-2400x1350' : 'fill-2400x640')" alt="" :width="2400" :height="section === 'home' ? 1350 : 640" decoding="async">
  <CHeroVideoCarousel v-else-if="section === 'home'" :videos="HOME_HERO_VIDEOS" />
  <CStageCarousel v-else :slides="slides" />
</template>
