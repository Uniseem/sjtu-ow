import { useHead } from "@unhead/vue"
import { inject } from "vue"
import { useRoute } from "vue-router"
import { imageUrl } from "@sjtu-ow/shared/media"
import { DEFAULT_OG_IMAGE } from "@sjtu-ow/shared/pictures"
import { useViewer } from "./viewer"
import type { PageData } from "./router"

export const SITE_NAME = "SJTU-OW"
export const DEFAULT_SITE_DESCRIPTION =
  "SJTU-OW（上海交通大学守望先锋社区 / 上海交大守望先锋社团）是上海交大《守望先锋》（Overwatch）玩家交流与高校电竞活动平台，汇集交大守望先锋校队战队、教练组、水友赛与高校联赛活动报名、成员名片展示、官方版本资讯与实战攻略。"

export const DEFAULT_SITE_KEYWORDS = [
  "上海交通大学守望先锋",
  "上海交大守望先锋",
  "交大守望先锋",
  "SJTU-OW",
  "SJTU Overwatch",
  "上海交通大学守望先锋社区",
  "上海交大守望先锋社团",
  "交大OW",
  "上海交通大学电竞",
  "上海交大电竞",
  "高校守望先锋",
  "守望先锋校队",
  "守望先锋",
  "Overwatch",
].join(", ")

export function documentTitle(title: string | undefined | null): string {
  const text = (title ?? "").trim()
  return !text || text === SITE_NAME ? SITE_NAME : `${text} · ${SITE_NAME}`
}

export type PageMeta = {
  title: string
  description?: string | null
  imageId?: number | null
  keywords?: string | null
}

export function privateDocument(path: string): boolean {
  return /^\/(me|accounts|letters|admin|unsubscribe)(\/|$)/.test(path)
}

function buildStructuredData(meta: PageMeta, cleanPath: string, canonical: string, originHref: string, description: string, image?: string): string {
  const isArticle = /^\/news\/[^/]+\/$/.test(cleanPath)
  const orgId = `${originHref}/#organization`
  const siteId = `${originHref}/#website`
  const graph: Record<string, unknown>[] = [
    {
      "@type": "Organization",
      "@id": orgId,
      name: "SJTU-OW 上海交通大学守望先锋社区",
      alternateName: ["上海交大守望先锋", "交大守望先锋", "上海交通大学守望先锋社团", "SJTU-OW", "SJTU Overwatch", "交大OW"],
      url: `${originHref}/`,
      description: DEFAULT_SITE_DESCRIPTION,
    },
    {
      "@type": "WebSite",
      "@id": siteId,
      name: "SJTU-OW 上海交通大学守望先锋社区",
      alternateName: ["上海交大守望先锋", "交大守望先锋", "SJTU Overwatch"],
      url: `${originHref}/`,
      inLanguage: "zh-CN",
      publisher: { "@id": orgId },
    },
  ]
  if (isArticle) {
    graph.push({
      "@type": "NewsArticle",
      headline: meta.title || SITE_NAME,
      description,
      url: canonical,
      mainEntityOfPage: canonical,
      inLanguage: "zh-CN",
      ...(image ? { image: [image] } : {}),
      publisher: { "@id": orgId },
    })
  } else if (cleanPath !== "/") {
    graph.push({
      "@type": "BreadcrumbList",
      itemListElement: [
        { "@type": "ListItem", position: 1, name: "上海交通大学守望先锋社区", item: `${originHref}/` },
        { "@type": "ListItem", position: 2, name: meta.title || SITE_NAME, item: canonical },
      ],
    })
  }
  return JSON.stringify({ "@context": "https://schema.org", "@graph": graph }).replaceAll("<", "\\u003c")
}

export function pageHead(meta: PageMeta, path: string, site?: { url: string; description: string; default_share_image_id: number | null }) {
  const cleanPath = path.split(/[?#]/)[0] || "/"
  const isPrivate = privateDocument(cleanPath)
  const description = meta.description?.trim() || site?.description?.trim() || DEFAULT_SITE_DESCRIPTION
  const keywords = meta.keywords?.trim()
    ? `${meta.keywords.trim()}, ${DEFAULT_SITE_KEYWORDS}`
    : DEFAULT_SITE_KEYWORDS

  // SITE_URL is supplied by Go, never inferred from an untrusted Host header.
  let canonical: string | undefined
  let originHref: string | undefined
  try {
    const origin = new URL(site?.url ?? "")
    if (origin.protocol === "https:" || origin.protocol === "http:") {
      originHref = origin.origin
      canonical = new URL(cleanPath, origin).href
    }
  } catch {
    /* A mock without public settings has no canonical URL. */
  }

  const imageId = meta.imageId || site?.default_share_image_id
  const image = canonical
    ? (imageId ? new URL(imageUrl(imageId, "fill-1200x630"), canonical).href : new URL(DEFAULT_OG_IMAGE, canonical).href)
    : undefined
  const ogType = /^\/news\/[^/]+\/$/.test(cleanPath) ? "article" : "website"
  const fullTitle = documentTitle(meta.title)

  return {
    title: fullTitle,
    link: canonical ? [{ rel: "canonical", href: canonical }] : [],
    meta: [
      { name: "description", content: description },
      ...(!isPrivate ? [{ name: "keywords", content: keywords }] : []),
      { property: "og:type", content: ogType },
      { property: "og:locale", content: "zh_CN" },
      { property: "og:title", content: meta.title || SITE_NAME },
      { property: "og:description", content: description },
      { property: "og:site_name", content: "SJTU-OW 上海交通大学守望先锋社区" },
      ...(canonical ? [{ property: "og:url", content: canonical }] : []),
      ...(image ? [{ property: "og:image", content: image }] : []),
      { name: "twitter:card", content: image ? "summary_large_image" : "summary" },
      { name: "twitter:title", content: fullTitle },
      { name: "twitter:description", content: description },
      ...(image ? [{ name: "twitter:image", content: image }] : []),
      ...(isPrivate ? [{ name: "robots", content: "noindex" }] : []),
    ],
    script: (!isPrivate && canonical && originHref)
      ? [{ type: "application/ld+json", innerHTML: buildStructuredData(meta, cleanPath, canonical, originHref, description, image) }]
      : [],
  }
}

function record(value: unknown): Record<string, unknown> {
  return value !== null && typeof value === "object" ? (value as Record<string, unknown>) : {}
}

/** Defaults for pages that still declare their precise legacy title themselves. */
export function useDocumentMeta() {
  const route = useRoute()
  const viewer = useViewer()
  const data = inject<PageData>("page-data")
  useHead(() => {
    const page = record(data?.page)
    const subject = record(data?.article ?? page.tournament ?? page)
    const cover = subject.cover_image_id ?? page.default_cover_image_id
    const head = pageHead({
      title: data?.title ?? SITE_NAME,
      description: String(data?.description ?? subject.search_description ?? subject.summary ?? ""),
      imageId: typeof cover === "number" ? cover : undefined,
    }, route.path, viewer.site)
    return { link: head.link, meta: head.meta, script: head.script }
  })
}

export function usePageMeta(meta: () => PageMeta) {
  const route = useRoute()
  const viewer = useViewer()
  useHead(() => pageHead(meta(), route.path, viewer.site))
}
