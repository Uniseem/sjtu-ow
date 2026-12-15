<script setup lang="ts">
import { computed, inject } from "vue"
import { usePageMeta } from "../meta"
import CPagehead from "@sjtu-ow/ui/CPagehead.vue"
import CEmpty from "@sjtu-ow/ui/CEmpty.vue"
import { coverPlaceholder } from "@sjtu-ow/shared/pictures"
import { imageUrl } from "@sjtu-ow/shared/media"
import CIcon from "@sjtu-ow/ui/CIcon.vue"
import SLink from "../components/SLink.vue"
import { requirePageData } from "../personal"
import { eventDateTime, eventShortTime, type TournamentList } from "../event-domain"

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
usePageMeta(() => ({
  title: "活动",
  description: "上海交通大学守望先锋社区（SJTU-OW / 上海交大守望先锋）近期水友赛、校内娱乐赛、观赛聚会与高校联赛选拔活动报名汇总。",
}))
</script>

<template>
  <main id="main" class="flex-1">
    <header class="c-pagehead c-pagehead--stage is-night">
      <CPagehead section="tournaments" :image-id="data.tournaments?.banner_image_id" />
      <div class="l-container"><h1>活动</h1></div>
    </header>
    <div class="c-curtain" :class="{ 'c-curtain--flush c-curtain--night-top': Boolean(featuredEvent) }">
      <section v-if="featuredEvent" class="l-stage is-night pt-2 lg:pt-4" aria-labelledby="phase-open" data-phase="open">
        <div class="l-container">
          <h2 id="phase-open" class="sr-only">报名中</h2>
          <article class="c-feature" data-event-card>
            <div class="c-feature__media">
              <img :src="featuredEvent.image ? imageUrl(featuredEvent.image, 'fill-960x540') : coverPlaceholder(featuredEvent.id, 'tournament')" class="c-feature__img" alt="" width="960" height="540" loading="lazy" decoding="async">
              <span class="c-feature__badge c-plate c-plate--live">报名中</span>
            </div>
            <div class="c-feature__body">
              <h3 class="c-feature__title"><SLink :to="eventHref(featuredEvent)" class="c-stretch">{{ featuredEvent.title }}</SLink></h3>
              <dl class="c-feature__metrics">
                <div><dt>活动时间</dt><dd>{{ eventShortTime(featuredEvent.start) }}</dd></div>
                <div><dt>报名截止</dt><dd>{{ eventShortTime(featuredEvent.deadline, false) }}</dd></div>
                <div><dt>参加条件</dt><dd class="is-accent">{{ featuredEvent.sjtuOnly ? "仅限交大" : "不限学校" }}</dd></div>
              </dl>
              <div class="c-feature__foot">
                <span class="c-btn c-btn--primary" aria-hidden="true">查看详情<CIcon name="arrow-right" /></span>
              </div>
            </div>
          </article>
        </div>
      </section>
      <div class="l-container pt-14 pb-20 lg:pt-20 lg:pb-24">
        <section v-if="moreEvents.length" aria-labelledby="phase-more" data-phase="more">
          <div class="c-sectionhead c-sectionhead--stage"><h2 id="phase-more">近期与往期活动</h2></div>
          <div class="c-media-grid c-media-grid--3">
            <article v-for="event in moreEvents" :key="eventHref(event)" class="c-media" data-event-card>
              <div class="c-media__pic">
                <img :src="event.image ? imageUrl(event.image, 'fill-960x540') : coverPlaceholder(event.id, 'tournament')" alt="" width="960" height="540" loading="lazy" decoding="async">
                <div class="c-media__badges">
                  <span class="c-plate" :class="{ 'c-plate--live': event.phase === 'open' }">{{ phaseLabels[event.phase] }}</span>
                </div>
              </div>
              <h3 class="c-media__title"><SLink :to="eventHref(event)" class="c-stretch">{{ event.title }}</SLink></h3>
              <p class="c-media__meta">
                <span v-if="event.sjtuOnly" class="c-tag">仅限交大</span>
                <span v-if="event.start" class="c-media__when">{{ eventDateTime(event.start) }}</span>
              </p>
            </article>
          </div>
        </section>
        <CEmpty v-if="!featuredEvent && !moreEvents.length" title="暂无活动" />
      </div>
    </div>
  </main>
</template>
