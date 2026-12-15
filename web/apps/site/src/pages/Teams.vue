<script setup lang="ts">
import { computed, inject } from "vue"
import { useHead } from "@unhead/vue"
import type { GetApiTeamsOut } from "@sjtu-ow/api"
import { heroBanner } from "@sjtu-ow/shared/pictures"
import CPagehead from "@sjtu-ow/ui/CPagehead.vue"
import SquadCard from "../components/SquadCard.vue"

type PublicSquad = GetApiTeamsOut["teams"][number]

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

function squadAnchor(squad: PublicSquad): string {
  return squad.slug || `squad-${squad.id}`
}

// The squad's own banner: one of the official hero banners, fixed by its
// number so the page renders the same on the server and in the browser.
function squadBanner(squad: PublicSquad): string {
  return heroBanner(squad.id)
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
                <li v-for="item in roleCounts(squad)" :key="item.role" class="c-tm-comp" :class="`c-tm-comp--${item.role}`">
                  <span v-if="roleIcon(item.role)" :class="['c-roleicon', roleIcon(item.role)]" aria-hidden="true"></span>
                  <span class="c-tm-comp__count">{{ item.count }}</span>
                  <span class="c-tm-comp__label">{{ item.label }}</span>
                </li>
              </ul>
            </header>
            <ul v-if="squad.roster?.length" class="c-tm-squad__roster">
              <li v-for="member in squad.roster" :key="member.id">
                <SquadCard :member="member" />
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
