export type Section = "home" | "news" | "tournaments" | "teams" | "members"

// All 55 official Overwatch 1:1 hero portraits pre-downloaded locally under /assets/ow/avatars/.
export const HERO_SLUGS = [
  "ana", "anran", "ashe", "baptiste", "bastion", "brigitte", "cassidy", "dmon",
  "doctrine", "domina", "doomfist", "dva", "echo", "emre", "freja", "genji",
  "hanzo", "hazard", "hudson", "illari", "jetpackcat", "junker-queen", "junkrat", "juno",
  "kiriko", "lifeweaver", "lucio", "mauga", "mei", "mercy", "mizuki", "moira",
  "orisa", "pharah", "ramattra", "reaper", "reinhardt", "roadhog", "shion", "sierra",
  "sigma", "sojourn", "soldier-76", "sombra", "symmetra", "torbjorn", "tracer", "vendetta",
  "venture", "widowmaker", "winston", "wrecking-ball", "wuyang", "zarya", "zenyatta",
] as const

export type HeroSlug = (typeof HERO_SLUGS)[number]

const HERO_NAME_MAP: Record<string, HeroSlug> = {
  "安娜": "ana",
  "安燃": "anran",
  "艾什": "ashe",
  "巴蒂斯特": "baptiste",
  "堡垒": "bastion",
  "布丽吉塔": "brigitte",
  "布里吉塔": "brigitte",
  "卡西迪": "cassidy",
  "D.Mon": "dmon",
  "血律": "doctrine",
  "金驭": "domina",
  "末日铁拳": "doomfist",
  "D.Va": "dva",
  "D.VA": "dva",
  "回声": "echo",
  "埃姆雷": "emre",
  "弗蕾娅": "freja",
  "源氏": "genji",
  "半藏": "hanzo",
  "骇灾": "hazard",
  "哈德逊": "hudson",
  "伊拉锐": "illari",
  "飞天猫": "jetpackcat",
  "渣客女王": "junker-queen",
  "狂鼠": "junkrat",
  "朱诺": "juno",
  "雾子": "kiriko",
  "生命之梭": "lifeweaver",
  "卢西奥": "lucio",
  "毛加": "mauga",
  "美": "mei",
  "天使": "mercy",
  "瑞稀": "mizuki",
  "莫伊拉": "moira",
  "奥丽莎": "orisa",
  "法老之鹰": "pharah",
  "拉玛刹": "ramattra",
  "死神": "reaper",
  "莱因哈特": "reinhardt",
  "路霸": "roadhog",
  "死怨": "shion",
  "西拉": "sierra",
  "西格玛": "sigma",
  "索杰恩": "sojourn",
  "士兵：76": "soldier-76",
  "士兵76": "soldier-76",
  "黑影": "sombra",
  "秩序之光": "symmetra",
  "托比昂": "torbjorn",
  "猎空": "tracer",
  "斩仇": "vendetta",
  "探奇": "venture",
  "黑百合": "widowmaker",
  "温斯顿": "winston",
  "破坏球": "wrecking-ball",
  "无漾": "wuyang",
  "查莉娅": "zarya",
  "禅雅塔": "zenyatta",
}

export const OFFICIAL_POSTER_COUNT = 24

export function heroAvatarPlaceholder(id: number): string {
  const n = Math.abs(Math.trunc(id))
  const idx = (n * 7 + 3) % HERO_SLUGS.length
  return `/assets/ow/avatars/${HERO_SLUGS[idx]}.webp`
}

export function heroSlugByName(name?: string | null): HeroSlug | null {
  if (!name) return null
  return HERO_NAME_MAP[name.trim()] ?? null
}

export function heroAvatarByName(name?: string | null): string | null {
  const slug = heroSlugByName(name)
  return slug ? `/assets/ow/avatars/${slug}.webp` : null
}

export type HeroRole = "tank" | "damage" | "support"

export type HeroRosterEntry = {
  slug: HeroSlug
  name: string
  role: HeroRole
  avatar: string
}

export const HERO_ROLE_GROUPS: readonly { code: HeroRole; label: string }[] = [
  { code: "tank", label: "坦克" },
  { code: "damage", label: "输出" },
  { code: "support", label: "支援" },
] as const

const HERO_ROSTER_SEED: readonly [HeroSlug, string, HeroRole][] = [
  // Tank (15)
  ["dmon", "D.Mon", "tank"],
  ["domina", "金驭", "tank"],
  ["doomfist", "末日铁拳", "tank"],
  ["dva", "D.Va", "tank"],
  ["hazard", "骇灾", "tank"],
  ["junker-queen", "渣客女王", "tank"],
  ["mauga", "毛加", "tank"],
  ["orisa", "奥丽莎", "tank"],
  ["ramattra", "拉玛刹", "tank"],
  ["reinhardt", "莱因哈特", "tank"],
  ["roadhog", "路霸", "tank"],
  ["sigma", "西格玛", "tank"],
  ["winston", "温斯顿", "tank"],
  ["wrecking-ball", "破坏球", "tank"],
  ["zarya", "查莉娅", "tank"],
  // Damage (25)
  ["anran", "安燃", "damage"],
  ["ashe", "艾什", "damage"],
  ["bastion", "堡垒", "damage"],
  ["cassidy", "卡西迪", "damage"],
  ["doctrine", "血律", "damage"],
  ["echo", "回声", "damage"],
  ["emre", "埃姆雷", "damage"],
  ["freja", "弗蕾娅", "damage"],
  ["genji", "源氏", "damage"],
  ["hanzo", "半藏", "damage"],
  ["hudson", "哈德逊", "damage"],
  ["junkrat", "狂鼠", "damage"],
  ["mei", "美", "damage"],
  ["pharah", "法老之鹰", "damage"],
  ["reaper", "死神", "damage"],
  ["shion", "死怨", "damage"],
  ["sojourn", "索杰恩", "damage"],
  ["soldier-76", "士兵：76", "damage"],
  ["sombra", "黑影", "damage"],
  ["symmetra", "秩序之光", "damage"],
  ["torbjorn", "托比昂", "damage"],
  ["tracer", "猎空", "damage"],
  ["vendetta", "斩仇", "damage"],
  ["venture", "探奇", "damage"],
  ["widowmaker", "黑百合", "damage"],
  // Support (15)
  ["ana", "安娜", "support"],
  ["baptiste", "巴蒂斯特", "support"],
  ["brigitte", "布丽吉塔", "support"],
  ["illari", "伊拉锐", "support"],
  ["jetpackcat", "飞天猫", "support"],
  ["juno", "朱诺", "support"],
  ["kiriko", "雾子", "support"],
  ["lifeweaver", "生命之梭", "support"],
  ["lucio", "卢西奥", "support"],
  ["mercy", "天使", "support"],
  ["mizuki", "瑞稀", "support"],
  ["moira", "莫伊拉", "support"],
  ["sierra", "西拉", "support"],
  ["wuyang", "无漾", "support"],
  ["zenyatta", "禅雅塔", "support"],
] as const

export const HERO_ROSTER: readonly HeroRosterEntry[] = HERO_ROSTER_SEED.map(([slug, name, role]) => ({
  slug,
  name,
  role,
  avatar: `/assets/ow/avatars/${slug}.webp`,
}))

const HERO_BY_SLUG: ReadonlyMap<string, HeroRosterEntry> = new Map(
  HERO_ROSTER.map((entry) => [entry.slug, entry]),
)

export function heroEntry(raw?: string | null): HeroRosterEntry | null {
  const text = (raw ?? "").trim()
  if (!text) return null
  const direct = HERO_BY_SLUG.get(text.toLowerCase())
  if (direct) return direct
  const slug = heroSlugByName(text)
  return slug ? (HERO_BY_SLUG.get(slug) ?? null) : null
}

export function normalizeHeroList(raw: unknown, max = 3): string[] {
  if (!Array.isArray(raw)) return []
  const out: string[] = []
  for (const item of raw) {
    if (typeof item !== "string") continue
    const found = heroEntry(item)
    const name = found ? found.name : item.trim()
    if (!name || out.includes(name)) continue
    out.push(name)
    if (out.length >= max) break
  }
  return out
}

export function coverPlaceholder(id: number, kind: "article" | "tournament" = "article"): string {
  const n = Math.abs(Math.trunc(id))
  // 326: events use the official posters too, on a different stride from
  // articles so an event and an article with the same id rarely match.
  const slot = kind === "tournament" ? ((n * 7 + 11) % OFFICIAL_POSTER_COUNT) + 1 : ((n * 5 + 1) % OFFICIAL_POSTER_COUNT) + 1
  return `/assets/ow/posters/poster-${String(slot).padStart(2, "0")}.webp`
}

// 325/361: legacy static key art kept for auth/error stage backdrops; the home
// page's first viewport now rotates compressed official Overwatch masthead
// video chapters (HOME_HERO_VIDEOS).
export const HOME_KEY_ART = {
  src: "/assets/ow/key-art/heroes-lineup-2400.webp",
  srcset: "/assets/ow/key-art/heroes-lineup-1280.webp 1280w, /assets/ow/key-art/heroes-lineup-2400.webp 2400w",
  width: 2400,
  height: 1108,
} as const

export type HeroVideoSlide = {
  src: string
  poster: string
}

// 368: When the active clip reaches ended on a cold-cache link while the standby
// clip is still queued behind multi-megabyte font transfers (readyState < 3),
// replay the already-buffered active clip (readyState >= 2) seamlessly instead of
// pausing on its final frame while waiting for the standby stream.
export function shouldReplayHeroClip(activeReadyState: number, standbyReadyState: number): boolean {
  return activeReadyState >= 2 && standbyReadyState < 3
}

export const HOME_HERO_VIDEOS: readonly HeroVideoSlide[] = [
  { src: "/assets/ow/videos/hero-02-1080p.mp4", poster: "/assets/ow/videos/hero-02-1080p.webp" },
  { src: "/assets/ow/videos/hero-01-1080p.mp4", poster: "/assets/ow/videos/hero-01-1080p.webp" },
  { src: "/assets/ow/videos/hero-03-1080p.mp4", poster: "/assets/ow/videos/hero-03-1080p.webp" },
  { src: "/assets/ow/videos/hero-04-1080p.mp4", poster: "/assets/ow/videos/hero-04-1080p.webp" },
] as const

export const DEFAULT_OG_IMAGE = "/assets/ow/key-art/og-share-1200x630.webp"

// The Overwatch site's own hero banners (THIRD_PARTY_NOTICES): a member's
// name card background (326), chosen by the member since 328. The server
// accepts exactly these slugs (accounts.NamecardBanners, same order); ""
// means the card is picked by member number.
export const HERO_BANNERS = ["ana", "ashe", "baptiste", "bastion", "brigitte", "cassidy", "doomfist", "dva", "echo", "freja", "genji", "hanzo", "hazard", "illari", "junker-queen", "junkrat", "juno", "kiriko", "lucio", "mauga", "mei", "mercy", "moira", "orisa", "pharah", "ramattra", "reaper", "reinhardt", "roadhog", "sigma", "sojourn", "soldier-76", "sombra", "symmetra", "torbjorn", "tracer", "widowmaker", "winston", "wrecking-ball", "zarya", "zenyatta"] as const
export type HeroBanner = (typeof HERO_BANNERS)[number]

export function isHeroBanner(slug: unknown): slug is HeroBanner {
  return typeof slug === "string" && (HERO_BANNERS as readonly string[]).includes(slug)
}

export function heroBannerSlug(id: number, chosen?: string | null): HeroBanner {
  if (isHeroBanner(chosen)) return chosen
  const n = Math.abs(Math.trunc(id))
  return HERO_BANNERS[(n * 3 + 1) % HERO_BANNERS.length]
}

export function heroBanner(id: number, chosen?: string | null): string {
  return `/assets/ow/banners/${heroBannerSlug(id, chosen)}-1200.webp`
}

export function heroBannerThumb(slug: HeroBanner): string {
  return `/assets/ow/banners/${slug}-400.webp`
}

// The hero's Chinese name for a banner (the picker's labels).
export function heroBannerName(slug: HeroBanner): string {
  const found = Object.entries(HERO_NAME_MAP).find(([, value]) => value === slug)
  return found ? found[0] : slug
}

// A section head without a banner from the back office (design-next 326).
export const SECTION_BANNERS: Record<Exclude<Section, "home">, string> = {
  tournaments: "/assets/ow/banners/tracer-2400.webp",
  news: "/assets/ow/banners/kiriko-2400.webp",
  teams: "/assets/ow/banners/reinhardt-2400.webp",
  members: "/assets/ow/banners/mercy-2400.webp",
}

// 347/361: 34 sharp 2400w official hero banners shipped locally under
// /assets/ow/banners/<slug>-2400.webp; each section rotates 10 curated banners.
export const STAGE_WIDE_BANNERS = [
  "ana", "ashe", "brigitte", "cassidy", "doomfist", "dva", "echo", "freja",
  "genji", "hanzo", "hazard", "hudson", "illari", "junker-queen", "juno",
  "kiriko", "lifeweaver", "lucio", "mauga", "mei", "mercy", "moira", "pharah",
  "ramattra", "reinhardt", "sigma", "sojourn", "soldier-76", "sombra",
  "tracer", "venture", "widowmaker", "winston", "zarya",
] as const
export type StageWideBanner = (typeof STAGE_WIDE_BANNERS)[number]

const WIDE_HERO_BANNERS: ReadonlySet<string> = new Set(STAGE_WIDE_BANNERS)

export const SECTION_CAROUSEL: Record<Exclude<Section, "home">, StageWideBanner[]> = {
  news: ["kiriko", "hudson", "ashe", "genji", "juno", "sojourn", "sombra", "illari", "echo", "widowmaker"],
  tournaments: ["tracer", "freja", "mauga", "dva", "cassidy", "pharah", "lucio", "doomfist", "junker-queen", "soldier-76"],
  teams: ["reinhardt", "zarya", "winston", "ramattra", "sigma", "hazard", "hanzo", "brigitte", "ana", "venture"],
  members: ["mercy", "lifeweaver", "moira", "mei", "kiriko", "dva", "juno", "genji", "tracer", "freja"],
}

export function heroStageBanner(slug: StageWideBanner | HeroBanner): string {
  return `/assets/ow/banners/${slug}-${WIDE_HERO_BANNERS.has(slug) ? 2400 : 1200}.webp`
}

export function sectionCarousel(section: Exclude<Section, "home">): string[] {
  return SECTION_CAROUSEL[section].map(heroStageBanner)
}

// Official competitive emblems (design-next 326): tier from the label's
// first word, division from its number; 前 500 has no emblem of its own.
const RANK_TIER_FILES: Record<string, string> = {
  青铜: "bronze", 白银: "silver", 黄金: "gold", 白金: "platinum", 翡翠: "emerald",
  钻石: "diamond", 大师: "master", 宗师: "grandmaster", 英杰: "champion",
}

export function rankEmblem(label?: string | null): { tier: string; division: string; src: string | null } | null {
  const text = (label ?? "").trim()
  if (!text || text === "未定级") return null
  const [tier, division = ""] = text.split(/\s+/, 2)
  const file = RANK_TIER_FILES[tier]
  return { tier, division, src: file ? `/assets/ow/ranks/${file}.webp` : null }
}

export function rankDivisionWing(division: string): string | null {
  return /^[1-5]$/.test(division) ? `/assets/ow/ranks/division-${division}.webp` : null
}
