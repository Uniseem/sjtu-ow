<script setup lang="ts">
import { computed, inject } from "vue"
import type { GetApiPageHomeOut } from "@sjtu-ow/api"
import { initial } from "@sjtu-ow/shared/initial"
import { coverPlaceholder } from "@sjtu-ow/shared/pictures"
import CIcon from "@sjtu-ow/ui/CIcon.vue"
import CPagehead from "@sjtu-ow/ui/CPagehead.vue"
import PostCard from "@sjtu-ow/ui/PostCard.vue"
import { SQUADS } from "../data/teams"
import { imageUrl } from "../media"
import { owMonthNum, owDay, owTime, owWeekday } from "@sjtu-ow/shared/time"
import { usePageMeta } from "../meta"
import { VIEWER } from "../viewer"

const data = inject<{ title: string; home?: GetApiPageHomeOut; agenda?: { kind: string; title: string; url: string; when: string | null; note: string }[] }>("page-data")
const viewer = inject(VIEWER, { user: null })
usePageMeta(() => ({ title: data?.title ?? "首页" }))

const home = computed(() => data?.home)
const stats = computed(() => home.value?.stats)
const feature = computed(() => home.value?.feature_tournament)
const news = computed(() => (home.value?.news ?? []).filter((item): item is NonNullable<typeof item> => item !== null))
const agenda = computed(() => data?.agenda ?? [])

function featureCover(): string {
  const t = feature.value
  if (!t) return ""
  if (t.cover_image_id) return imageUrl(t.cover_image_id, "fill-1280x720")
  if (t.default_cover_image_id) return imageUrl(t.default_cover_image_id, "fill-1280x720")
  return coverPlaceholder(t.id, "tournament")
}
</script>
<template>
  <main id="main" class="flex-1">
    <section class="c-hero" aria-labelledby="hero-title">
      <CPagehead section="home" :image-id="stats?.hero_image_id" image-class="c-hero__img" />
      <div class="l-container c-hero__body">
        <div class="c-hero__copy">
          <h1 id="hero-title" class="c-hero__title"><span>上海交通大学</span><span>守望先锋社区</span></h1>
          <div class="c-hero__actions">
            <a v-if="!viewer.user" href="/accounts/signup/" class="c-btn c-btn--primary">加入社区</a>
            <a v-else href="/tournaments/" class="c-btn c-btn--primary">查看活动</a>
            <a href="/members/" class="c-btn c-btn--secondary">成员名录</a>
            <a v-if="stats?.qq_group_url" :href="stats.qq_group_url" class="c-btn c-btn--secondary" rel="noopener" data-quick="qq">加入 QQ 群</a>
          </div>
        </div>
        <div class="c-hero__emblem" aria-hidden="true"><span class="c-hero__emblem-body"></span><span class="c-hero__emblem-gear"></span></div>
      </div>
      <div class="l-container c-hero__foot">
        <dl class="c-stats" aria-label="社区数字">
          <div><dt>注册成员</dt><dd>{{ stats?.member_count ?? 0 }}</dd></div>
          <div v-if="stats?.age" data-figure="age">
            <dt>社区已成立</dt>
            <dd><template v-if="stats.age.years">{{ stats.age.years }} 年 </template>{{ stats.age.days }} 天</dd>
          </div>
        </dl>
      </div>
    </section>

    <section v-if="feature || (viewer.user && agenda.length)" class="l-container l-section" aria-labelledby="home-upcoming">
      <div class="c-sectionhead">
        <h2 id="home-upcoming">活动</h2>
        <a href="/tournaments/" class="c-btn c-btn--quiet">全部活动<CIcon name="arrow-right" /></a>
      </div>
      <div id="slot-my-agenda" data-slot="my-agenda">
        <div v-if="viewer.user && agenda.length" class="c-panel mb-8" data-my-agenda>
          <h3 class="mb-3 font-semibold">我的安排</h3>
          <ol class="c-rows">
            <li v-for="item in agenda" :key="item.url + item.title" class="c-row px-0" data-agenda-item>
              <span v-if="item.when" class="c-date"><small>{{ owMonthNum(new Date(item.when)) }}月</small><b>{{ owDay(new Date(item.when)) }}</b></span>
              <span v-else class="c-date"><small>时间</small><b>未定</b></span>
              <div class="c-row__main">
                <p class="c-row__title"><a :href="item.url" class="c-stretch">{{ item.title }}</a></p>
                <p class="c-row__meta">活动<template v-if="item.when"> · {{ owWeekday(new Date(item.when)) }} {{ owTime(new Date(item.when)) }}</template><template v-else> · 时间未定</template> · {{ item.note }}</p>
              </div>
            </li>
          </ol>
        </div>
      </div>
      <div v-if="feature" class="c-upcoming">
        <article class="c-feature" data-next-up="tournament" :data-phase="feature.phase">
          <img :src="featureCover()" class="c-feature__img" :class="!feature.cover_image_id && feature.default_cover_image_id ? `c-drift c-drift--${feature.id % 4 + 1}` : undefined" alt="" width="1280" height="720">
          <div class="c-feature__body">
            <span v-if="feature.phase === 'open'" class="c-status c-status--live">报名中</span>
            <span v-else-if="feature.phase === 'upcoming'" class="c-status c-status--info">即将开始报名</span>
            <span v-else-if="feature.phase === 'finished'" class="c-status">已结束</span>
            <span v-else class="c-status">报名已截止</span>
            <h3 class="c-feature__title"><a :href="`/tournaments/${feature.id}/`" class="c-stretch">{{ feature.title }}</a></h3>
            <p class="c-feature__facts">{{ feature.facts }}</p>
          </div>
        </article>
      </div>
    </section>

    <section v-if="news.length" class="l-container l-section" aria-labelledby="home-news">
      <div class="c-sectionhead">
        <h2 id="home-news">新闻</h2>
        <a href="/news/" class="c-btn c-btn--quiet">全部新闻<CIcon name="arrow-right" /></a>
      </div>
      <div class="c-media-grid c-media-grid--3">
        <PostCard v-for="article in news" :key="article.id" :article="article" :summary="true" />
      </div>
    </section>

    <section class="l-container l-section" aria-labelledby="home-teams">
      <div class="c-sectionhead">
        <h2 id="home-teams">战队</h2>
        <a href="/teams/" class="c-btn c-btn--quiet">全部战队<CIcon name="arrow-right" /></a>
      </div>
      <ol class="grid gap-4 md:grid-cols-2">
        <li v-for="(squad, index) in SQUADS" :key="squad.id" class="c-row rounded-lg border border-line shadow-1">
          <span :class="['c-avatar', 'c-avatar--md', 'c-hue-' + ((index % 5) + 1)]" aria-hidden="true">{{ squad.monogram || initial(squad.name) }}</span>
          <div class="c-row__main">
            <h3 class="c-row__title"><a :href="'/teams/#' + squad.id" class="c-stretch">{{ squad.name }}</a></h3>
            <p class="c-row__meta">{{ squad.tagline }}</p>
          </div>
          <span class="c-tag">{{ squad.badge }}</span>
        </li>
      </ol>
    </section>
  </main>
</template>
