<script setup lang="ts">
import { useHead } from "@unhead/vue"
import { heroAvatarByName, heroAvatarPlaceholder } from "@sjtu-ow/shared/pictures"
import CPagehead from "@sjtu-ow/ui/CPagehead.vue"
import SectionHead from "@sjtu-ow/ui/SectionHead.vue"
import { SQUADS, SQUAD_ROLE_LABEL, type SquadMember, type SquadRole } from "../data/teams"

useHead({ title: "战队 · SJTU-OW" })

// The official position icon (design-next 326): 全能 takes the open-queue
// icon; a coach has none.
function roleIcon(role: SquadRole): string | null {
  if (role === "tank" || role === "damage" || role === "support") return `c-roleicon--${role}`
  return role === "flex" ? "c-roleicon--open" : null
}

function slotId(sIndex: number, mIndex: number): number {
  return sIndex * 10 + mIndex + 1
}

// A slot's portrait: the player's first known hero (design-next 325).
function slotHeroSrc(member: SquadMember, sIndex: number, mIndex: number): string {
  for (const h of member.heroes ?? []) {
    const found = heroAvatarByName(h)
    if (found) return found
  }
  return heroAvatarPlaceholder(slotId(sIndex, mIndex))
}

function showRoleBadge(member: SquadMember): boolean {
  const label = SQUAD_ROLE_LABEL[member.role]
  return member.name !== label && member.name !== `${label}位`
}
</script>

<template>
  <main id="main" class="flex-1">
    <header class="c-pagehead c-pagehead--stage is-night">
      <CPagehead section="teams" />
      <div class="l-container">
        <h1>战队</h1>
      </div>
      <div class="c-seam c-seam--down" aria-hidden="true"></div>
    </header>
    <div class="l-container pt-14 pb-20 lg:pt-20 lg:pb-24">
      <div class="flex flex-col gap-16">
        <section
          v-for="(squad, sIndex) in SQUADS"
          :id="squad.id"
          :key="squad.id"
          class="c-group scroll-mt-24"
          :aria-labelledby="'squad-title-' + squad.id"
        >
          <div class="c-group__head">
            <div class="c-group__lead">
              <div class="c-group__titlebar">
                <SectionHead :title="squad.name" :heading-id="'squad-title-' + squad.id" />
                <span class="c-plate">{{ squad.badge }}</span>
              </div>
            </div>
            <div v-if="squad.honors.length" class="c-group__aside">
              <span v-for="honor in squad.honors" :key="honor" class="c-tag">{{ honor }}</span>
            </div>
          </div>
          <ul class="c-mgrid">
            <li v-for="(member, mIndex) in squad.roster" :key="member.name + mIndex" class="c-mcard">
              <div class="c-mcard__media" aria-hidden="true">
                <img class="c-mcard__img" :src="slotHeroSrc(member, sIndex, mIndex)" alt="" loading="lazy" width="256" height="256">
                <span v-if="roleIcon(member.role)" class="c-mcard__role"><span :class="['c-roleicon', roleIcon(member.role)]"></span></span>
              </div>
              <div v-if="member.captain" class="c-mcard__tags">
                <span class="c-mcard__tag">队长</span>
              </div>
              <div class="c-mcard__body">
                <p class="c-mcard__name" :title="member.name">{{ member.name }}</p>
                <div v-if="showRoleBadge(member) || member.gameId" class="c-play">
                  <span v-if="showRoleBadge(member)" class="c-role c-role--main">{{ SQUAD_ROLE_LABEL[member.role] }}</span>
                  <span v-if="member.gameId" class="c-mcard__id">{{ member.gameId }}</span>
                </div>
                <p v-if="member.heroes?.length" class="c-mcard__heroes">
                  <span v-for="hero in member.heroes" :key="hero">{{ hero }}</span>
                </p>
              </div>
            </li>
          </ul>
        </section>
      </div>
    </div>
  </main>
</template>
