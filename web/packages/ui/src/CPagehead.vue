<script setup lang="ts">
import { imageUrl } from "@sjtu-ow/shared/media"
import { HOME_KEY_ART, type Section } from "@sjtu-ow/shared/pictures"
// 325: an uploaded banner when the back office set one; otherwise the home
// page shows the heroes key art and the section heads stay a plain night stage.
withDefaults(defineProps<{ section: Section; imageId?: number | null; imageClass?: string }>(), { imageClass: "c-pagehead__img" })
</script>
<template>
  <img v-if="imageId" :class="imageClass" :src="imageUrl(imageId, section === 'home' ? 'fill-2400x1350' : 'fill-2400x640')" alt="" :width="2400" :height="section === 'home' ? 1350 : 640">
  <img v-else-if="section === 'home'" :class="imageClass" :src="HOME_KEY_ART.src" :srcset="HOME_KEY_ART.srcset" sizes="100vw" alt="" :width="HOME_KEY_ART.width" :height="HOME_KEY_ART.height" fetchpriority="high">
</template>
