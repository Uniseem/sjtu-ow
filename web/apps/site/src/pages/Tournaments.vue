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
const allEvents = computed<EventCard[]>(() =>
  (data.tournaments?.groups ?? []).flatMap((group) => group.tournaments.map((item) => ({
    id: item.id, title: item.title, phase: group.phase,
    start: item.starts_at, deadline: item.registration_closes_at, opens: item.registration_opens_at,
    image: item.cover_image_id ?? item.default_cover_image_id, sjtuOnly: item.sjtu_only,
  }))),
)
const openEvents = computed(() =>
  allEvents.value
    .filter((event) => event.phase === "open")
    .sort((left, right) => {
      if (!left.start) return right.start ? 1 : 0
      if (!right.start) return -1
      return left.start.localeCompare(right.start)
    }),
)
const featuredEvent = computed(() => openEvents.value[0] ?? null)
const moreEvents = computed(() => {
  const restOpen = openEvents.value.slice(1)
  const scheduled = allEvents.value
    .filter((event) => event.phase === "upcoming" || event.phase === "closed")
    .sort((left, right) => {
      if (!left.start) return right.start ? 1 : 0
      if (!right.start) return -1
      return left.start.localeCompare(right.start)
    })
  const past = allEvents.value
    .filter((event) => event.phase === "finished" || event.phase === "cancelled")
    .sort((left, right) => {
      if (!left.start) return right.start ? 1 : 0
      if (!right.start) return -1
      return right.start.localeCompare(left.start)
    })
  return [...restOpen, ...scheduled, ...past]
})
const phaseLabels: Record<string, string> = { open: "报名中", upcoming: "即将开放", closed: "报名已截止", finished: "已结束", cancelled: "已取消" }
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
    <div class="l-container flex flex-col gap-12 pt-8 pb-16 lg:pt-10">
      <section v-if="featuredEvent" aria-labelledby="phase-open" data-phase="open">
        <div class="c-sectionhead"><h2 id="phase-open">报名中</h2></div>
        <article class="c-feature" data-event-card>
          <div class="c-feature__media">
            <img :src="featuredEvent.image ? imageUrl(featuredEvent.image, 'fill-960x540') : coverPlaceholder(featuredEvent.id, 'tournament')" class="c-feature__img" alt="" width="960" height="540" loading="lazy" decoding="async">
            <span class="c-feature__badge c-feature__badge--live"><span class="c-live-dot" aria-hidden="true"></span>报名中</span>
          </div>
          <div class="c-feature__body">
            <div>
              <h3 class="c-feature__title"><SLink :to="eventHref(featuredEvent)" class="c-stretch">{{ featuredEvent.title }}</SLink></h3>
              <p class="c-feature__facts">{{ featuredEvent.sjtuOnly ? "仅限交大同学参与，开放个人报名。" : "开放个人报名，欢迎各段位玩家参加。" }}</p>
            </div>
            <dl class="c-feature__metrics">
              <div><dt>活动时间</dt><dd>{{ eventDateTime(featuredEvent.start, true) }}</dd></div>
              <div><dt>报名截止</dt><dd>{{ eventDateTime(featuredEvent.deadline) }}</dd></div>
              <div><dt>参加条件</dt><dd class="is-accent">{{ featuredEvent.sjtuOnly ? "仅限交大" : "不限学校" }}</dd></div>
            </dl>
            <div class="c-feature__foot">
              <span class="c-feature__note">个人报名</span>
              <span class="c-btn c-btn--primary c-btn--sm" aria-hidden="true">查看详情<CIcon name="arrow-right" /></span>
            </div>
          </div>
        </article>
      </section>
      <section v-if="moreEvents.length" aria-labelledby="phase-more" data-phase="more">
        <div class="c-sectionhead"><h2 id="phase-more">近期与往期活动</h2></div>
        <div class="c-media-grid c-media-grid--3">
          <article v-for="event in moreEvents" :key="eventHref(event)" class="c-media" data-event-card>
            <div class="c-media__pic">
              <img :src="event.image ? imageUrl(event.image, 'fill-960x540') : coverPlaceholder(event.id, 'tournament')" alt="" width="960" height="540" loading="lazy" decoding="async">
              <div class="c-media__badges">
                <span class="c-media__pill" :class="{ 'c-media__pill--primary': event.phase === 'open' || event.phase === 'upcoming' }">{{ phaseLabels[event.phase] }}</span>
                <span v-if="event.sjtuOnly" class="c-media__pill">仅限交大</span>
              </div>
            </div>
            <h3 class="c-media__title"><SLink :to="eventHref(event)" class="c-stretch">{{ event.title }}</SLink></h3>
            <p class="c-media__summary">{{ event.phase === 'open' ? `报名截止 ${eventDateTime(event.deadline)}` : event.phase === 'upcoming' ? `报名开放 ${eventDateTime(event.opens)}` : (event.sjtuOnly ? '仅限交大校内活动' : '社团公开活动') }}</p>
            <div class="c-event-foot">
              <span class="c-event-foot__time">{{ eventDateTime(event.start) }}</span>
              <span>{{ event.sjtuOnly ? "仅限交大" : phaseLabels[event.phase] }}</span>
            </div>
          </article>
        </div>
      </section>
      <CEmpty v-if="!featuredEvent && !moreEvents.length" title="暂无活动" />
    </div>
  </main>
</template>
