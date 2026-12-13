<script setup lang="ts">
import { onMounted } from "vue"
import { useHead } from "@unhead/vue"
import { hue } from "@sjtu-ow/shared/initial"
import { heroAvatarByName, heroAvatarPlaceholder } from "@sjtu-ow/shared/pictures"
import CPagehead from "@sjtu-ow/ui/CPagehead.vue"
import CIcon from "@sjtu-ow/ui/CIcon.vue"
import SectionHead from "@sjtu-ow/ui/SectionHead.vue"
import { applyImageTone, toneAttr } from "../card-tone"
import { SQUADS, SQUAD_ROLE_LABEL, type SquadMember, type SquadRole } from "../data/teams"

useHead({ title: "战队 · SJTU-OW" })

function roleIcon(role: SquadRole): "role-tank" | "role-damage" | "role-support" | "shield" {
  if (role === "tank") return "role-tank"
  if (role === "damage") return "role-damage"
  if (role === "support") return "role-support"
  return "shield"
}

function slotId(sIndex: number, mIndex: number): number {
  return sIndex * 10 + mIndex + 1
}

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

const slotImgRefs = new Map<string, HTMLImageElement>()
function bindSlotImg(key: string, el: unknown): void {
  if (el instanceof HTMLImageElement) slotImgRefs.set(key, el)
  else slotImgRefs.delete(key)
}

onMounted(() => {
  for (const [key, img] of slotImgRefs) {
    applyImageTone(img, key, "all")
  }
})
</script>

<template>
  <main id="main" class="flex-1">
    <header class="c-pagehead c-pagehead--picture">
      <CPagehead section="teams" />
      <div class="l-container">
        <h1>战队</h1>
      </div>
    </header>
    <div class="l-container pt-10 pb-16 lg:pt-14 lg:pb-24">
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
                <span class="c-tag c-tag--accent">{{ squad.badge }}</span>
              </div>
              <p class="c-group__about">{{ squad.tagline }}</p>
            </div>
            <div v-if="squad.honors.length" class="c-group__aside">
              <span v-for="honor in squad.honors" :key="honor" class="c-tag">{{ honor }}</span>
            </div>
          </div>
          <ul class="c-mgrid c-mgrid--wide c-mgrid--wide-3">
            <li
              v-for="(member, mIndex) in squad.roster"
              :key="member.name + mIndex"
              :class="['c-mcard', 'c-mcard--wide', `c-tone-hue-${hue(slotId(sIndex, mIndex))}`]"
              :data-tone="toneAttr('sq', slotId(sIndex, mIndex))"
            >
              <span class="c-mcard__slot" aria-hidden="true">#{{ String(mIndex + 1).padStart(2, "0") }}</span>
              <div class="c-mcard__media" aria-hidden="true">
                <img
                  :ref="(el) => bindSlotImg(toneAttr('sq', slotId(sIndex, mIndex)), el)"
                  class="c-mcard__img"
                  :src="slotHeroSrc(member, sIndex, mIndex)"
                  alt=""
                  loading="lazy"
                >
              </div>
              <div class="c-mcard__wash" aria-hidden="true"></div>
              <div class="c-mcard__body">
                <div class="flex flex-col gap-1.5 min-w-0">
                  <p class="flex items-center gap-2 min-w-0">
                    <span class="c-mcard__name" :title="member.name">{{ member.name }}</span>
                    <span v-if="member.captain" class="c-mcard__tag c-mcard__tag--captain">队长</span>
                  </p>
                  <div v-if="showRoleBadge(member) || member.gameId" class="c-play">
                    <span v-if="showRoleBadge(member)" class="c-role c-role--main">
                      <CIcon :name="roleIcon(member.role)" />{{ SQUAD_ROLE_LABEL[member.role] }}
                    </span>
                    <span v-if="member.gameId" class="font-code text-sm text-white">{{ member.gameId }}</span>
                  </div>
                </div>
                <div v-if="member.heroes?.length" class="c-mcard__tags c-mcard__tags--heroes mt-4">
                  <span v-for="hero in member.heroes" :key="hero" class="c-mcard__tag">{{ hero }}</span>
                </div>
                <p v-if="member.note" class="c-mcard__motto">{{ member.note }}</p>
              </div>
            </li>
          </ul>
        </section>
      </div>
    </div>
  </main>
</template>
