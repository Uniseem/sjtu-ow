<script lang="ts">
import type { LoadCtx } from "../router"
import { getApiTournamentsId as loadTournamentPage } from "@sjtu-ow/api"
import { requireTournament as loadedTournament } from "../event-domain"
export async function load(ctx: LoadCtx) {
  const page = await loadTournamentPage(ctx.api, ctx.params.id)
  return { title: loadedTournament(page.tournament).title, page }
}
</script>
<script setup lang="ts">
import { computed, inject, reactive, ref, toRaw } from "vue"
import { useHead } from "@unhead/vue"
import { getApiTournamentsId } from "@sjtu-ow/api"
import { heroAvatarPlaceholder } from "@sjtu-ow/shared/pictures"
import CIcon from "@sjtu-ow/ui/CIcon.vue"
import CAvatar from "@sjtu-ow/ui/CAvatar.vue"
import SectionHead from "@sjtu-ow/ui/SectionHead.vue"
import TournamentActions from "../components/TournamentActions.vue"
import { requirePageData } from "../personal"
import { useApi } from "../api"
import { eventCover, eventDateTime, requireTournament, type TournamentPage } from "../event-domain"
const data = requirePageData(inject<{ page: TournamentPage }>("page-data"))
const page = reactive(structuredClone(toRaw(data.page)))
const tournament = computed(() => requireTournament(page.tournament))
const api = useApi()
const error = ref("")
useHead(computed(() => ({ title: tournament.value.title + " · 活动 · SJTU-OW" })))
// The roster's positions as the official icons (design-next 327).
const ROSTER_ROLES = [{ code: "tank", label: "坦克" }, { code: "damage", label: "输出" }, { code: "support", label: "支援" }] as const
const ROSTER_ROLE_LABEL: Record<string, string> = { tank: "坦克", damage: "输出", support: "支援" }
async function refresh(): Promise<void> {
  try {
    Object.assign(page, await getApiTournamentsId(api, tournament.value.id))
    error.value = ""
  } catch (failure) {
    error.value = failure instanceof Error ? failure.message : "操作已完成，但页面未能刷新。"
  }
}
</script>
<template>
  <main id="main" class="flex-1">
    <header class="c-stage">
      <img class="c-stage__img" :src="eventCover(tournament.id, tournament.cover_image_id || page.default_cover_image_id)" width="2400" height="900" alt="">
      <div class="l-container l-container--narrow c-stage__body">
        <nav class="c-crumbs" aria-label="位置"><a href="/">首页</a><span class="c-crumbs__sep">/</span><a href="/tournaments/">活动</a><span class="c-crumbs__sep">/</span><span>{{ tournament.title }}</span></nav>
        <p class="c-stage__tags"><span class="c-stage__pill" :class="{ 'c-stage__pill--live': page.phase === 'open' }">{{ page.phase_label }}</span><span v-if="tournament.sjtu_only" class="c-tag">仅限交大</span></p>
        <h1 class="c-stage__title">{{ tournament.title }}</h1>
        <dl class="c-stage__facts" data-key-facts><div v-if="page.phase === 'upcoming' && tournament.registration_opens_at"><dt>报名开放</dt><dd class="font-numeric">{{ eventDateTime(tournament.registration_opens_at) }}</dd></div><div><dt>报名截止</dt><dd class="font-numeric">{{ eventDateTime(tournament.registration_closes_at) }}</dd></div><div><dt>活动时间</dt><dd class="font-numeric">{{ eventDateTime(tournament.starts_at) }}</dd></div><div><dt>已报名</dt><dd class="font-numeric is-accent">{{ page.pool?.total || 0 }} 人</dd></div></dl>
      </div>
      <div class="c-seam c-seam--down" aria-hidden="true"></div>
    </header>
    <div class="l-container l-container--narrow l-section">
      <div v-if="tournament.status === 'cancelled'" class="c-notice c-notice--warn mb-10" role="status"><CIcon name="alert" /><div class="c-notice__body">这项活动已取消。</div></div>
      <p v-if="error" class="c-notice c-notice--warn" role="status">{{ error }}</p>
      <div :class="page.articles?.length ? 'l-split' : 'flex flex-col gap-12'"><div class="flex min-w-0 flex-col gap-12">
        <section class="c-panel" aria-label="报名"><TournamentActions :page="page" @changed="refresh" /></section>
        <section v-if="page.body_html" aria-labelledby="t-rules"><SectionHead title="活动说明" heading-id="t-rules" /><div class="c-panel"><div class="c-prose l-prose" v-html="page.body_html" /></div></section>
        <section v-if="page.pool" aria-labelledby="t-pool"><SectionHead title="报名名单" heading-id="t-pool" />
          <ul v-if="page.pool.entries.length" class="c-roster mt-4" data-pool><li v-for="entry in page.pool.entries" :key="entry.signup_id" class="c-roster__item"><CAvatar :person="{ id: entry.user_id, nickname: entry.nickname, avatar_image_id: entry.avatar_image_id, default_avatar_url: heroAvatarPlaceholder(entry.user_id) }" size="md" /><span class="min-w-0"><span class="c-roster__name" :title="entry.nickname">{{ entry.nickname }}</span><span class="c-roster__roles"><template v-for="role in ROSTER_ROLES" :key="role.code"><span v-if="entry.roles.includes(role.code)" :class="['c-roleicon', `c-roleicon--${role.code}`]" :title="role.label" aria-hidden="true"></span></template><span class="sr-only">{{ entry.roles.map((code) => ROSTER_ROLE_LABEL[code] ?? code).join("、") }}</span></span></span></li></ul><p v-else class="mt-4 text-fg-2">还没有人报名。</p>
        </section>
      </div><aside v-if="page.articles?.length" class="flex flex-col gap-10">
        <section aria-labelledby="t-articles"><div class="c-sectionhead"><h2 id="t-articles">相关文章</h2></div><ol class="c-rows"><li v-for="article in page.articles" :key="article.id" class="c-row c-row--plain"><div class="c-row__main"><h3 class="c-row__title"><a :href="'/news/' + article.slug + '/'" class="c-stretch">{{ article.title }}</a></h3></div></li></ol></section>
      </aside></div>
    </div>
  </main>
</template>
