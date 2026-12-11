<script setup lang="ts">
import { useHead } from "@unhead/vue"
import CAvatar from "@sjtu-ow/ui/CAvatar.vue"
import CPagehead from "@sjtu-ow/ui/CPagehead.vue"
import CIcon from "@sjtu-ow/ui/CIcon.vue"
import SectionHead from "@sjtu-ow/ui/SectionHead.vue"
import { SQUADS, SQUAD_ROLE_LABEL, type SquadRole } from "../data/teams"

useHead({ title: "战队 · SJTU-OW" })

function roleIcon(role: SquadRole): "role-tank" | "role-damage" | "role-support" | "shield" {
  if (role === "tank") return "role-tank"
  if (role === "damage") return "role-damage"
  if (role === "support") return "role-support"
  return "shield"
}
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
          class="c-group scroll-mt-6"
          :aria-labelledby="'squad-title-' + squad.id"
        >
          <div class="c-group__head">
            <SectionHead :title="squad.name" :heading-id="'squad-title-' + squad.id" />
            <p class="c-group__about">{{ squad.tagline }}</p>
            <div v-if="squad.honors.length" class="mt-4 flex flex-wrap gap-1.5">
              <span v-for="honor in squad.honors" :key="honor" class="c-tag">{{ honor }}</span>
            </div>
          </div>
          <ul class="c-squad">
            <li
              v-for="(member, mIndex) in squad.roster"
              :key="member.name + mIndex"
              class="c-squad__item"
            >
              <CAvatar :person="{ id: sIndex * 10 + mIndex + 1, nickname: member.name }" size="md" />
              <div class="c-squad__main">
                <p class="c-squad__name">
                  <span class="truncate" :title="member.name">{{ member.name }}</span>
                  <span v-if="member.captain" class="c-tag c-tag--strong">队长</span>
                </p>
                <div class="c-play">
                  <span class="c-role c-role--main">
                    <CIcon :name="roleIcon(member.role)" />{{ SQUAD_ROLE_LABEL[member.role] }}
                  </span>
                  <span v-if="member.gameId" class="font-code text-sm text-fg-2">{{ member.gameId }}</span>
                </div>
                <p v-if="member.heroes?.length" class="c-squad__meta">{{ member.heroes.join(" · ") }}</p>
                <p v-if="member.note" class="c-squad__motto">{{ member.note }}</p>
              </div>
            </li>
          </ul>
        </section>
      </div>
    </div>
  </main>
</template>
