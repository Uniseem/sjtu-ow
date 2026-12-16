<script lang="ts">
import type { LoadCtx } from "../router"
import { getApiPageSlug, getApiAdminPagesId, type GetApiPageSlugOut } from "@sjtu-ow/api"

// content/templates/content/standard_page.html: /about/, /terms/, /privacy/
// and any other page an editor made under the home page (/<slug>/). Go's 404
// (missing or not live) goes through untouched: the router paints the 404 page.
export async function load(ctx: LoadCtx) {
  if (ctx.url.startsWith('/admin/pages/')) {
    const draft = await getApiAdminPagesId(ctx.api, ctx.params.id!)
    const page: GetApiPageSlugOut = { slug: draft.page.slug, title: draft.draft.title, body_html: draft.body_html, seo_title: draft.draft.seo_title, search_description: draft.draft.search_description, last_published_at: draft.page.last_published_at }
    return { title: page.seo_title || page.title, page }
  }
  const slug = ctx.params.slug ?? new URL(ctx.url, "http://site").pathname.split("/").filter(Boolean)[0]
  const page: GetApiPageSlugOut = await getApiPageSlug(ctx.api, slug)
  return { title: page.seo_title || page.title, page }
}
</script>
<script setup lang="ts">
import { computed, inject } from "vue"
import { owDate, owISO } from "@sjtu-ow/shared/time"
import BackToTop from "../components/BackToTop.vue"
import { usePageMeta } from "../meta"

const data = inject<{ title: string; page: GetApiPageSlugOut }>("page-data")
const page = computed(() => data?.page)
const updated = computed(() => (page.value?.last_published_at ? new Date(page.value.last_published_at) : null))
// The three about pages switch with one row of links.
const tabs = [
  { href: "/about/", title: "关于站点" },
  { href: "/terms/", title: "用户协议" },
  { href: "/privacy/", title: "隐私政策" },
]
usePageMeta(() => ({ title: data?.title ?? "", description: page.value?.search_description }))
</script>
<template>
  <main id="main" class="flex-1">
    <template v-if="page">
      <header class="c-pagehead">
        <div class="l-container l-container--narrow">
          <nav class="c-tabs" aria-label="关于本站">
            <a v-for="tab in tabs" :key="tab.href" :href="tab.href" :aria-current="`/${page.slug}/` === tab.href ? 'page' : undefined">{{ tab.title }}</a>
          </nav>
          <h1 class="c-article__title">{{ page.title }}</h1>
          <p v-if="updated" class="c-article__meta">最后更新 <time class="font-numeric" :datetime="owISO(updated)">{{ owDate(updated) }}</time></p>
        </div>
      </header>
      <div class="c-curtain">
        <div class="l-container l-container--narrow c-sheetwrap">
          <article class="c-article c-sheet">
            <!-- Go's Markdown renderer cleans body_html (content/markdown, I8). -->
            <div class="c-prose" v-html="page.body_html"></div>
          </article>
        </div>
      </div>
      <BackToTop />
    </template>
  </main>
</template>
