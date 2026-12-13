<script setup lang="ts">
import { computed, inject } from "vue"
import { useHead } from "@unhead/vue"
import CPagehead from "@sjtu-ow/ui/CPagehead.vue"
import CEmpty from "@sjtu-ow/ui/CEmpty.vue"
import { coverPlaceholder } from "@sjtu-ow/shared/pictures"
import { imageUrl } from "@sjtu-ow/shared/media"
import CIcon from "@sjtu-ow/ui/CIcon.vue"
import SLink from "../components/SLink.vue"
import { requirePageData } from "../personal"
import { eventDateTime, type TournamentList } from "../event-domain"

type EventCard = {
  id: number
  phase: string
  title: string
  image: number | null | undefined
  start: string | null | undefined
  deadline: string | null | undefined
  opens?: string | null
  sjtuOnly: boolean
}

const data = requirePageData(inject<{ tournaments: TournamentList }>("page-data"))
const groups = computed(() => {
  const events: EventCard[] = (data.tournaments?.groups ?? []).flatMap((group) => group.tournaments.map((item) => ({
    id: item.id, title: item.title, phase: group.phase,
    start: item.starts_at, deadline: item.registration_closes_at, opens: item.registration_opens_at,
    image: item.cover_image_id ?? item.default_cover_image_id, sjtuOnly: item.sjtu_only,
  })))
  return [
    { key: "open", label: "报名中", phases: ["open"] },
    { key: "scheduled", label: "活动日程", phases: ["upcoming", "closed"] },
    { key: "past", label: "往期活动", phases: ["finished", "cancelled"] },
  ].map((group) => ({
    ...group,
    events: events.filter((event) => group.phases.includes(event.phase)).sort((left, right) => {
      if (!left.start) return right.start ? 1 : 0
      if (!right.start) return -1
      const direction = group.key === "past" ? -1 : 1
      return left.start.localeCompare(right.start) * direction
    }),
  })).filter((group) => group.events.length > 0)
})
const phaseLabels: Record<string, string> = { open: "报名中", upcoming: "即将开放报名", closed: "报名已截止", finished: "已结束", cancelled: "已取消" }
function eventHref(event: EventCard): string {
  return `/tournaments/${event.id}/`
}
useHead({ title: "活动 · SJTU-OW" })
</script>

<template>
  <main id="main" class="flex-1">
    <header class="c-pagehead c-pagehead--picture">
      <CPagehead section="tournaments" :image-id="data.tournaments?.banner_image_id" />
      <div class="l-container"><h1>活动</h1></div>
    </header>
    <div class="l-container flex flex-col gap-12 pt-8 pb-16 lg:pt-12">
      <section v-for="group in groups" :key="group.key" :aria-labelledby="'phase-' + group.key" :data-phase="group.key">
        <div class="c-sectionhead"><h2 :id="'phase-' + group.key">{{ group.label }}</h2></div>
        <template v-if="group.key === 'open'">
          <article class="c-feature" data-event-card>
            <div class="c-feature__media">
              <img :src="group.events[0].image ? imageUrl(group.events[0].image, 'fill-960x540') : coverPlaceholder(group.events[0].id, 'tournament')" class="c-feature__img" alt="" width="960" height="540" loading="lazy" decoding="async">
              <span class="c-feature__badge c-feature__badge--live"><span class="c-live-dot" aria-hidden="true"></span>报名中</span>
            </div>
            <div class="c-feature__body">
              <div>
                <h3 class="c-feature__title"><SLink :to="eventHref(group.events[0])" class="c-stretch">{{ group.events[0].title }}</SLink></h3>
                <p class="c-feature__facts">{{ group.events[0].sjtuOnly ? "仅限交大同学参与，开放个人报名。" : "开放个人报名，欢迎各段位玩家参加。" }}</p>
              </div>
              <dl class="c-feature__metrics">
                <div><dt>活动时间</dt><dd>{{ eventDateTime(group.events[0].start, true) }}</dd></div>
                <div><dt>报名截止</dt><dd>{{ eventDateTime(group.events[0].deadline) }}</dd></div>
                <div><dt>参加条件</dt><dd class="is-accent">{{ group.events[0].sjtuOnly ? "仅限交大" : "不限学校" }}</dd></div>
              </dl>
              <div class="c-feature__foot">
                <span class="c-feature__note">个人报名</span>
                <span class="c-btn c-btn--primary c-btn--sm" aria-hidden="true">查看详情<CIcon name="arrow-right" /></span>
              </div>
            </div>
          </article>
          <div v-if="group.events.length > 1" class="c-media-grid c-media-grid--3 mt-6">
            <article v-for="event in group.events.slice(1)" :key="eventHref(event)" class="c-media" data-event-card>
              <div class="c-media__pic">
                <img :src="event.image ? imageUrl(event.image, 'fill-960x540') : coverPlaceholder(event.id, 'tournament')" alt="" width="960" height="540" loading="lazy" decoding="async">
                <div class="c-media__badges"><span class="c-media__pill c-media__pill--primary">报名中</span></div>
              </div>
              <h3 class="c-media__title mt-4"><SLink :to="eventHref(event)" class="c-stretch">{{ event.title }}</SLink></h3>
              <dl class="c-event-card__times">
                <div><dt>活动时间</dt><dd>{{ eventDateTime(event.start, true) }}</dd></div>
                <div><dt>报名截止</dt><dd>{{ eventDateTime(event.deadline) }}</dd></div>
                <div v-if="event.sjtuOnly"><dt>参加条件</dt><dd>仅限交大</dd></div>
              </dl>
            </article>
          </div>
        </template>
        <div v-else-if="group.key !== 'past'" class="c-media-grid c-media-grid--3">
          <article v-for="event in group.events" :key="eventHref(event)" class="c-media" data-event-card>
            <div class="c-media__pic">
              <img :src="event.image ? imageUrl(event.image, 'fill-960x540') : coverPlaceholder(event.id, 'tournament')" alt="" width="960" height="540" loading="lazy" decoding="async">
              <div class="c-media__badges">
                <span class="c-media__pill" :class="{ 'c-media__pill--primary': event.phase === 'upcoming' }">{{ phaseLabels[event.phase] }}</span>
                <span v-if="event.sjtuOnly" class="c-media__pill">仅限交大</span>
              </div>
            </div>
            <h3 class="c-media__title mt-4"><SLink :to="eventHref(event)" class="c-stretch">{{ event.title }}</SLink></h3>
            <dl class="c-event-card__times">
              <div><dt>活动时间</dt><dd>{{ eventDateTime(event.start, true) }}</dd></div>
              <div v-if="event.phase === 'upcoming'"><dt>报名开放</dt><dd>{{ eventDateTime(event.opens) }}</dd></div>
            </dl>
          </article>
        </div>
        <ul v-else class="c-rows">
          <li v-for="event in group.events" :key="eventHref(event)" class="c-row">
            <div class="c-row__main">
              <h3 class="c-row__title"><SLink :to="eventHref(event)" class="c-stretch">{{ event.title }}</SLink></h3>
              <p class="c-row__meta">{{ eventDateTime(event.start) }}</p>
            </div>
            <span class="c-status">{{ phaseLabels[event.phase] }}</span><CIcon name="arrow-right" class="size-4" />
          </li>
        </ul>
      </section>
      <CEmpty v-if="!groups.length" title="暂无活动" />
    </div>
  </main>
</template>
