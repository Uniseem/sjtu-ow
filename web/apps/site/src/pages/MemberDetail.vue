<script lang="ts">
import type { LoadCtx } from "../router"
import { getApiMembersId } from "@sjtu-ow/api"

export async function load(ctx: LoadCtx) {
  const page = await getApiMembersId(ctx.api, ctx.params.id)
  return { title: page.card.nickname, page }
}
</script>

<script setup lang="ts">
import { computed, inject, onMounted, ref, watch } from "vue"
import { useHead } from "@unhead/vue"
import { imageUrl } from "@sjtu-ow/shared/media"
import { hue } from "@sjtu-ow/shared/initial"
import { heroAvatarPlaceholder } from "@sjtu-ow/shared/pictures"
import { owDate, owDay, owMonthNum } from "@sjtu-ow/shared/time"
import CIcon from "@sjtu-ow/ui/CIcon.vue"
import CRank from "@sjtu-ow/ui/CRank.vue"
import SectionHead from "@sjtu-ow/ui/SectionHead.vue"
import SLink from "../components/SLink.vue"
import { applyImageTone, toneAttr } from "../card-tone"
import { requirePageData } from "../personal"
import { memberPlay, type MemberPage, type PublicGameAccount } from "../member-domain"

const data = requirePageData(inject<{ page: MemberPage }>("page-data"))
const member = computed(() => data.page.card)
const play = computed(() => memberPlay(member.value))
const face = computed(() => member.value.avatar_image_id || member.value.default_avatar_image_id)
const bannerAvatarSrc = computed(() => face.value ? imageUrl(face.value, "fill-400x400") : heroAvatarPlaceholder(member.value.user_id))
const badgeAvatarSrc = computed(() => face.value ? imageUrl(face.value, "fill-288x288") : heroAvatarPlaceholder(member.value.user_id))
const gameAccounts = computed(() => data.page.game_accounts ?? [])
const contacts = computed(() => data.page.contacts ?? [])
const toneKey = computed(() => toneAttr("md", member.value.user_id))
const toneImgRef = ref<HTMLImageElement | null>(null)

function syncTone(): void {
  applyImageTone(toneImgRef.value, toneKey.value, "all")
}

onMounted(syncTone)
watch([bannerAvatarSrc, toneKey], syncTone, { flush: "post" })

const CONTACT_TYPE_LABEL: Record<string, string> = {
  qq: "QQ",
  wechat: "微信",
  phone: "电话",
  other: "其他",
}

function contactLabel(item: { type?: string; type_label?: string }): string {
  return item.type_label || (item.type ? CONTACT_TYPE_LABEL[item.type] : "") || "联系方式"
}

function accountRanks(acc: PublicGameAccount): { code: string; label: string; rank: string }[] {
  const out: { code: string; label: string; rank: string }[] = []
  if (acc.rank_tank && acc.rank_tank !== "未定级") out.push({ code: "tank", label: "坦克", rank: acc.rank_tank })
  if (acc.rank_damage && acc.rank_damage !== "未定级") out.push({ code: "damage", label: "输出", rank: acc.rank_damage })
  if (acc.rank_support && acc.rank_support !== "未定级") out.push({ code: "support", label: "支援", rank: acc.rank_support })
  return out
}

useHead(computed(() => ({ title: member.value.nickname + " · 成员 · SJTU-OW", meta: [{ name: "robots", content: "noindex" }] })))
</script>

<template>
  <main id="main" class="flex-1">
    <header
      :class="['c-stage', 'c-stage--team', 'c-stage--member', `c-tone-hue-${hue(member.user_id)}`]"
      :data-tone="toneKey"
      data-member-head
    >
      <img
        ref="toneImgRef"
        class="c-stage__img c-stage__img--right"
        :src="bannerAvatarSrc"
        alt=""
      >
      <div class="l-container l-container--narrow c-stage__body">
        <nav class="c-crumbs" aria-label="位置">
          <SLink to="/">首页</SLink><span class="c-crumbs__sep">/</span><SLink to="/members/">成员</SLink><span class="c-crumbs__sep">/</span><span>{{ member.nickname }}</span>
        </nav>
        <div class="c-stage__team">
          <span :class="['c-teams__logo', 'c-teams__logo--lg', `c-hue-${hue(member.user_id)}`]">
            <img :src="badgeAvatarSrc" :alt="member.nickname">
          </span>
          <div class="min-w-0">
            <dl v-if="data.page.groups.length" class="c-stage__tags" data-member-groups>
              <div v-for="group in data.page.groups" :key="group.id" class="flex flex-wrap items-center gap-1.5">
                <dt class="c-stage__wanted">{{ group.name }}</dt>
                <dd v-for="(title, index) in group.titles" :key="index" class="c-tag">{{ title }}</dd>
              </div>
            </dl>
            <h1 class="c-stage__title">{{ member.nickname }}</h1>
            <p v-if="member.motto" class="c-stage__lede" data-motto>“{{ member.motto }}”</p>
            <dl class="c-stage__facts" data-member-facts>
              <div v-if="play.roles.length"><dt>常用位置</dt><dd>{{ play.is_flex ? '全能' : play.roles.map(role => role.label).join('、') }}</dd></div>
              <div v-if="play.main_rank"><dt>{{ play.main_rank.role_label }}段位</dt><dd :class="{ 'is-stale': play.main_rank.stale }">{{ play.main_rank.label }}</dd></div>
              <div v-if="data.page.article_count > 0"><dt>文章</dt><dd>{{ data.page.article_count }} 篇</dd></div>
            </dl>
          </div>
        </div>
      </div>
    </header>
    <div class="l-container l-container--narrow pt-10 pb-16 lg:pt-14 lg:pb-24">
      <div class="flex flex-col gap-14">
        <section v-if="data.page.is_owner" :class="[(!member.motto || !member.roles.length) ? 'c-panel' : '', 'flex flex-wrap items-center gap-4']" aria-label="个人主页管理" data-owner-panel>
          <SLink to="/me/" class="c-btn c-btn--secondary c-btn--sm" data-owner-edit><CIcon name="settings" />编辑资料</SLink>
          <p v-if="!member.motto" class="text-sm text-fg-2" data-owner-hint>还没写个人宣言，<SLink to="/me/" class="c-link">写一句</SLink>。</p>
          <p v-if="!member.roles.length" class="text-sm text-fg-2" data-owner-hint>还没选常用位置，<SLink to="/me/" class="c-link">去选</SLink>。</p>
        </section>

        <section aria-labelledby="member-game-accounts" data-member-game-accounts>
          <SectionHead title="游戏 ID" heading-id="member-game-accounts" />
          <ol v-if="gameAccounts.length" class="c-rows">
            <li v-for="acc in gameAccounts" :key="acc.battletag" class="c-row c-row--plain">
              <div class="c-row__main">
                <h3 class="c-row__title font-code">{{ acc.battletag }}</h3>
              </div>
              <div v-if="accountRanks(acc).length" class="flex flex-wrap items-center gap-3">
                <span v-for="item in accountRanks(acc)" :key="item.code" class="c-play">
                  <span class="c-role c-role--main"><CIcon :name="`role-${item.code}`" />{{ item.label }}</span>
                  <CRank :label="item.rank" />
                </span>
              </div>
            </li>
          </ol>
          <p v-else class="text-fg-2">暂未填写游戏 ID。<SLink v-if="data.page.is_owner" to="/me/game-accounts/" class="c-link">去添加</SLink></p>
        </section>

        <section v-if="contacts.length" aria-labelledby="member-contacts" data-member-contacts>
          <SectionHead title="联系方式" heading-id="member-contacts" />
          <ul class="c-rows">
            <li v-for="(item, index) in contacts" :key="index" class="c-row c-row--plain">
              <div class="c-row__main flex flex-wrap items-center gap-3">
                <span class="c-tag">{{ contactLabel(item) }}</span>
                <span class="font-code">{{ item.value }}</span>
              </div>
            </li>
          </ul>
        </section>

        <section v-if="data.page.articles.length" aria-labelledby="member-articles" data-member-articles>
          <SectionHead title="发表的文章" heading-id="member-articles" />
          <ol class="c-rows">
            <li v-for="article in data.page.articles" :key="article.id" class="c-row">
              <time v-if="article.first_published_at" class="c-date" :datetime="article.first_published_at"><small>{{ owMonthNum(new Date(article.first_published_at)) }}月</small><b>{{ owDay(new Date(article.first_published_at)) }}</b></time>
              <div class="c-row__main">
                <h3 class="c-row__title"><SLink :to="'/news/' + article.slug + '/'" class="c-stretch">{{ article.title }}</SLink></h3>
                <p v-if="article.first_published_at" class="c-row__meta font-numeric">{{ owDate(new Date(article.first_published_at)) }}</p>
              </div>
            </li>
          </ol>
        </section>
      </div>
    </div>
  </main>
</template>
