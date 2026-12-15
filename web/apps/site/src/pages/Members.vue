<script setup lang="ts">
import { computed, inject } from "vue"
import { useHead } from "@unhead/vue"
import CPagehead from "@sjtu-ow/ui/CPagehead.vue"
import SectionHead from "@sjtu-ow/ui/SectionHead.vue"
import MemberOfficerCard from "../components/MemberOfficerCard.vue"
import MemberSimpleCard from "../components/MemberSimpleCard.vue"
import { requirePageData } from "../personal"
import type { MemberList } from "../member-domain"

const data = requirePageData(inject<{ roster: MemberList }>("page-data"))
useHead({ title: "成员 · SJTU-OW" })

// 347 (the user): teams have their own page, so the wall carries two blocks
// only — the management group, and everyone. Every other group in the back
// office no longer gets a block of its own, and nobody is given a team post
// they do not have.
const officers = computed(() =>
  data.roster.sections
    .filter((section) => /管理/.test(section.name))
    .flatMap((section) => section.entries.map((entry) => ({ member: entry.member, titles: entry.titles }))),
)
const members = computed(() => data.roster.members)
</script>

<template>
  <main id="main" class="flex-1">
    <header class="c-pagehead c-pagehead--stage is-night">
      <CPagehead section="members" :image-id="data.roster.banner_image_id" />
      <div class="l-container">
        <h1>成员</h1>
      </div>
    </header>
    <div class="l-container c-wall">
      <section v-if="officers.length" class="c-group" aria-labelledby="officers-title">
        <div class="c-group__head">
          <div class="c-group__lead">
            <SectionHead title="管理组" heading-id="officers-title" />
          </div>
        </div>
        <ul class="c-officers">
          <MemberOfficerCard v-for="entry in officers" :key="entry.member.user_id" :member="entry.member" :titles="entry.titles" />
        </ul>
      </section>
      <section class="c-group" aria-labelledby="all-members-title">
        <div class="c-group__head">
          <div class="c-group__lead">
            <SectionHead title="全体成员" heading-id="all-members-title" />
          </div>
        </div>
        <ul v-if="members.length" class="c-members">
          <MemberSimpleCard v-for="member in members" :key="member.user_id" :member="member" />
        </ul>
        <p v-else class="text-fg-2">还没有成员。</p>
      </section>
    </div>
  </main>
</template>
