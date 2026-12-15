<script setup lang="ts">
import { computed } from "vue"
import { imageUrl } from "@sjtu-ow/shared/media"
import { heroAvatarPlaceholder, heroBanner } from "@sjtu-ow/shared/pictures"
import CRankEmblem from "@sjtu-ow/ui/CRankEmblem.vue"
import SLink from "./SLink.vue"
import { memberPlay, memberTags, type MemberCard } from "../member-domain"

// A member as the game's name card (design-next 326): an official hero
// banner behind, the framed icon, the title over the name, then each
// position with its official rank emblem.
const props = withDefaults(defineProps<{ member: MemberCard; titles?: string[]; size?: "group" | "list"; plain?: boolean }>(), { size: "list" })
type RoleCode = "tank" | "damage" | "support"
const ROLE_LABEL: Record<RoleCode, string> = { tank: "坦克", damage: "输出", support: "支援" }

const avatarSrc = computed(() => {
  const uploaded = props.member.avatar_image_id || props.member.default_avatar_image_id
  return uploaded ? imageUrl(uploaded, "fill-288x288") : heroAvatarPlaceholder(props.member.user_id)
})
// 347: on the wall a member is an identity, so the plain card carries no
// post at all; the management group's cards show the post they hold.
const allTitles = computed(() => (props.plain ? [] : props.titles?.length ? props.titles : memberTags(props.member)))
const play = computed(() => memberPlay(props.member))
const slots = computed(() => {
  const chosen = play.value.roles.map((role) => role.code as RoleCode)
  const codes = chosen.length ? chosen : (["tank", "damage", "support"] as RoleCode[]).filter((code) => rankOf(code))
  return codes.map((code) => ({ code, label: ROLE_LABEL[code], main: play.value.roles.some((role) => role.code === code && role.main), rank: rankOf(code) }))
})
function rankOf(code: RoleCode) {
  const slot = props.member.ranks?.[code]
  return slot?.label && slot.label !== "未定级" ? slot : null
}
</script>

<template>
  <li :class="['c-namecard', `c-namecard--${size}`]" data-member>
    <img class="c-namecard__art" :src="heroBanner(member.user_id, member.namecard)" alt="" width="1200" height="351" loading="lazy">
    <span class="c-namecard__icon"><img :src="avatarSrc" alt="" width="288" height="288" loading="lazy"></span>
    <div class="c-namecard__id">
      <p v-if="allTitles.length" class="c-namecard__title" :title="allTitles.join('、')">{{ allTitles[0] }}<span v-if="allTitles.length > 1" class="c-namecard__more">+{{ allTitles.length - 1 }}</span></p>
      <SLink :to="'/members/' + member.user_id + '/'" class="c-namecard__name c-stretch">{{ member.nickname }}</SLink>
      <ul v-if="slots.length" class="c-namecard__roles">
        <li v-if="play.is_flex" class="c-namecard__role" title="全能"><span class="c-roleicon c-roleicon--open" aria-hidden="true"></span><span class="sr-only">全能</span></li>
        <li v-for="slot in slots" :key="slot.code" :class="['c-namecard__role', { 'is-main': slot.main }]" :title="slot.label">
          <span :class="['c-roleicon', `c-roleicon--${slot.code}`]" aria-hidden="true"></span><span class="sr-only">{{ slot.label }}</span>
          <CRankEmblem v-if="slot.rank" :label="slot.rank.label" :stale="slot.rank.is_expired" />
        </li>
      </ul>
    </div>
  </li>
</template>
