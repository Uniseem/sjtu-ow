<script setup lang="ts">
import { computed, inject } from "vue"
import CPagehead from "@sjtu-ow/ui/CPagehead.vue"
import SectionHead from "@sjtu-ow/ui/SectionHead.vue"
import MemberNameCard from "../components/MemberNameCard.vue"
import { usePageMeta } from "../meta"
import { requirePageData } from "../personal"
import type { MemberList } from "../member-domain"

const data = requirePageData(inject<{ roster: MemberList }>("page-data"))
usePageMeta(() => ({
  title: "成员",
  description: "上海交通大学守望先锋社区（SJTU-OW / 上海交大守望先锋社团）成员名录与玩家名片墙，查看交大守望先锋各位置玩家名片与竞技段位。",
}))

// 347 (the user): teams have their own page, so the wall carries two blocks
// only — the management group, and everyone. Every other group in the back
// office no longer gets a block of its own, and nobody on the wall is given
// a post they do not have.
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
        <h1>成员展示</h1>
      </div>
    </header>
    <div class="c-curtain">
      <div class="l-container pt-14 pb-20 lg:pt-20 lg:pb-24">
        <div class="flex flex-col gap-16">
          <section v-if="officers.length" class="c-group scroll-mt-24" aria-labelledby="officers-title">
            <div class="c-group__head">
              <div class="c-group__lead">
                <SectionHead title="管理组" heading-id="officers-title" />
              </div>
            </div>
            <ul class="c-namecards c-namecards--group">
              <MemberNameCard v-for="entry in officers" :key="entry.member.user_id" :member="entry.member" :titles="entry.titles" size="group" />
            </ul>
          </section>
          <section id="all-members" class="c-group scroll-mt-24" aria-labelledby="all-members-title">
            <div class="c-group__head">
              <div class="c-group__lead">
                <SectionHead title="全体成员" heading-id="all-members-title" />
              </div>
            </div>
            <div class="min-w-0">
              <ul v-if="members.length" class="c-namecards">
                <MemberNameCard v-for="member in members" :key="member.user_id" :member="member" plain />
              </ul>
              <p v-else class="text-fg-2">还没有成员。</p>
            </div>
          </section>
        </div>
      </div>
    </div>
  </main>
</template>
