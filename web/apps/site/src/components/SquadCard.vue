<script setup lang="ts">
import { computed } from "vue"
import { heroAvatarByName, heroAvatarPlaceholder, heroBannerSlug, heroBannerThumb, heroSlugByName, isHeroBanner } from "@sjtu-ow/shared/pictures"
import CRankEmblem from "@sjtu-ow/ui/CRankEmblem.vue"
import SLink from "./SLink.vue"
import { imageUrl } from "../media"
import {
  resolveSquadDeclaration,
  resolveSquadIdentity,
  resolveSquadRankSlots,
  type SquadRanksInput,
} from "../squad-card"

// One roster row of /api/teams or /api/page/home. Kept structural so both
// pages can hand their own member object over.
export type SquadMember = {
  id: number
  user_id: number | null
  name: string
  game_id: string
  role: string
  captain: boolean
  heroes: string[]
  avatar_image_id: number | null
  default_avatar_image_id: number | null
  note?: string
  motto?: string
  quote?: string
  ranks?: SquadRanksInput
}

const props = defineProps<{ member: SquadMember }>()

const ROLE_LABEL: Record<string, string> = {
  tank: "坦克",
  damage: "输出",
  support: "支援",
  flex: "全能",
  coach: "教练",
}

const roleLabel = computed(() => ROLE_LABEL[props.member.role] ?? "")

// The role's own colour on the card: frame, accent tick and corner label.
const roleClass = computed(() => `c-tm-card--${props.member.role || "none"}`)

const identity = computed(() => resolveSquadIdentity(props.member))
const declaration = computed(() => resolveSquadDeclaration(props.member))
const rankSlots = computed(() => resolveSquadRankSlots(props.member.ranks))

// Portrait: custom/user uploaded avatar first, then first known hero, then
// the site default avatar pool, then a deterministic hero placeholder.
const face = computed(() => {
  const member = props.member
  if (member.avatar_image_id) return imageUrl(member.avatar_image_id, "fill-288x288")
  for (const hero of member.heroes ?? []) {
    const found = heroAvatarByName(hero)
    if (found) return found
  }
  if (member.default_avatar_image_id) return imageUrl(member.default_avatar_image_id, "fill-288x288")
  return heroAvatarPlaceholder(member.user_id ?? member.id)
})

// The card's artwork: the banner of the member's first known hero, else the
// same fixed pick the portrait placeholder uses.
const banner = computed(() => {
  const member = props.member
  for (const hero of member.heroes ?? []) {
    const slug = heroSlugByName(hero)
    if (slug && isHeroBanner(slug)) return heroBannerThumb(slug)
  }
  return heroBannerThumb(heroBannerSlug(member.user_id ?? member.id))
})

const heroes = computed(() => (props.member.heroes ?? []).slice(0, 3).map((name) => ({ name, avatar: heroAvatarByName(name) })))
</script>

<template>
  <div class="c-tm-card" :class="[roleClass, { 'c-tm-card--captain': member.captain }]">
    <div class="c-tm-card__art" aria-hidden="true">
      <img :src="banner" alt="" loading="lazy" decoding="async" width="400" height="110">
    </div>
    <span v-if="member.captain" class="c-tm-card__badge c-tm-card__badge--captain">队长</span>
    <span v-if="roleLabel" class="c-tm-card__badge c-tm-card__badge--role">{{ roleLabel }}</span>
    <div class="c-tm-card__head">
      <div class="c-tm-card__portrait">
        <div class="c-tm-card__frame">
          <img class="c-tm-card__face" :src="face" alt="" loading="lazy" decoding="async" width="256" height="256">
        </div>
      </div>
      <div class="c-tm-card__identity">
        <SLink v-if="member.user_id" :to="'/members/' + member.user_id + '/'" class="c-tm-card__name c-stretch">
          <span>{{ identity.primary }}</span><span v-if="identity.tag" class="c-tm-card__tag">{{ identity.tag }}</span>
        </SLink>
        <p v-else class="c-tm-card__name" :title="identity.primary + identity.tag">
          <span>{{ identity.primary }}</span><span v-if="identity.tag" class="c-tm-card__tag">{{ identity.tag }}</span>
        </p>
        <p v-if="identity.secondary" class="c-tm-card__id">{{ identity.secondary }}</p>
      </div>
      <ul class="c-tm-card__ranks" aria-label="位置段位">
        <li
          v-for="slot in rankSlots"
          :key="slot.code"
          class="c-tm-rank"
          :class="[`c-tm-rank--${slot.code}`, { 'is-unranked': !slot.filled, 'is-stale': slot.stale }]"
          :title="slot.title"
        >
          <span :class="['c-roleicon', `c-roleicon--${slot.code}`]" aria-hidden="true"></span>
          <span class="sr-only">{{ slot.filled ? `${slot.roleLabel}：` : slot.title }}</span>
          <CRankEmblem v-if="slot.filled" :label="slot.rankLabel" :stale="slot.stale" />
          <span v-else class="c-tm-rank__unknown" aria-hidden="true">
            <svg class="c-tm-rank__crest" viewBox="0 0 24 24" fill="none">
              <path
                d="M12 2.25L20 6.5V14.25L12 21.75L4 14.25V6.5L12 2.25Z"
                fill="rgb(15 23 42 / 0.48)"
                stroke="currentColor"
                stroke-width="1.65"
                stroke-dasharray="2.7 2.1"
                stroke-linejoin="round"
              />
            </svg>
            <span class="c-tm-rank__q">?</span>
          </span>
        </li>
      </ul>
    </div>
    <div class="c-tm-card__motto-zone">
      <p class="c-tm-card__motto" :class="{ 'is-quote': !declaration.isPersonal }">{{ declaration.text }}</p>
    </div>
    <ul v-if="heroes.length" class="c-tm-card__heroes">
      <li v-for="hero in heroes" :key="hero.name" class="c-tm-pick">
        <img v-if="hero.avatar" class="c-tm-pick__face" :src="hero.avatar" alt="" loading="lazy" width="64" height="64">
        <span class="c-tm-pick__name">{{ hero.name }}</span>
      </li>
    </ul>
  </div>
</template>
