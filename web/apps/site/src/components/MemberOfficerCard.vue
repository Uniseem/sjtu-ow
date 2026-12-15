<script setup lang="ts">
import { computed } from "vue"
import { imageUrl } from "@sjtu-ow/shared/media"
import { heroAvatarPlaceholder } from "@sjtu-ow/shared/pictures"
import SLink from "./SLink.vue"
import { memberPlay, type MemberCard } from "../member-domain"

// 347: the management group's card: a plain plate on the light stage with the
// post over the name. Deliberately not the team's hero-banner name card.
const props = defineProps<{ member: MemberCard; titles: string[] }>()

const face = computed(() => {
  const uploaded = props.member.avatar_image_id || props.member.default_avatar_image_id
  return uploaded ? imageUrl(uploaded, "fill-288x288") : heroAvatarPlaceholder(props.member.user_id)
})
const play = computed(() => memberPlay(props.member))
</script>

<template>
  <li class="c-officer" data-member>
    <img class="c-officer__face" :src="face" alt="" width="288" height="288" loading="lazy">
    <div class="c-officer__body">
      <p v-if="titles.length" class="c-officer__post" :title="titles.join('、')">{{ titles[0] }}<span v-if="titles.length > 1" class="c-officer__more">+{{ titles.length - 1 }}</span></p>
      <SLink :to="'/members/' + member.user_id + '/'" class="c-officer__name c-stretch">{{ member.nickname }}</SLink>
      <p v-if="member.motto" class="c-officer__motto">{{ member.motto }}</p>
      <ul v-if="play.roles.length" class="c-officer__roles">
        <li v-for="role in play.roles" :key="role.code" class="c-officer__role" :title="role.label">
          <span :class="['c-roleicon', `c-roleicon--${role.code}`]" aria-hidden="true"></span><span class="sr-only">{{ role.label }}</span>
        </li>
      </ul>
    </div>
  </li>
</template>
