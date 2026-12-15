<script setup lang="ts">
import { computed } from "vue"
import { heroAvatarByName, heroAvatarPlaceholder, heroBannerSlug, heroBannerThumb, heroSlugByName, isHeroBanner } from "@sjtu-ow/shared/pictures"
import SLink from "./SLink.vue"
import { imageUrl } from "../media"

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

// The role's own colour on the card: frame, icon and label.
const roleClass = computed(() => `c-tm-card--${props.member.role || "none"}`)

const roleIcon = computed(() => {
  const role = props.member.role
  if (role === "tank" || role === "damage" || role === "support") return `c-roleicon--${role}`
  return role === "flex" ? "c-roleicon--open" : null
})

// The name is the link when the row belongs to a real member; a label that
// only repeats the role is not worth showing twice.
const showRole = computed(() => {
  const label = roleLabel.value
  return Boolean(label) && props.member.name !== label && props.member.name !== `${label}位`
})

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
      <img :src="banner" alt="" loading="lazy" width="400" height="110">
    </div>
    <span v-if="member.captain" class="c-tm-card__captain">队长</span>
    <div class="c-tm-card__portrait">
      <div class="c-tm-card__frame">
        <img class="c-tm-card__face" :src="face" alt="" loading="lazy" width="256" height="256">
      </div>
    </div>
    <div class="c-tm-card__plate">
      <SLink v-if="member.user_id" :to="'/members/' + member.user_id + '/'" class="c-tm-card__name c-stretch">{{ member.name }}</SLink>
      <p v-else class="c-tm-card__name" :title="member.name">{{ member.name }}</p>
      <p v-if="showRole || member.game_id" class="c-tm-card__meta">
        <span v-if="showRole" class="c-tm-card__role">
          <span v-if="roleIcon" :class="['c-roleicon', roleIcon]" aria-hidden="true"></span>
          <span>{{ roleLabel }}</span>
        </span>
        <span v-if="member.game_id" class="c-tm-card__id">{{ member.game_id }}</span>
      </p>
      <ul v-if="heroes.length" class="c-tm-card__heroes">
        <li v-for="hero in heroes" :key="hero.name" class="c-tm-pick">
          <img v-if="hero.avatar" class="c-tm-pick__face" :src="hero.avatar" alt="" loading="lazy" width="64" height="64">
          <span class="c-tm-pick__name">{{ hero.name }}</span>
        </li>
      </ul>
    </div>
  </div>
</template>
