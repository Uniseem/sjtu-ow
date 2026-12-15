<script setup lang="ts">
import { computed } from "vue"
import { imageUrl } from "@sjtu-ow/shared/media"
import { heroAvatarPlaceholder } from "@sjtu-ow/shared/pictures"
import CRankEmblem from "@sjtu-ow/ui/CRankEmblem.vue"
import SLink from "./SLink.vue"
import { memberPlay, type MemberCard } from "../member-domain"

// 347: a member on the wall is an identity, not a team role: the face, the
// name and the positions they play. No banner, no title, no group.
const props = defineProps<{ member: MemberCard }>()
type RoleCode = "tank" | "damage" | "support"
const ROLE_LABEL: Record<RoleCode, string> = { tank: "坦克", damage: "输出", support: "支援" }

const face = computed(() => {
  const uploaded = props.member.avatar_image_id || props.member.default_avatar_image_id
  return uploaded ? imageUrl(uploaded, "fill-288x288") : heroAvatarPlaceholder(props.member.user_id)
})

const play = computed(() => memberPlay(props.member))
const slots = computed(() => {
  const chosen = play.value.roles.map((role) => role.code as RoleCode)
  const codes = chosen.length ? chosen : (["tank", "damage", "support"] as RoleCode[]).filter((code) => rankOf(code))
  return codes.map((code) => ({ code, label: ROLE_LABEL[code], rank: rankOf(code) }))
})
function rankOf(code: RoleCode) {
  const slot = props.member.ranks?.[code]
  return slot?.label && slot.label !== "未定级" ? slot : null
}
</script>

<template>
  <li class="c-member" data-member>
    <SLink :to="'/members/' + member.user_id + '/'" class="c-member__link c-stretch">
      <img class="c-member__face" :src="face" alt="" width="288" height="288" loading="lazy">
      <span class="c-member__name">{{ member.nickname }}</span>
    </SLink>
    <ul v-if="play.is_flex || slots.length" class="c-member__roles">
      <li v-if="play.is_flex" class="c-member__role" title="全能"><span class="c-roleicon c-roleicon--open" aria-hidden="true"></span><span class="sr-only">全能</span></li>
      <li v-for="slot in slots" :key="slot.code" class="c-member__role" :title="slot.label">
        <span :class="['c-roleicon', `c-roleicon--${slot.code}`]" aria-hidden="true"></span><span class="sr-only">{{ slot.label }}</span>
        <CRankEmblem v-if="slot.rank" :label="slot.rank.label" :stale="slot.rank.is_expired" />
      </li>
    </ul>
  </li>
</template>
