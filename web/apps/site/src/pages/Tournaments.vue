<script setup lang="ts">
import { computed, inject } from "vue"
import { useHead } from "@unhead/vue"
import type { GetApiScrimsOut } from "@sjtu-ow/api"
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
  kind: "tournament" | "scrim"
  phase: string
  title: string
  image: number | null | undefined
  start: string | null | undefined
  deadline: string | null | undefined
  opens?: string | null
  sjtuOnly: boolean
}

const data = requirePageData(inject<{ tournaments: TournamentList; scrims: GetApiScrimsOut }>("page-data"))
const groups = computed(() => {
  const events: EventCard[] = (data.tournaments?.groups ?? []).flatMap((group) => group.tournaments.map((item) => ({
    id: item.id, kind: "tournament" as const, title: item.title, phase: group.phase,
    start: item.starts_at, deadline: item.registration_closes_at, opens: item.registration_opens_at,
    image: item.cover_image_id ?? item.default_cover_image_id, sjtuOnly: item.sjtu_only,
  })))
  for (const item of data.scrims?.scrims ?? []) {
    events.push({
      id: item.id, kind: "scrim", title: item.title,
      phase: item.status === "finished" || item.status === "cancelled" ? item.status : item.signup_open ? "open" : "closed",
      start: item.starts_at, deadline: item.signup_deadline,
      image: item.default_cover_image_id, sjtuOnly: item.sjtu_only,
    })
  }
  return [
    { key: "open", label: "报名中", phases: ["open"] },
    { key: "scheduled", label: "赛程", phases: ["upcoming", "closed"] },
    { key: "past", label: "往期赛事", phases: ["finished", "cancelled"] },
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
  return `/${event.kind === "tournament" ? "tournaments" : "scrims"}/${event.id}/`
}
useHead({ title: "赛事 · SJTU-OW" })
</script>

<template>
  <main id="main" class="flex-1">
    <header class="c-pagehead c-pagehead--picture">
      <CPagehead section="tournaments" :image-id="data.tournaments?.banner_image_id" />
      <div class="l-container"><h1>赛事</h1></div>
    </header>
    <div class="l-container flex flex-col gap-12 pt-8 pb-16 lg:pt-12">
      <section v-for="group in groups" :key="group.key" :aria-labelledby="'phase-' + group.key" :data-phase="group.key">
        <div class="c-sectionhead"><h2 :id="'phase-' + group.key">{{ group.label }}</h2></div>
        <div v-if="group.key !== 'past'" class="c-media-grid c-media-grid--3">
          <article v-for="event in group.events" :key="eventHref(event)" class="c-media" data-event-card>
            <div class="c-media__pic"><img :src="event.image ? imageUrl(event.image, 'fill-960x540') : coverPlaceholder(event.id, event.kind)" alt="" width="960" height="540" loading="lazy" decoding="async"></div>
            <p class="c-media__meta">
              <span class="c-status" :class="{ 'c-status--live': event.phase === 'open', 'c-status--info': event.phase === 'upcoming' }">{{ phaseLabels[event.phase] }}</span>
              <span v-if="event.sjtuOnly">仅限交大</span>
            </p>
            <h3 class="c-media__title"><SLink :to="eventHref(event)" class="c-stretch">{{ event.title }}</SLink></h3>
            <dl class="c-event-card__times">
              <div><dt>比赛时间</dt><dd>{{ eventDateTime(event.start, true) }}</dd></div>
              <div v-if="event.phase === 'open'"><dt>报名截止</dt><dd>{{ eventDateTime(event.deadline) }}</dd></div>
              <div v-else-if="event.phase === 'upcoming'"><dt>报名开放</dt><dd>{{ eventDateTime(event.opens) }}</dd></div>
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
      <CEmpty v-if="!groups.length" title="暂无赛事" />
    </div>
  </main>
</template>
