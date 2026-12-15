<script setup lang="ts">
import { computed, inject } from "vue"
import { useHead } from "@unhead/vue"
import type { GetApiTeamsOut } from "@sjtu-ow/api"
import { heroAvatarByName, heroAvatarPlaceholder, heroBanner, heroBannerSlug, heroBannerThumb, heroSlugByName, isHeroBanner } from "@sjtu-ow/shared/pictures"
import CPagehead from "@sjtu-ow/ui/CPagehead.vue"
import SLink from "../components/SLink.vue"
import { imageUrl } from "../media"

type PublicSquad = GetApiTeamsOut["teams"][number]
type PublicSquadMember = PublicSquad["roster"][number]

const SQUAD_ROLE_LABEL: Record<string, string> = {
  tank: "坦克",
  damage: "输出",
  support: "支援",
  flex: "全能",
  coach: "教练",
}

const ROLE_ORDER = ["tank", "damage", "support", "flex", "coach"] as const

const data = inject<{ teams?: PublicSquad[] }>("page-data")
const teams = computed(() => data?.teams ?? [])

const memberTotal = computed(() => teams.value.reduce((sum, squad) => sum + (squad.roster?.length ?? 0), 0))

useHead({ title: "战队 · SJTU-OW" })

function roleIcon(role: string): string | null {
  if (role === "tank" || role === "damage" || role === "support") return `c-roleicon--${role}`
  return role === "flex" ? "c-roleicon--open" : null
}

function roleLabel(role: string): string {
  return SQUAD_ROLE_LABEL[role] ?? ""
}

function squadAnchor(squad: PublicSquad): string {
  return squad.slug || `squad-${squad.id}`
}

// The squad's own banner: one of the official hero banners, fixed by its
// number so the page renders the same on the server and in the browser.
function squadBanner(squad: PublicSquad): string {
  return heroBanner(squad.id)
}

// Member portrait: custom/user uploaded avatar first, then first known hero,
// then site default avatar pool, then deterministic hero avatar placeholder.
function memberAvatarSrc(member: PublicSquadMember): string {
  if (member.avatar_image_id) return imageUrl(member.avatar_image_id, "fill-288x288")
  for (const h of member.heroes ?? []) {
    const found = heroAvatarByName(h)
    if (found) return found
  }
  if (member.default_avatar_image_id) return imageUrl(member.default_avatar_image_id, "fill-288x288")
  return heroAvatarPlaceholder(member.user_id ?? member.id)
}

// The card's artwork: the banner of the member's first known hero, else the
// same fixed pick the portrait placeholder uses.
function memberBanner(member: PublicSquadMember): string {
  for (const h of member.heroes ?? []) {
    const slug = heroSlugByName(h)
    if (slug && isHeroBanner(slug)) return heroBannerThumb(slug)
  }
  return heroBannerThumb(heroBannerSlug(member.user_id ?? member.id))
}

function memberHeroes(member: PublicSquadMember): { name: string; avatar: string | null }[] {
  return (member.heroes ?? []).slice(0, 3).map((name) => ({ name, avatar: heroAvatarByName(name) }))
}

function showRoleBadge(member: PublicSquadMember): boolean {
  const label = roleLabel(member.role)
  return Boolean(label) && member.name !== label && member.name !== `${label}位`
}

function roleCounts(squad: PublicSquad): { role: string; label: string; count: number }[] {
  const roster = squad.roster ?? []
  return ROLE_ORDER.map((role) => ({
    role,
    label: SQUAD_ROLE_LABEL[role],
    count: roster.filter((member) => member.role === role).length,
  })).filter((item) => item.count > 0)
}
</script>

<template>
  <main id="main" class="flex-1">
    <header class="c-pagehead c-pagehead--stage is-night">
      <CPagehead section="teams" />
      <div class="l-container">
        <h1>战队</h1>
      </div>
    </header>
    <div class="c-tm-arena">
      <div class="l-container c-tm-arena__inner">
        <p v-if="teams.length" class="c-tm-arena__lede">
          <span class="c-tm-arena__label">ROSTER</span>
          <span>{{ teams.length }} 支战队 · {{ memberTotal }} 名队员</span>
        </p>
        <div v-if="teams.length" class="c-tm-arena__list">
          <section
            v-for="squad in teams"
            :id="squadAnchor(squad)"
            :key="squad.id"
            class="c-tm-squad scroll-mt-24"
            :aria-labelledby="'squad-title-' + squad.id"
          >
            <div class="c-tm-squad__banner" aria-hidden="true">
              <img :src="squadBanner(squad)" alt="" loading="lazy" width="1200" height="330">
            </div>
            <header class="c-tm-squad__head">
              <div class="c-tm-squad__lead">
                <div class="c-tm-squad__id">
                  <h2 :id="'squad-title-' + squad.id" class="c-tm-squad__name">{{ squad.name }}</h2>
                  <span v-if="squad.badge" class="c-tm-squad__badge">{{ squad.badge }}</span>
                </div>
                <p v-if="squad.tagline" class="c-tm-squad__tagline">{{ squad.tagline }}</p>
                <ul v-if="squad.honors?.length" class="c-tm-squad__honors">
                  <li v-for="honor in squad.honors" :key="honor" class="c-tm-honor">
                    <svg class="c-tm-honor__star" viewBox="0 0 24 24" aria-hidden="true"><path d="M12 2.6l2.9 6.1 6.6.9-4.8 4.6 1.2 6.6L12 17.6 6.1 20.8l1.2-6.6L2.5 9.6l6.6-.9z" /></svg>
                    <span>{{ honor }}</span>
                  </li>
                </ul>
              </div>
              <ul v-if="roleCounts(squad).length" class="c-tm-squad__comp">
                <li v-for="item in roleCounts(squad)" :key="item.role" class="c-tm-comp" :class="`c-comp--${item.role}`">
                  <span v-if="roleIcon(item.role)" :class="['c-roleicon', roleIcon(item.role)]" aria-hidden="true"></span>
                  <span class="c-tm-comp__count">{{ item.count }}</span>
                  <span class="c-tm-comp__label">{{ item.label }}</span>
                </li>
              </ul>
            </header>
            <ul v-if="squad.roster?.length" class="c-tm-squad__roster">
              <li
                v-for="member in squad.roster"
                :key="member.id"
                class="c-tm-card"
                :class="[`c-pcard--${member.role || 'none'}`, { 'c-pcard--captain': member.captain }]"
              >
                <div class="c-tm-card__art" aria-hidden="true">
                  <img :src="memberBanner(member)" alt="" loading="lazy" width="400" height="110">
                </div>
                <span v-if="member.captain" class="c-tm-card__captain">队长</span>
                <div class="c-tm-card__portrait">
                  <div class="c-tm-card__frame">
                    <img class="c-tm-card__face" :src="memberAvatarSrc(member)" alt="" loading="lazy" width="256" height="256">
                  </div>
                </div>
                <div class="c-tm-card__plate">
                  <SLink v-if="member.user_id" :to="'/members/' + member.user_id + '/'" class="c-tm-card__name c-stretch">{{ member.name }}</SLink>
                  <p v-else class="c-tm-card__name" :title="member.name">{{ member.name }}</p>
                  <p v-if="showRoleBadge(member) || member.game_id" class="c-tm-card__meta">
                    <span v-if="showRoleBadge(member)" class="c-tm-card__role">
                      <span v-if="roleIcon(member.role)" :class="['c-roleicon', roleIcon(member.role)]" aria-hidden="true"></span>
                      <span>{{ roleLabel(member.role) }}</span>
                    </span>
                    <span v-if="member.game_id" class="c-tm-card__id">{{ member.game_id }}</span>
                  </p>
                  <ul v-if="memberHeroes(member).length" class="c-tm-card__heroes">
                    <li v-for="hero in memberHeroes(member)" :key="hero.name" class="c-tm-pick">
                      <img v-if="hero.avatar" class="c-tm-pick__face" :src="hero.avatar" alt="" loading="lazy" width="64" height="64">
                      <span class="c-tm-pick__name">{{ hero.name }}</span>
                    </li>
                  </ul>
                </div>
              </li>
            </ul>
            <p v-else class="c-tm-squad__empty">这支战队暂时没有队员。</p>
          </section>
        </div>
        <p v-else class="c-tm-arena__empty">还没有公开展示的战队。</p>
      </div>
    </div>
  </main>
</template>
