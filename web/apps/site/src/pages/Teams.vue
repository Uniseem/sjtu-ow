<script setup lang="ts">
import { computed, inject } from "vue"
import { useHead } from "@unhead/vue"
import type { GetApiTeamsOut } from "@sjtu-ow/api"
import { heroAvatarByName, heroAvatarPlaceholder } from "@sjtu-ow/shared/pictures"
import CPagehead from "@sjtu-ow/ui/CPagehead.vue"
import SectionHead from "@sjtu-ow/ui/SectionHead.vue"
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

const data = inject<{ teams?: PublicSquad[] }>("page-data")
const teams = computed(() => data?.teams ?? [])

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

function showRoleBadge(member: PublicSquadMember): boolean {
  const label = roleLabel(member.role)
  return Boolean(label) && member.name !== label && member.name !== `${label}位`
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
    <div class="l-container pt-14 pb-20 lg:pt-20 lg:pb-24">
      <div v-if="teams.length" class="flex flex-col gap-16">
        <section
          v-for="squad in teams"
          :id="squadAnchor(squad)"
          :key="squad.id"
          class="c-group scroll-mt-24"
          :aria-labelledby="'squad-title-' + squad.id"
        >
          <div class="c-group__head">
            <div class="c-group__lead">
              <div class="c-group__titlebar">
                <SectionHead :title="squad.name" :heading-id="'squad-title-' + squad.id" />
                <span v-if="squad.badge" class="c-plate">{{ squad.badge }}</span>
              </div>
            </div>
            <div v-if="squad.honors?.length" class="c-group__aside">
              <span v-for="honor in squad.honors" :key="honor" class="c-tag">{{ honor }}</span>
            </div>
          </div>
          <ul v-if="squad.roster?.length" class="c-mgrid">
            <li v-for="member in squad.roster" :key="member.id" class="c-mcard">
              <div class="c-mcard__media" aria-hidden="true">
                <img class="c-mcard__img" :src="memberAvatarSrc(member)" alt="" loading="lazy" width="256" height="256">
                <span v-if="roleIcon(member.role)" class="c-mcard__role"><span :class="['c-roleicon', roleIcon(member.role)]"></span></span>
              </div>
              <div v-if="member.captain" class="c-mcard__tags">
                <span class="c-mcard__tag">队长</span>
              </div>
              <div class="c-mcard__body">
                <SLink v-if="member.user_id" :to="'/members/' + member.user_id + '/'" class="c-mcard__name c-stretch">{{ member.name }}</SLink>
                <p v-else class="c-mcard__name" :title="member.name">{{ member.name }}</p>
                <div v-if="showRoleBadge(member) || member.game_id" class="c-play">
                  <span v-if="showRoleBadge(member)" class="c-role c-role--main">{{ roleLabel(member.role) }}</span>
                  <span v-if="member.game_id" class="c-mcard__id">{{ member.game_id }}</span>
                </div>
                <p v-if="member.heroes?.length" class="c-mcard__heroes">
                  <span v-for="hero in member.heroes" :key="hero">{{ hero }}</span>
                </p>
              </div>
            </li>
          </ul>
          <p v-else class="text-fg-2">这支战队暂时没有队员。</p>
        </section>
      </div>
      <p v-else class="text-fg-2">还没有公开展示的战队。</p>
    </div>
  </main>
</template>
