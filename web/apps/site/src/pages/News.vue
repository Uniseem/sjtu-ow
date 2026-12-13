<script setup lang="ts">
import type { GetApiPageNewsOut as NewsList } from "@sjtu-ow/api"
import { computed, inject } from "vue"
import { useRouter } from "vue-router"
import CPagehead from "@sjtu-ow/ui/CPagehead.vue"
import CPager from "@sjtu-ow/ui/CPager.vue"
import CEmpty from "@sjtu-ow/ui/CEmpty.vue"
import PostCard from "@sjtu-ow/ui/PostCard.vue"
import { usePageMeta } from "../meta"
// The page-data object sheds the previous page's keys on navigation before
// the old component unmounts, so the list falls back to an empty shape.
const data = inject<{ title: string; data?: NewsList; category?: string; page?: number; description?: string }>("page-data")
usePageMeta(() => ({ title: data?.data?.seo_title || data?.title || "新闻", description: data?.description }))

const list = computed(() => data?.data ?? { total: 0, page: 1, page_size: 12, items: [], categories: [], intro_html: "" })
const categories = computed(() => (list.value.categories ?? []).filter((item): item is NonNullable<typeof item> => item !== null))
const articles = computed(() => {
  const items: NewsList["items"] = data?.data?.items ?? []
  return items.filter((item): item is NonNullable<NewsList["items"][number]> => item !== null)
})
// The old pager keeps the category filter (extra_query without page=).
const extraQuery = computed(() => (data?.category ? `category=${encodeURIComponent(data.category)}` : ""))
const intro = computed(() => (list.value.intro_html ?? "").trim())
const router = useRouter()
function navTo(to: string, event: MouseEvent): void {
  if (event.defaultPrevented || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return
  event.preventDefault()
  router.push(to)
}
</script>
<template>
  <main id="main" class="flex-1">
    <header class="c-pagehead c-pagehead--picture">
      <CPagehead section="news" />
      <div class="l-container">
        <div class="c-pagehead__row">
          <div>
            <h1>{{ data?.title ?? "新闻" }}</h1>
            <div v-if="intro" class="c-pagehead__lede" v-html="intro"></div>
          </div>
        </div>
      </div>
    </header>

    <div class="l-container pt-8 pb-16 lg:pt-10 lg:pb-24">
      <!-- Category filter: links, so the list stays a plain GET page (13.7). -->
      <nav class="c-tabs mb-8" aria-label="文章分类">
        <a href="/news/" :aria-current="!data?.category ? 'page' : undefined" @click="navTo('/news/', $event)">全部</a>
        <a v-for="cat in categories" :key="cat.slug" :href="`/news/?category=${cat.slug}`" :aria-current="data?.category === cat.slug ? 'page' : undefined" @click="navTo(`/news/?category=${cat.slug}`, $event)">{{ cat.name }}</a>
      </nav>
      <template v-if="articles.length">
        <h2 class="sr-only">文章列表</h2>
        <div class="c-media-grid c-media-grid--3">
          <PostCard v-for="article in articles" :key="article.id" :article="article" :summary="true" />
        </div>
      </template>
      <CEmpty v-else title="暂无文章" />
      <CPager v-if="articles.length" :page="list.page" :pages="Math.max(1, Math.ceil(list.total / Math.max(1, list.page_size)))" :extra-query="extraQuery" />
    </div>
  </main>
</template>
