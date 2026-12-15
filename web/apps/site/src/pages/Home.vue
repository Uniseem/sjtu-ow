<script setup lang="ts">
import { computed, inject } from "vue"
import type { GetApiPageHomeOut } from "@sjtu-ow/api"
import { coverPlaceholder, heroAvatarByName, heroAvatarPlaceholder } from "@sjtu-ow/shared/pictures"
import CIcon from "@sjtu-ow/ui/CIcon.vue"
import CPagehead from "@sjtu-ow/ui/CPagehead.vue"
import PostCard from "@sjtu-ow/ui/PostCard.vue"
import { imageUrl } from "../media"
import { owMonthNum, owDay, owMd, owTime } from "@sjtu-ow/shared/time"
import { usePageMeta } from "../meta"
import { VIEWER } from "../viewer"

const data = inject<{ title: string; home?: GetApiPageHomeOut; agenda?: { kind: string; title: string; url: string; when: string | null; note: string }[] }>("page-data")
const viewer = inject(VIEWER, { user: null })
usePageMeta(() => ({ title: data?.title ?? "首页" }))

const home = computed(() => data?.home)
const stats = computed(() => home.value?.stats)
const feature = computed(() => home.value?.feature_tournament)
const news = computed(() => (home.value?.news ?? []).filter((item): item is NonNullable<typeof item> => item !== null).slice(0, 3))
const teams = computed(() => home.value?.teams ?? [])
const agenda = computed(() => data?.agenda ?? [])

type HomeSquad = NonNullable<GetApiPageHomeOut["teams"]>[number]
type HomeSquadMember = HomeSquad["roster"][number]

function shortDateTime(iso?: string | null): string {
  if (!iso) return "待定"
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return "待定"
  return `${owMd(d)} ${owTime(d)}`
}

// A squad's line-up on its plate: custom/user avatar first, then first known hero.
function slotHero(member: HomeSquadMember): string {
  if (member.avatar_image_id) return imageUrl(member.avatar_image_id, "fill-288x288")
  for (const name of member.heroes ?? []) {
    const found = heroAvatarByName(name)
    if (found) return found
  }
  if (member.default_avatar_image_id) return imageUrl(member.default_avatar_image_id, "fill-288x288")
  return heroAvatarPlaceholder(member.user_id ?? member.id)
}

// The slot's official position icon (design-next 326).
function slotRole(member: HomeSquadMember): string | null {
  if (member.role === "tank" || member.role === "damage" || member.role === "support") return `c-roleicon--${member.role}`
  return member.role === "flex" ? "c-roleicon--open" : null
}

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
        <h1 id="hero-title" class="c-hero__title"><span>上海交通大学</span><span>守望先锋社区</span></h1>
        <div class="c-hero__actions">
          <a v-if="!viewer.user" href="/accounts/signup/" class="c-btn c-btn--primary">加入社区<CIcon name="arrow-right" /></a>
          <a v-else href="/tournaments/" class="c-btn c-btn--primary">查看活动<CIcon name="arrow-right" /></a>
          <a v-if="stats?.qq_group_url" :href="stats.qq_group_url" class="c-btn c-btn--secondary" rel="noopener" data-quick="qq">加入 QQ 群</a>
          <a v-else href="/members/" class="c-btn c-btn--secondary">成员名录</a>
        </div>
        <dl class="c-stats" aria-label="社区数字">
          <div><dt>注册成员</dt><dd>{{ stats?.member_count ?? 0 }}</dd></div>
          <div><dt>战队</dt><dd>{{ stats?.team_count ?? teams.length }}</dd></div>
          <div v-if="stats?.age" data-figure="age">
            <dt>社区已成立</dt>
            <dd><template v-if="stats.age.years">{{ stats.age.years }} 年 </template>{{ stats.age.days }} 天</dd>
          </div>
        </dl>
      </div>
    </section>

    <section v-if="feature || (viewer.user && agenda.length)" class="l-stage is-night c-wings" aria-labelledby="home-upcoming">
      <div class="l-container">
        <div class="c-sectionhead c-sectionhead--stage">
          <h2 id="home-upcoming">活动</h2>
        </div>
        <div id="slot-my-agenda" data-slot="my-agenda">
          <div v-if="viewer.user && agenda.length" class="c-panel mb-10" data-my-agenda>
            <h3 class="mb-3 font-semibold">我的安排</h3>
            <ol class="c-rows">
              <li v-for="item in agenda" :key="item.url + item.title" class="c-row px-0" data-agenda-item>
                <span v-if="item.when" class="c-date"><small>{{ owMonthNum(new Date(item.when)) }}月</small><b>{{ owDay(new Date(item.when)) }}</b></span>
                <span v-else class="c-date"><small>时间</small><b>未定</b></span>
                <div class="c-row__main">
                  <p class="c-row__title"><a :href="item.url" class="c-stretch">{{ item.title }}</a></p>
                </div>
              </li>
            </ol>
          </div>
        </div>
        <article v-if="feature" class="c-feature" data-next-up="tournament" :data-phase="feature.phase">
          <div class="c-feature__media">
            <img :src="featureCover()" class="c-feature__img" :class="!feature.cover_image_id && feature.default_cover_image_id ? `c-drift c-drift--${feature.id % 4 + 1}` : undefined" alt="" width="1280" height="720">
            <span class="c-feature__badge c-plate" :class="{ 'c-plate--live': feature.phase === 'open' }">
              <template v-if="feature.phase === 'open'">报名中</template>
              <template v-else-if="feature.phase === 'upcoming'">即将开始报名</template>
              <template v-else-if="feature.phase === 'finished'">已结束</template>
              <template v-else>报名已截止</template>
            </span>
          </div>
          <div class="c-feature__body">
            <h3 class="c-feature__title"><a :href="`/tournaments/${feature.id}/`" class="c-stretch">{{ feature.title }}</a></h3>
            <dl class="c-feature__metrics">
              <div><dt>活动时间</dt><dd>{{ shortDateTime(feature.starts_at) }}</dd></div>
              <div v-if="feature.phase === 'upcoming'"><dt>报名开放</dt><dd>{{ shortDateTime(feature.registration_opens_at) }}</dd></div>
              <div v-else><dt>报名截止</dt><dd>{{ shortDateTime(feature.registration_closes_at) }}</dd></div>
              <div><dt>已报人数</dt><dd class="is-accent">{{ feature.signup_count }} 人</dd></div>
            </dl>
            <div class="c-feature__foot">
              <span class="c-btn c-btn--primary" aria-hidden="true">查看详情<CIcon name="arrow-right" /></span>
            </div>
          </div>
        </article>
        <div class="c-stage-more">
          <a href="/tournaments/" class="c-btn c-btn--quiet">全部活动<CIcon name="arrow-right" /></a>
        </div>
      </div>
    </section>

    <section v-if="news.length" class="l-stage" aria-labelledby="home-news">
      <div class="l-container">
        <div class="c-sectionhead c-sectionhead--stage">
          <h2 id="home-news">新闻</h2>
        </div>
        <div class="c-media-grid c-media-grid--3">
          <PostCard v-for="article in news" :key="article.id" :article="article" />
        </div>
        <div class="c-stage-more">
          <a href="/news/" class="c-btn c-btn--secondary">全部新闻<CIcon name="arrow-right" /></a>
        </div>
      </div>
    </section>

    <section v-if="teams.length" class="l-stage is-night" aria-labelledby="home-teams">
      <div class="l-container">
        <div class="c-sectionhead c-sectionhead--stage">
          <h2 id="home-teams">战队</h2>
        </div>
        <ol class="c-squads">
          <li v-for="squad in teams" :key="squad.id" class="c-squad-plate">
            <div class="c-squad-plate__head">
              <h3 class="c-squad-plate__name"><a :href="'/teams/#' + (squad.slug || ('squad-' + squad.id))" class="c-stretch">{{ squad.name }}</a></h3>
              <span v-if="squad.badge" class="c-plate">{{ squad.badge }}</span>
            </div>
            <ul v-if="squad.roster?.length" class="c-squad-plate__roster" aria-hidden="true">
              <li v-for="member in squad.roster" :key="member.id" class="c-squad-plate__slot">
                <img :src="slotHero(member)" alt="" loading="lazy" width="256" height="256">
                <span v-if="slotRole(member)" class="c-squad-plate__role"><span :class="['c-roleicon', slotRole(member)]"></span></span>
              </li>
            </ul>
          </li>
        </ol>
        <div class="c-stage-more">
          <a href="/teams/" class="c-btn c-btn--quiet">全部战队<CIcon name="arrow-right" /></a>
        </div>
      </div>
    </section>
  </main>
</template>
