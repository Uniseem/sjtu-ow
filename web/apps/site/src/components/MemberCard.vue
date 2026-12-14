<script setup lang="ts">
import { computed } from "vue"
import { imageUrl } from "@sjtu-ow/shared/media"
import { heroAvatarPlaceholder } from "@sjtu-ow/shared/pictures"
import CPlay from "@sjtu-ow/ui/CPlay.vue"
import SLink from "./SLink.vue"
import { memberPlay, type MemberCard } from "../member-domain"

// A member in a group (design-next 325): the Overwatch site's hero card —
// square portrait in a light frame, the posts on yellow plates, the name plate.
const props = defineProps<{ member: MemberCard; titles: string[] }>()
const avatarSrc = computed(() => {
  const uploaded = props.member.avatar_image_id || props.member.default_avatar_image_id
  return uploaded ? imageUrl(uploaded, "fill-400x400") : heroAvatarPlaceholder(props.member.user_id)
})
</script>

<template>
  <li class="c-mcard c-mcard--poster">
    <div class="c-mcard__media" aria-hidden="true">
      <img class="c-mcard__img" :src="avatarSrc" alt="" loading="lazy" width="400" height="400">
    </div>
    <div v-if="titles.length" class="c-mcard__tags">
      <span v-for="(title, index) in titles.slice(0, 2)" :key="index" class="c-mcard__tag">{{ title }}</span>
      <span v-if="titles.length > 2" class="c-mcard__more">+{{ titles.length - 2 }}</span>
    </div>
    <div class="c-mcard__body">
      <SLink :to="'/members/' + member.user_id + '/'" class="c-mcard__name c-stretch">
        {{ member.nickname }}
      </SLink>
      <CPlay :profile="memberPlay(member)" />
    </div>
  </li>
</template>
