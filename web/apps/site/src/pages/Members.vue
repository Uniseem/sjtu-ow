<script setup lang="ts">
import { inject, onMounted, ref } from "vue"
import { useHead } from "@unhead/vue"
import CIcon from "@sjtu-ow/ui/CIcon.vue"
import CPagehead from "@sjtu-ow/ui/CPagehead.vue"
import SectionHead from "@sjtu-ow/ui/SectionHead.vue"
import MemberCard from "../components/MemberCard.vue"
import MemberWideCard from "../components/MemberWideCard.vue"
import SLink from "../components/SLink.vue"
import { requirePageData } from "../personal"
import { memberFilter, TEAM_ROLES, type MemberList } from "../member-domain"

const data = requirePageData(inject<{ roster: MemberList }>("page-data"))
useHead({ title: "成员 · SJTU-OW" })

const filterStrip = ref<HTMLElement | null>(null)
onMounted(() => {
  const strip = filterStrip.value
  const current = strip?.querySelector<HTMLElement>('[aria-current="page"], [aria-current="true"]')
  if (!strip || !current || strip.scrollWidth <= strip.clientWidth) return
  // Match the legacy tab strip: start on the selected filter on narrow
  // screens. The browser clamps the position to the actual content width.
  strip.scrollLeft += current.getBoundingClientRect().left - strip.getBoundingClientRect().left
})
function roleIcon(code: string): "role-tank" | "role-damage" | "role-support" | "shield" {
  if (code === "tank") return "role-tank"
  if (code === "damage") return "role-damage"
  if (code === "support") return "role-support"
  return "shield"
}
</script>

<template>
  <main id="main" class="flex-1">
    <header class="c-pagehead c-pagehead--stage is-night">
      <CPagehead section="members" :image-id="data.roster.banner_image_id" />
      <div class="l-container">
        <h1>成员展示</h1>
      </div>
      <div class="c-seam c-seam--down" aria-hidden="true"></div>
    </header>
    <div class="l-container pt-14 pb-20 lg:pt-20 lg:pb-24">
      <div class="flex flex-col gap-16">
        <template v-if="!data.roster.filtering">
          <section v-for="section in data.roster.sections" :id="'group-' + section.id" :key="section.id" class="c-group scroll-mt-24" data-member-group :aria-labelledby="'group-title-' + section.id">
            <div class="c-group__head">
              <div class="c-group__lead">
                <SectionHead :title="section.name" :heading-id="'group-title-' + section.id" />
              </div>
            </div>
            <ul v-if="section.entries.length" class="c-mgrid c-mgrid--poster">
              <MemberCard v-for="entry in section.entries" :key="entry.member.user_id" :member="entry.member" :titles="entry.titles" />
            </ul>
            <p v-else class="text-fg-2">这个分组暂时没有成员。</p>
          </section>
        </template>
        <section id="all-members" class="c-group scroll-mt-24" aria-labelledby="all-members-title">
          <div class="c-group__head">
            <div class="c-group__lead">
              <div class="c-sectionhead"><h2 id="all-members-title">全部成员</h2></div>
            </div>
            <nav ref="filterStrip" class="c-tabs" aria-label="按常用位置筛选" data-member-filter>
              <SLink :to="memberFilter('')" :current="!data.roster.role">全部位置</SLink>
              <SLink v-for="role in TEAM_ROLES" :key="role.code" :to="memberFilter(role.code)" :current="data.roster.role === role.code"><CIcon :name="roleIcon(role.code)" class="size-3.5" />{{ role.label }}</SLink>
              <SLink :to="memberFilter('flex')" :current="data.roster.role === 'flex'"><CIcon name="shield" class="size-3.5" />全能</SLink>
            </nav>
          </div>
          <div class="min-w-0">
            <ol v-if="data.roster.members.length" class="c-mgrid c-mgrid--wide">
              <MemberWideCard v-for="member in data.roster.members" :key="member.user_id" :member="member" />
            </ol>
            <p v-else-if="data.roster.filtering" class="text-fg-2" data-member-filter-empty>没有符合条件的成员。</p>
            <p v-else class="text-fg-2">还没有成员。</p>
          </div>
        </section>
      </div>
    </div>
  </main>
</template>
