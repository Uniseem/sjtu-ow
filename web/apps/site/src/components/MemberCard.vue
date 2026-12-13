<script setup lang="ts">
import { computed, onMounted, ref, watch } from "vue"
import { hue } from "@sjtu-ow/shared/initial"
import { imageUrl } from "@sjtu-ow/shared/media"
import { heroAvatarPlaceholder } from "@sjtu-ow/shared/pictures"
import CPlay from "@sjtu-ow/ui/CPlay.vue"
import SLink from "./SLink.vue"
import { applyImageTone, toneAttr } from "../card-tone"
import { memberPlay, type MemberCard } from "../member-domain"

const props = defineProps<{ member: MemberCard; titles: string[] }>()
const avatarSrc = computed(() => {
  const uploaded = props.member.avatar_image_id || props.member.default_avatar_image_id
  return uploaded ? imageUrl(uploaded, "fill-400x400") : heroAvatarPlaceholder(props.member.user_id)
})
const toneKey = computed(() => toneAttr("mp", props.member.user_id))
const imgRef = ref<HTMLImageElement | null>(null)

function syncTone(): void {
  applyImageTone(imgRef.value, toneKey.value, "all")
}

onMounted(syncTone)
watch([avatarSrc, toneKey], syncTone, { flush: "post" })
</script>

<template>
  <li :class="['c-mcard', 'c-mcard--poster', `c-tone-hue-${hue(member.user_id)}`]" :data-tone="toneKey">
    <div class="c-mcard__media" aria-hidden="true">
      <img
        ref="imgRef"
        class="c-mcard__img"
        :src="avatarSrc"
        alt=""
        loading="lazy"
      >
    </div>
    <div class="c-mcard__wash" aria-hidden="true"></div>
    <span class="c-mcard__no font-numeric">#{{ String(member.number).padStart(3, "0") }}</span>
    <div class="c-mcard__body">
      <div v-if="titles.length" class="c-mcard__tags">
        <span v-for="(title, index) in titles.slice(0, 3)" :key="index" class="c-mcard__tag">{{ title }}</span>
        <span v-if="titles.length > 3" class="c-mcard__more">+{{ titles.length - 3 }}</span>
      </div>
      <SLink :to="'/members/' + member.user_id + '/'" class="c-mcard__name c-stretch">
        {{ member.nickname }}
      </SLink>
      <CPlay :profile="memberPlay(member)" />
      <p v-if="member.motto" class="c-mcard__motto" :title="member.motto">“{{ member.motto }}”</p>
    </div>
  </li>
</template>
