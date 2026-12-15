<script lang="ts">
import {
  type GetApiPageNewsSlugOut as ArticleDetail,
  getApiPageNewsSlug,
  getApiAdminArticlesIdPreviewPage,
} from "@sjtu-ow/api"
import type { LoadCtx } from "../router"

export async function load(ctx: LoadCtx) {
  const article: ArticleDetail = ctx.url.startsWith("/admin/articles/")
    ? await getApiAdminArticlesIdPreviewPage(ctx.api, ctx.params.id!)
    : await getApiPageNewsSlug(ctx.api, ctx.params.slug!)
  return {
    title: article.seo_title || article.title,
    description: article.search_description || article.summary,
    article,
  }
}
</script>
<script setup lang="ts">
import { computed, inject } from "vue"
import CAvatar from "@sjtu-ow/ui/CAvatar.vue"
import CIcon from "@sjtu-ow/ui/CIcon.vue"
import CTournamentCard from "@sjtu-ow/ui/CTournamentCard.vue"
import CStageCarousel from "@sjtu-ow/ui/CStageCarousel.vue"
import PostCard from "@sjtu-ow/ui/PostCard.vue"
import BackToTop from "../components/BackToTop.vue"
import { imageUrl } from "@sjtu-ow/shared/media"
import { coverPlaceholder, heroAvatarPlaceholder, heroBanner, sectionCarousel } from "@sjtu-ow/shared/pictures"
import { owDate, owISO, owMd } from "@sjtu-ow/shared/time"
import { usePageMeta } from "../meta"

const data = inject<{
  title?: string
  description?: string
  article?: ArticleDetail
}>("page-data")
usePageMeta(() => ({ title: data?.title ?? "文章", description: data?.description }))

const article = computed(() => data?.article)
const categoryHref = computed(() => (article.value?.category_slug ? `/news/?category=${article.value.category_slug}` : "/news/"))
const updated = computed(() => {
  const first = article.value?.first_published_at
  const last = article.value?.last_published_at
  if (!first || !last) return null
  return (new Date(last).getTime() - new Date(first).getTime()) / 86400000 > 1 ? new Date(last) : null
})
const toc = computed(() => {
  const headings = (article.value?.headings ?? []).filter((heading): heading is NonNullable<typeof heading> => heading !== null)
  return headings.length >= 3 ? headings : []
})

function coverSrc(): string {
  const { cover_image_id: cover, default_cover_image_id: pool, id } = article.value ?? { id: 0 }
  if (cover) return imageUrl(cover, "fill-2400x1200")
  if (pool) return imageUrl(pool, "fill-2400x1200")
  return coverPlaceholder(id)
}

// An article without a picture of its own gets the news section's carousel.
const hasCover = computed(() => Boolean(article.value?.cover_image_id || article.value?.default_cover_image_id))
const coverSlides = sectionCarousel("news")
const coverClass = computed(() =>
  (!article.value || article.value.cover_image_id || !article.value.default_cover_image_id)
    ? "c-cover__img"
    : ["c-cover__img", "c-drift", `c-drift--${article.value.id % 4 + 1}`],
)

const related = computed(() => (article.value?.related ?? []).filter((item): item is NonNullable<typeof item> => item !== null))
</script>
<template>
  <main v-if="article" id="main" class="flex-1">
    <header class="c-cover">
      <img v-if="hasCover" :src="coverSrc()" :class="coverClass" alt="" width="2400" height="1200">
      <CStageCarousel v-else :slides="coverSlides" />
      <div class="c-cover__body">
        <nav class="c-crumbs" aria-label="位置">
          <a href="/">首页</a><span class="c-crumbs__sep">/</span>
          <a href="/news/">新闻</a><span class="c-crumbs__sep">/</span>
          <a :href="categoryHref">{{ article.category_name }}</a>
        </nav>
        <p><a :href="categoryHref" class="c-tag c-tag--accent">{{ article.category_name }}</a></p>
        <h1 class="c-cover__title">{{ article.title }}</h1>
        <p v-if="article.summary" class="c-cover__summary">{{ article.summary }}</p>
        <ul class="c-cover__facts c-article__meta" aria-label="文章信息">
          <li>
            <CAvatar :person="{ id: article.author?.user_id, nickname: article.author?.nickname ?? article.author_name, is_active: article.author?.is_active, avatar_image_id: article.author?.avatar_image_id, default_avatar_url: article.author?.user_id ? heroAvatarPlaceholder(article.author.user_id) : undefined }" size="xs" plain />
            <span class="c-article__author">{{ article.author?.nickname ?? article.author_name }}</span>
          </li>
          <li v-if="article.first_published_at">
            <CIcon name="calendar" />
            <time class="font-numeric" :datetime="owISO(new Date(article.first_published_at))">{{ owDate(new Date(article.first_published_at)) }}</time>
          </li>
          <li v-if="updated">
            <CIcon name="edit" />更新于
            <time class="font-numeric" :datetime="owISO(updated)">{{ owMd(updated) }}</time>
          </li>
          <li>
            <CIcon name="clock" />约 <span class="font-numeric">{{ article.reading_time }}</span> 分钟
          </li>
          <li>
            <CIcon name="text" /><span class="font-numeric">{{ article.char_count }}</span> 字
          </li>
        </ul>
      </div>
    </header>

    <div class="c-curtain">
      <div class="c-reading" :class="{ 'c-reading--toc': toc.length }">
      <template v-if="toc.length">
        <details class="c-toc c-toc--fold">
          <summary><CIcon name="list" />目录</summary>
          <ol class="c-toc__list">
            <li v-for="heading in toc" :key="heading.id" :class="`c-toc__item c-toc__item--h${heading.level}`"><a :href="`#${heading.id}`">{{ heading.text }}</a></li>
          </ol>
        </details>
        <nav class="c-toc c-toc--side" aria-label="目录">
          <p class="c-toc__head">目录</p>
          <ol class="c-toc__list">
            <li v-for="heading in toc" :key="heading.id" :class="`c-toc__item c-toc__item--h${heading.level}`"><a :href="`#${heading.id}`">{{ heading.text }}</a></li>
          </ol>
        </nav>
      </template>
      <article class="c-article">
        <!-- Go's Markdown renderer cleans body_html (content/markdown, I8). -->
        <div class="c-prose" v-html="article.body_html"></div>

        <aside v-if="article.author" class="c-author c-namecard c-namecard--author" aria-label="作者">
          <img class="c-namecard__art" :src="heroBanner(article.author.user_id || 0, article.author.namecard)" alt="" width="1200" height="351" loading="lazy">
          <span class="c-namecard__icon"><CAvatar :person="{ id: article.author.user_id, nickname: article.author.nickname, is_active: article.author.is_active, avatar_image_id: article.author.avatar_image_id, default_avatar_url: article.author.user_id ? heroAvatarPlaceholder(article.author.user_id) : undefined }" size="lg" plain /></span>
          <div class="c-namecard__id">
            <p class="c-namecard__title">作者<span v-if="article.author_article_count" class="c-author__meta"><span class="font-numeric">{{ article.author_article_count }}</span> 篇文章</span></p>
            <p class="c-author__name">
              <a v-if="article.author.user_id" :href="`/members/${article.author.user_id}/`" class="c-namecard__name c-stretch">{{ article.author.nickname }}</a>
              <span v-else class="c-namecard__name">{{ article.author.nickname }}</span>
            </p>
            <p v-if="article.author.motto" class="c-author__motto">“{{ article.author.motto }}”</p>
          </div>
        </aside>

        <section v-if="article.tournament" class="c-article__part" aria-labelledby="article-tournament">
          <h2 id="article-tournament" class="c-article__parthead">关联活动</h2>
          <div class="c-media-grid">
            <CTournamentCard :tournament="article.tournament" />
          </div>
        </section>

        <nav v-if="article.older || article.newer" class="c-sequel" aria-label="上一篇和下一篇">
          <a v-if="article.older" :href="`/news/${article.older.slug}/`" class="c-sequel__item">
            <span class="c-sequel__dir"><CIcon name="arrow-left" />上一篇</span>
            <span class="c-sequel__title">{{ article.older.title }}</span>
          </a>
          <span v-else></span>
          <a v-if="article.newer" :href="`/news/${article.newer.slug}/`" class="c-sequel__item c-sequel__item--next">
            <span class="c-sequel__dir">下一篇<CIcon name="arrow-right" /></span>
            <span class="c-sequel__title">{{ article.newer.title }}</span>
          </a>
        </nav>
      </article>
    </div>

    <section v-if="related.length" class="l-container c-article__more" aria-labelledby="article-related">
      <div class="c-sectionhead">
        <h2 id="article-related">{{ article.category_name }}的更多文章</h2>
        <a :href="categoryHref" class="c-btn c-btn--quiet">全部<CIcon name="arrow-right" /></a>
      </div>
      <div class="c-media-grid c-media-grid--3">
        <PostCard v-for="item in related" :key="item.id" :article="item" />
      </div>
    </section>
    </div>
    <BackToTop />
  </main>
</template>
