<script setup lang="ts">
import { HERO_BANNERS, heroBanner, heroBannerName, heroBannerThumb } from "@sjtu-ow/shared/pictures"
import CRankEmblem from "@sjtu-ow/ui/CRankEmblem.vue"

export type PreviewRoleSlot = {
  code: "tank" | "damage" | "support"
  label: string
  main?: boolean
  rankLabel?: string
}

// The name card background (design-next 328): a live preview of the
// member's own card, then the official hero banners as one radio group; the
// first choice leaves it to the member number, as before.
defineProps<{
  value: string
  userId: number
  nickname: string
  avatarSrc: string
  slots?: PreviewRoleSlot[]
  disabled?: boolean
}>()
const emit = defineEmits<{ choose: [slug: string] }>()
function pick(event: Event): void {
  const input = event.target
  if (input instanceof HTMLInputElement && input.checked) emit("choose", input.value)
}
</script>

<template>
  <div class="c-namepick">
    <div class="c-namecard c-namecard--group c-namepick__preview" aria-hidden="true">
      <img class="c-namecard__art" :src="heroBanner(userId, value)" alt="" width="1200" height="351">
      <span class="c-namecard__icon"><img :src="avatarSrc" alt="" width="288" height="288"></span>
      <div class="c-namecard__id">
        <p class="c-namecard__name">{{ nickname }}</p>
        <ul v-if="slots?.length" class="c-namecard__roles">
          <li v-for="slot in slots" :key="slot.code" :class="['c-namecard__role', { 'is-main': slot.main }]" :title="slot.label">
            <span :class="['c-roleicon', `c-roleicon--${slot.code}`]" aria-hidden="true"></span>
            <CRankEmblem v-if="slot.rankLabel" :label="slot.rankLabel" />
          </li>
        </ul>
      </div>
    </div>
    <fieldset class="c-namepick__grid" :disabled="disabled">
      <legend class="sr-only">名片背景</legend>
      <label class="c-namepick__item">
        <input type="radio" name="namecard" value="" :checked="!value" @change="pick">
        <span class="c-namepick__auto">自动分配</span>
      </label>
      <label v-for="slug in HERO_BANNERS" :key="slug" class="c-namepick__item" :title="heroBannerName(slug)">
        <input type="radio" name="namecard" :value="slug" :checked="value === slug" @change="pick">
        <img :src="heroBannerThumb(slug)" alt="" width="400" height="117" loading="lazy">
        <span class="c-namepick__name">{{ heroBannerName(slug) }}</span>
      </label>
    </fieldset>
  </div>
</template>
