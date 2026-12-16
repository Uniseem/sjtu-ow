<script lang="ts">
import type { LoadCtx } from "../router"
import { getApiMembersId } from "@sjtu-ow/api"

export async function load(ctx: LoadCtx) {
  const page = await getApiMembersId(ctx.api, ctx.params.id)
  return { title: page.card.nickname, page }
}
</script>

<script setup lang="ts">
import { computed, inject, onBeforeUnmount, ref } from "vue"
import { useHead } from "@unhead/vue"
import { imageUrl } from "@sjtu-ow/shared/media"
import { heroAvatarByName, heroAvatarPlaceholder, heroBanner, heroEntry } from "@sjtu-ow/shared/pictures"
import { owDate, owDay, owMonthNum } from "@sjtu-ow/shared/time"
import CIcon from "@sjtu-ow/ui/CIcon.vue"
import CRankEmblem from "@sjtu-ow/ui/CRankEmblem.vue"
import SectionHead from "@sjtu-ow/ui/SectionHead.vue"
import SLink from "../components/SLink.vue"
import { copyToClipboard } from "../clipboard"
import { requirePageData } from "../personal"
import { memberPlay, type MemberPage, type PublicGameAccount } from "../member-domain"
import { toast } from "../toasts"

const data = requirePageData(inject<{ page: MemberPage }>("page-data"))
const member = computed(() => data.page.card)
const play = computed(() => memberPlay(member.value))
const face = computed(() => member.value.avatar_image_id || member.value.default_avatar_image_id)
const iconSrc = computed(() => face.value ? imageUrl(face.value, "fill-288x288") : heroAvatarPlaceholder(member.value.user_id))
const gameAccounts = computed(() => data.page.game_accounts ?? [])
const contacts = computed(() => data.page.contacts ?? [])
const signatureHeroes = computed(() =>
  (member.value.heroes ?? []).slice(0, 3).map((name) => {
    const found = heroEntry(name)
    return {
      name: found?.name ?? name,
      role: found?.role ?? null,
      avatar: found?.avatar ?? heroAvatarByName(name),
    }
  }),
)

// The career strip (design-next 326): every position, chosen or not, with
// its official emblem; a chosen one is lit, the main one marked.
type RoleCode = "tank" | "damage" | "support"
const CAREER_ROLES: { code: RoleCode; label: string }[] = [
  { code: "tank", label: "坦克" },
  { code: "damage", label: "输出" },
  { code: "support", label: "支援" },
]
const career = computed(() => CAREER_ROLES.map((role) => {
  const slot = member.value.ranks?.[role.code]
  const chosen = play.value.roles.find((item) => item.code === role.code)
  return {
    ...role,
    chosen: Boolean(chosen),
    main: Boolean(chosen?.main),
    label_rank: slot?.label && slot.label !== "未定级" ? slot.label : "",
    stale: Boolean(slot?.is_expired),
  }
}))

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

const copiedKey = ref("")
let copiedTimer: ReturnType<typeof setTimeout> | null = null

async function copyEntry(value: string, key: string, label: string): Promise<void> {
  const ok = await copyToClipboard(value)
  if (!ok) {
    toast("复制失败，请手动选择复制", "error", "member-copy")
    return
  }
  copiedKey.value = key
  if (copiedTimer) clearTimeout(copiedTimer)
  copiedTimer = setTimeout(() => {
    if (copiedKey.value === key) copiedKey.value = ""
    copiedTimer = null
  }, 1800)
  toast(`已复制${label}：${value}`, "success", "member-copy")
}

onBeforeUnmount(() => {
  if (copiedTimer) clearTimeout(copiedTimer)
})

useHead(computed(() => ({ title: member.value.nickname + " · 成员 · SJTU-OW", meta: [{ name: "robots", content: "noindex" }] })))
</script>

<template>
  <main id="main" class="flex-1">
    <header class="c-career is-night" data-member-head>
      <img class="c-career__art" :src="heroBanner(member.user_id, member.namecard)" alt="" width="1200" height="351">
      <div class="l-container l-container--narrow c-career__body">
        <nav class="c-crumbs" aria-label="位置">
          <SLink to="/">首页</SLink><span class="c-crumbs__sep">/</span><SLink to="/members/">成员</SLink><span class="c-crumbs__sep">/</span><span>{{ member.nickname }}</span>
        </nav>
        <div class="c-career__id">
          <span class="c-career__icon"><img :src="iconSrc" :alt="member.nickname" width="288" height="288"></span>
          <div class="min-w-0">
            <dl v-if="data.page.groups.length" class="c-career__groups" data-member-groups>
              <div v-for="group in data.page.groups" :key="group.id" class="c-career__group">
                <dt>{{ group.name }}</dt>
                <dd v-for="(title, index) in group.titles" :key="index" class="c-plate c-plate--live">{{ title }}</dd>
              </div>
            </dl>
            <h1 class="c-career__name">{{ member.nickname }}</h1>
            <p v-if="member.motto" class="c-career__motto" data-motto>“{{ member.motto }}”</p>
          </div>
        </div>
        <dl class="c-career__ranks" data-member-facts>
          <div v-for="role in career" :key="role.code" :class="['c-career__rank', { 'is-chosen': role.chosen || Boolean(role.label_rank), 'is-main': role.main }]">
            <dt><span :class="['c-roleicon', `c-roleicon--${role.code}`]" aria-hidden="true"></span>{{ role.label }}<span v-if="role.main" class="c-career__main">主位置</span></dt>
            <dd><CRankEmblem :label="role.label_rank" :stale="role.stale" large /></dd>
          </div>
          <div v-if="data.page.article_count > 0" class="c-career__rank c-career__rank--fact">
            <dt>文章</dt>
            <dd><b>{{ data.page.article_count }}</b> 篇</dd>
          </div>
        </dl>
      </div>
    </header>
    <div class="c-curtain">
      <div class="l-container l-container--narrow pt-14 pb-20 lg:pt-20 lg:pb-24">
      <div class="flex flex-col gap-14">
        <section v-if="data.page.is_owner" :class="[(!member.motto || !member.roles.length) ? 'c-panel' : '', 'flex flex-wrap items-center gap-4']" aria-label="个人主页管理" data-owner-panel>
          <SLink to="/me/" class="c-btn c-btn--secondary c-btn--sm" data-owner-edit><CIcon name="settings" />编辑资料</SLink>
          <p v-if="!member.motto" class="text-sm text-fg-2" data-owner-hint>还没写个人宣言，<SLink to="/me/" class="c-link">写一句</SLink>。</p>
          <p v-if="!member.roles.length" class="text-sm text-fg-2" data-owner-hint>还没选常用位置，<SLink to="/me/" class="c-link">去选</SLink>。</p>
        </section>

        <section v-if="signatureHeroes.length" aria-labelledby="member-heroes" data-member-heroes>
          <SectionHead title="常用英雄" heading-id="member-heroes" />
          <ul class="c-member-heroes">
            <li v-for="hero in signatureHeroes" :key="hero.name" class="c-member-hero" :class="hero.role ? `is-role-${hero.role}` : ''">
              <span v-if="hero.avatar" class="c-member-hero__avatar">
                <img :src="hero.avatar" :alt="hero.name" width="96" height="96" loading="lazy" decoding="async">
              </span>
              <span class="c-member-hero__meta">
                <span v-if="hero.role" :class="['c-roleicon', `c-roleicon--${hero.role}`]" aria-hidden="true"></span>
                <span class="c-member-hero__name">{{ hero.name }}</span>
              </span>
            </li>
          </ul>
        </section>

        <section aria-labelledby="member-game-accounts" data-member-game-accounts>
          <SectionHead title="游戏 ID" heading-id="member-game-accounts" />
          <ol v-if="gameAccounts.length" class="c-rows">
            <li v-for="acc in gameAccounts" :key="acc.battletag" class="c-row c-row--plain">
              <div class="c-row__main flex flex-wrap items-center justify-between gap-x-4 gap-y-2">
                <h3 class="c-row__title font-code">{{ acc.battletag }}</h3>
                <div v-if="accountRanks(acc).length" class="flex flex-wrap items-center gap-3">
                  <span v-for="item in accountRanks(acc)" :key="item.code" class="c-account-rank" :title="item.label">
                    <span :class="['c-roleicon', `c-roleicon--${item.code}`]" aria-hidden="true"></span><span class="sr-only">{{ item.label }}</span>
                    <CRankEmblem :label="item.rank" />
                  </span>
                </div>
              </div>
              <button
                type="button"
                class="c-btn c-btn--secondary c-btn--sm c-copy-btn"
                :class="{ 'is-copied': copiedKey === `acc:${acc.battletag}` }"
                :aria-label="`复制游戏 ID ${acc.battletag}`"
                data-copy-game-id
                @click="copyEntry(acc.battletag, `acc:${acc.battletag}`, '游戏 ID')"
              >
                <CIcon :name="copiedKey === `acc:${acc.battletag}` ? 'check' : 'copy'" />
                <span>{{ copiedKey === `acc:${acc.battletag}` ? "已复制" : "复制" }}</span>
              </button>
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
              <button
                type="button"
                class="c-btn c-btn--secondary c-btn--sm c-copy-btn"
                :class="{ 'is-copied': copiedKey === `contact:${index}` }"
                :aria-label="`复制${contactLabel(item)} ${item.value}`"
                data-copy-contact
                @click="copyEntry(item.value, `contact:${index}`, contactLabel(item))"
              >
                <CIcon :name="copiedKey === `contact:${index}` ? 'check' : 'copy'" />
                <span>{{ copiedKey === `contact:${index}` ? "已复制" : "复制" }}</span>
              </button>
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
    </div>
  </main>
</template>
