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
export const TACTICAL_COVER_COUNT = 20

export function heroAvatarPlaceholder(id: number): string {
  const n = Math.abs(Math.trunc(id))
  const idx = (n * 7 + 3) % HERO_SLUGS.length
  return `/assets/ow/avatars/${HERO_SLUGS[idx]}.webp`
}

export function heroAvatarByName(name?: string | null): string | null {
  if (!name) return null
  const slug = HERO_NAME_MAP[name.trim()]
  return slug ? `/assets/ow/avatars/${slug}.webp` : null
}

export function coverPlaceholder(id: number, kind: "article" | "tournament" = "article"): string {
  const n = Math.abs(Math.trunc(id))
  if (kind === "tournament") {
    const slot = ((n * 3 + 1) % TACTICAL_COVER_COUNT) + 1
    return `/assets/ow/tactical/event-${String(slot).padStart(2, "0")}.svg`
  }
  const slot = ((n * 5 + 1) % OFFICIAL_POSTER_COUNT) + 1
  return `/assets/ow/posters/poster-${String(slot).padStart(2, "0")}.webp`
}

export const SECTION_PICTURES: Record<Section, { light: string; dark: string }> = {
  home: { light: "section-home-light.svg", dark: "cover-02.svg" },
  news: { light: "section-news-light.svg", dark: "cover-20.svg" },
  tournaments: { light: "section-tournaments-light.svg", dark: "cover-07.svg" },
  teams: { light: "section-teams-light.svg", dark: "cover-01.svg" },
  members: { light: "section-members-light.svg", dark: "cover-33.svg" },
}
