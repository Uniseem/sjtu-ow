<script setup lang="ts">
import { imageUrl } from "@sjtu-ow/shared/media"
import { HOME_KEY_ART, SECTION_BANNERS, type Section } from "@sjtu-ow/shared/pictures"
// An uploaded banner when the back office set one; otherwise the home page
// shows the heroes key art (325) and each section its own official hero
// banner (326).
withDefaults(defineProps<{ section: Section; imageId?: number | null; imageClass?: string }>(), { imageClass: "c-pagehead__img" })
</script>
<template>
  <img v-if="imageId" :class="imageClass" :src="imageUrl(imageId, section === 'home' ? 'fill-2400x1350' : 'fill-2400x640')" alt="" :width="2400" :height="section === 'home' ? 1350 : 640">
  <img v-else-if="section === 'home'" :class="imageClass" :src="HOME_KEY_ART.src" :srcset="HOME_KEY_ART.srcset" sizes="100vw" alt="" :width="HOME_KEY_ART.width" :height="HOME_KEY_ART.height" fetchpriority="high">
  <img v-else :class="imageClass" :src="SECTION_BANNERS[section]" alt="" width="2400" height="702">
</template>
