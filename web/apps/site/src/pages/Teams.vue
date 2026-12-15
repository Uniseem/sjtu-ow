<script setup lang="ts">
import { computed, inject, ref, watch } from "vue"
import { useRoute } from "vue-router"
import type { GetApiTeamsOut } from "@sjtu-ow/api"
import { heroBanner } from "@sjtu-ow/shared/pictures"
import CPagehead from "@sjtu-ow/ui/CPagehead.vue"
import SquadCard, { type SquadMember } from "../components/SquadCard.vue"
import { usePageMeta } from "../meta"

type PublicSquad = GetApiTeamsOut["teams"][number] & { kind?: string }
type GroupFilter = "all" | "team" | "coach"

const SQUAD_ROLE_LABEL: Record<string, string> = {
  tank: "坦克",
  damage: "输出",
  support: "支援",
  flex: "全能",
  coach: "教练",
}

const PLAYER_ROLE_ORDER = ["tank", "damage", "support", "flex"] as const
const ALL_ROLE_ORDER = ["tank", "damage", "support", "flex", "coach"] as const

const route = useRoute()
const data = inject<{ teams?: PublicSquad[] }>("page-data")
const teams = computed(() => data?.teams ?? [])

function parseGroup(raw: unknown): GroupFilter {
  return raw === "team" || raw === "coach" ? raw : "all"
}

const activeGroup = ref<GroupFilter>(parseGroup(route.query.group))
watch(
  () => route.query.group,
  (val) => {
    activeGroup.value = parseGroup(val)
  },
)

function selectGroup(group: GroupFilter): void {
  activeGroup.value = group
  if (typeof window !== "undefined") {
    const url = group === "all" ? "/teams/" : `/teams/?group=${group}`
    window.history.replaceState(window.history.state, "", url)
  }
}

usePageMeta(() => ({
  title: "战队与教练组",
  description: "上海交通大学守望先锋社区（SJTU-OW / 上海交大守望先锋校队）代表战队阵容、教练组名单、选手竞技段位与历届高校赛事荣誉展示。",
}))

function isCoachSquad(squad: PublicSquad): boolean {
  return squad.kind === "coach"
}

const competingTeams = computed(() => teams.value.filter((squad) => !isCoachSquad(squad)))
const dedicatedCoachSquads = computed(() => teams.value.filter((squad) => isCoachSquad(squad)))

// When viewing the Coach Group tab (or All view without a dedicated coach squad),
// also collect any role="coach" staff embedded inside competing squads if no standalone
// coaching squad exists, so coaches always appear in the 教练组 division.
const synthesizedCoachSquad = computed<PublicSquad | null>(() => {
  if (dedicatedCoachSquads.value.length > 0) return null
  const coaches: PublicSquad["roster"] = []
  for (const sq of competingTeams.value) {
    for (const m of sq.roster ?? []) {
      if (m.role === "coach") coaches.push(m)
    }
  }
  if (!coaches.length) return null
  return {
    id: -1,
    slug: "coaching-staff",
    name: "教练组",
    kind: "coach",
    badge: "赛训指导",
    tagline: "负责战队战术制定、赛前 BP 与赛后复盘指导。",
    honors: [],
    roster: coaches,
  }
})

const coachDivisionList = computed<PublicSquad[]>(() => {
  if (dedicatedCoachSquads.value.length > 0) return dedicatedCoachSquads.value
  return synthesizedCoachSquad.value ? [synthesizedCoachSquad.value] : []
})

const showTeamsDivision = computed(() => activeGroup.value !== "coach" && competingTeams.value.length > 0)
const showCoachDivision = computed(() => activeGroup.value !== "team" && coachDivisionList.value.length > 0)
const hasAnyVisibleContent = computed(() => showTeamsDivision.value || showCoachDivision.value)

function roleIcon(role: string): string | null {
  if (role === "tank" || role === "damage" || role === "support") return `c-roleicon--${role}`
  return role === "flex" ? "c-roleicon--open" : null
}

function squadAnchor(squad: PublicSquad): string {
  return squad.slug || `squad-${squad.id}`
}

function squadBanner(squad: PublicSquad): string {
  return heroBanner(Math.abs(squad.id) + (isCoachSquad(squad) ? 17 : 0))
}

function playerRoster(squad: PublicSquad): SquadMember[] {
  return (squad.roster ?? []).filter((m) => m.role !== "coach")
}

function coachRoster(squad: PublicSquad): SquadMember[] {
  return (squad.roster ?? []).filter((m) => m.role === "coach")
}

function roleCounts(squad: PublicSquad): { role: string; label: string; count: number }[] {
  const roster = squad.roster ?? []
  const order = isCoachSquad(squad) ? ALL_ROLE_ORDER : [...PLAYER_ROLE_ORDER, "coach" as const]
  return order.map((role) => ({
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
        <nav class="c-tabs" aria-label="战队组别" data-team-groups>
          <a href="/teams/" :aria-current="activeGroup === 'all' ? 'page' : undefined" @click.prevent="selectGroup('all')">全部</a>
          <a href="/teams/?group=team" :aria-current="activeGroup === 'team' ? 'page' : undefined" @click.prevent="selectGroup('team')">代表战队</a>
          <a href="/teams/?group=coach" :aria-current="activeGroup === 'coach' ? 'page' : undefined" @click.prevent="selectGroup('coach')">教练组</a>
        </nav>
      </div>
    </header>
    <div class="c-curtain c-curtain--flush c-curtain--arena">
      <div class="c-tm-arena">
        <div class="l-container c-tm-arena__inner">
          <div v-if="hasAnyVisibleContent" class="c-tm-arena__list">
            <template v-if="showTeamsDivision">
              <div v-if="activeGroup === 'all' && showCoachDivision" class="c-tm-division-head">
                <span class="c-tm-division-head__eyebrow">VARSITY SQUADS</span>
                <h2 class="c-tm-division-head__title">代表战队</h2>
              </div>
              <section
                v-for="squad in competingTeams"
                :id="squadAnchor(squad)"
                :key="squad.id"
                class="c-tm-squad scroll-mt-24"
                :aria-labelledby="'squad-title-' + squad.id"
              >
                <div class="c-tm-squad__banner" aria-hidden="true">
                  <img :src="squadBanner(squad)" alt="" loading="lazy" decoding="async" width="1200" height="330">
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

                <template v-if="playerRoster(squad).length || coachRoster(squad).length">
                  <ul v-if="playerRoster(squad).length" class="c-tm-squad__roster">
                    <li v-for="member in playerRoster(squad)" :key="member.id">
                      <SquadCard :member="member" />
                    </li>
                  </ul>
                  <div v-if="coachRoster(squad).length" class="c-tm-squad__coach-zone" data-squad-coaches>
                    <div class="c-tm-squad__subhead">
                      <span class="c-tm-squad__subhead-dot" aria-hidden="true"></span>
                      <span>教练组</span>
                    </div>
                    <ul class="c-tm-squad__roster c-tm-squad__roster--coach">
                      <li v-for="coach in coachRoster(squad)" :key="coach.id">
                        <SquadCard :member="coach" />
                      </li>
                    </ul>
                  </div>
                </template>
                <p v-else class="c-tm-squad__empty">这支战队暂时没有队员。</p>
              </section>
            </template>

            <template v-if="showCoachDivision">
              <div class="c-tm-division-head c-tm-division-head--coach" data-coach-division>
                <span class="c-tm-division-head__eyebrow">COACHING STAFF</span>
                <h2 class="c-tm-division-head__title">教练组</h2>
              </div>
              <section
                v-for="squad in coachDivisionList"
                :id="squadAnchor(squad)"
                :key="'coach-' + squad.id"
                class="c-tm-squad c-tm-squad--coach scroll-mt-24"
                :aria-labelledby="'squad-title-' + squad.id"
              >
                <div class="c-tm-squad__banner" aria-hidden="true">
                  <img :src="squadBanner(squad)" alt="" loading="lazy" decoding="async" width="1200" height="330">
                </div>
                <header class="c-tm-squad__head">
                  <div class="c-tm-squad__lead">
                    <div class="c-tm-squad__id">
                      <h2 :id="'squad-title-' + squad.id" class="c-tm-squad__name">{{ squad.name }}</h2>
                      <span class="c-tm-squad__badge c-tm-squad__badge--coach">{{ squad.badge || "教练组" }}</span>
                    </div>
                    <p v-if="squad.tagline" class="c-tm-squad__tagline">{{ squad.tagline }}</p>
                    <ul v-if="squad.honors?.length" class="c-tm-squad__honors">
                      <li v-for="honor in squad.honors" :key="honor" class="c-tm-honor">
                        <svg class="c-tm-honor__star" viewBox="0 0 24 24" aria-hidden="true"><path d="M12 2.6l2.9 6.1 6.6.9-4.8 4.6 1.2 6.6L12 17.6 6.1 20.8l1.2-6.6L2.5 9.6l6.6-.9z" /></svg>
                        <span>{{ honor }}</span>
                      </li>
                    </ul>
                  </div>
                  <ul v-if="squad.roster?.length" class="c-tm-squad__comp">
                    <li class="c-tm-comp c-tm-comp--coach">
                      <span class="c-tm-comp__count">{{ squad.roster.length }}</span>
                      <span class="c-tm-comp__label">教练组</span>
                    </li>
                  </ul>
                </header>
                <ul v-if="squad.roster?.length" class="c-tm-squad__roster c-tm-squad__roster--coach">
                  <li v-for="member in squad.roster" :key="member.id">
                    <SquadCard :member="member" />
                  </li>
                </ul>
                <p v-else class="c-tm-squad__empty">教练组暂时没有成员。</p>
              </section>
            </template>
          </div>
          <p v-else-if="activeGroup === 'coach'" class="c-tm-arena__empty">还没有公开展示的教练组成员。</p>
          <p v-else class="c-tm-arena__empty">还没有公开展示的战队。</p>
        </div>
      </div>
    </div>
  </main>
</template>
