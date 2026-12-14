<script setup lang="ts">
import { computed } from "vue"
import { imageUrl } from "@sjtu-ow/shared/media"
import { heroAvatarPlaceholder } from "@sjtu-ow/shared/pictures"
import CPlay from "@sjtu-ow/ui/CPlay.vue"
import SLink from "./SLink.vue"
import { memberPlay, memberTags, type MemberCard } from "../member-domain"

// A member in the full list: the same hero card as the groups, a size smaller.
const props = defineProps<{ member: MemberCard }>()
const avatarSrc = computed(() => {
  const uploaded = props.member.avatar_image_id || props.member.default_avatar_image_id
  return uploaded ? imageUrl(uploaded, "fill-400x400") : heroAvatarPlaceholder(props.member.user_id)
})
const tags = computed(() => memberTags(props.member))
</script>

<template>
  <li class="c-mcard c-mcard--wide" data-member>
    <div class="c-mcard__media" aria-hidden="true">
      <img class="c-mcard__img" :src="avatarSrc" alt="" loading="lazy" width="400" height="400">
    </div>
    <div v-if="tags.length" class="c-mcard__tags">
      <span v-for="(tag, index) in tags.slice(0, 2)" :key="index" class="c-mcard__tag">{{ tag }}</span>
      <span v-if="tags.length > 2" class="c-mcard__more">+{{ tags.length - 2 }}</span>
    </div>
    <div class="c-mcard__body">
      <SLink :to="'/members/' + member.user_id + '/'" class="c-mcard__name c-stretch">
        {{ member.nickname }}
      </SLink>
      <CPlay :profile="memberPlay(member)" />
    </div>
  </li>
</template>
