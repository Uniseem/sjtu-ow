export type SeamDir = "a" | "b" | "level"

export type SeamSpec = {
  key: string
  dir: SeamDir
  /** Left top offset in rem (desktop scale = 1). */
  leftRem: number
  /** Right top offset in rem (desktop scale = 1). */
  rightRem: number
  /** Signature glow colour along the diagonal edge. */
  seamColor: string
  /** Bright travelling highlight colour along the diagonal edge. */
  glintColor: string
  /** Default surface colour immediately below the diagonal edge. */
  surfaceColor: string
}

// Each route owns a deterministic diagonal seam and colour identity:
// - Adjacent main navigation items strictly alternate direction AND shift colour:
//   活动 (A / amber) -> 新闻 (B \ ice-cobalt) -> 战队 (A / blaze-orange) -> 成员 (B \ crimson)
// - Same-direction routes carry distinct heights so same-direction switches ease height.
// - Detail pages reverse direction relative to their parent list page.
// - Sibling tab pages (关于/协议/隐私, 个人中心三页) alternate direction and colour.
export const SEAM_SPECS = {
  home: {
    key: "home",
    dir: "level",
    leftRem: 1.75,
    rightRem: 1.75,
    seamColor: "#e07b18",
    glintColor: "#ffe2a8",
    surfaceColor: "#151c2e",
  },
  tournaments: {
    key: "tournaments",
    dir: "a",
    leftRem: 2.5,
    rightRem: 0,
    seamColor: "#f59e2e",
    glintColor: "#ffe5a3",
    surfaceColor: "#edf0f5",
  },
  news: {
    key: "news",
    dir: "b",
    leftRem: 0,
    rightRem: 3.25,
    seamColor: "#58a6ff",
    glintColor: "#d4e8ff",
    surfaceColor: "#edf0f5",
  },
  teams: {
    key: "teams",
    dir: "a",
    leftRem: 3.75,
    rightRem: 0,
    seamColor: "#ff7a1a",
    glintColor: "#ffd294",
    surfaceColor: "#0d1322",
  },
  members: {
    key: "members",
    dir: "b",
    leftRem: 0,
    rightRem: 2.25,
    seamColor: "#d64d44",
    glintColor: "#ffc4be",
    surfaceColor: "#edf0f5",
  },
  "tournament-detail": {
    key: "tournament-detail",
    dir: "b",
    leftRem: 0,
    rightRem: 2.875,
    seamColor: "#f0b43a",
    glintColor: "#fff0b8",
    surfaceColor: "#edf0f5",
  },
  "tournament-signup": {
    key: "tournament-signup",
    dir: "a",
    leftRem: 1.75,
    rightRem: 0,
    seamColor: "#e07b18",
    glintColor: "#ffdca8",
    surfaceColor: "#edf0f5",
  },
  "article-detail": {
    key: "article-detail",
    dir: "a",
    leftRem: 3.125,
    rightRem: 0,
    seamColor: "#db5b4f",
    glintColor: "#ffd0c9",
    surfaceColor: "#edf0f5",
  },
  "member-detail": {
    key: "member-detail",
    dir: "a",
    leftRem: 2,
    rightRem: 0,
    seamColor: "#3fc49d",
    glintColor: "#c2fae8",
    surfaceColor: "#edf0f5",
  },
  about: {
    key: "about",
    dir: "b",
    leftRem: 0,
    rightRem: 2,
    seamColor: "#69a1ff",
    glintColor: "#d8e8ff",
    surfaceColor: "#edf0f5",
  },
  terms: {
    key: "terms",
    dir: "a",
    leftRem: 2.375,
    rightRem: 0,
    seamColor: "#e89638",
    glintColor: "#ffe3b3",
    surfaceColor: "#edf0f5",
  },
  privacy: {
    key: "privacy",
    dir: "b",
    leftRem: 0,
    rightRem: 2.75,
    seamColor: "#d45a52",
    glintColor: "#ffcac5",
    surfaceColor: "#edf0f5",
  },
  "me-profile": {
    key: "me-profile",
    dir: "a",
    leftRem: 2.125,
    rightRem: 0,
    seamColor: "#5e96f2",
    glintColor: "#d4e6ff",
    surfaceColor: "#edf0f5",
  },
  "me-registrations": {
    key: "me-registrations",
    dir: "b",
    leftRem: 0,
    rightRem: 2.625,
    seamColor: "#e69535",
    glintColor: "#ffe2b0",
    surfaceColor: "#edf0f5",
  },
  "me-delete": {
    key: "me-delete",
    dir: "a",
    leftRem: 2.875,
    rightRem: 0,
    seamColor: "#d64d44",
    glintColor: "#ffc4be",
    surfaceColor: "#edf0f5",
  },
  auth: {
    key: "auth",
    dir: "b",
    leftRem: 0,
    rightRem: 2,
    seamColor: "#69a1ff",
    glintColor: "#d8e8ff",
    surfaceColor: "#151c2e",
  },
  page: {
    key: "page",
    dir: "a",
    leftRem: 2.25,
    rightRem: 0,
    seamColor: "#58a6ff",
    glintColor: "#d4e8ff",
    surfaceColor: "#edf0f5",
  },
} as const satisfies Record<string, SeamSpec>

export type SeamKey = keyof typeof SEAM_SPECS

/** Threshold (px) within which the viewport counts as at the top of the page. */
export const TOP_SCROLL_THRESHOLD = 8

export function isViewportAtTop(scrollY: number): boolean {
  return scrollY <= TOP_SCROLL_THRESHOLD
}

function normalizePath(raw: string): string {
  const clean = (raw.split(/[?#]/, 1)[0] || "/").replace(/\/+$/, "")
  return clean === "" ? "/" : `${clean}/`
}

export function seamOf(rawPath: string): SeamSpec {
  const path = normalizePath(rawPath)
  if (path === "/") return SEAM_SPECS.home

  if (path === "/tournaments/") return SEAM_SPECS.tournaments
  if (/^\/tournaments\/[^/]+\/signup\/$/.test(path)) return SEAM_SPECS["tournament-signup"]
  if (/^\/(tournaments|registrations|scrims)\/[^/]+\/$/.test(path)) return SEAM_SPECS["tournament-detail"]

  if (path === "/news/") return SEAM_SPECS.news
  if (/^\/news\/[^/]+\/$/.test(path) || /^\/admin\/articles\/[^/]+\/preview\/$/.test(path)) {
    return SEAM_SPECS["article-detail"]
  }

  if (path === "/teams/") return SEAM_SPECS.teams

  if (path === "/members/") return SEAM_SPECS.members
  if (/^\/members\/[^/]+\/$/.test(path)) return SEAM_SPECS["member-detail"]

  if (path === "/about/") return SEAM_SPECS.about
  if (path === "/terms/") return SEAM_SPECS.terms
  if (path === "/privacy/") return SEAM_SPECS.privacy

  if (path === "/me/") return SEAM_SPECS["me-profile"]
  if (path === "/me/registrations/") return SEAM_SPECS["me-registrations"]
  if (path === "/me/delete/") return SEAM_SPECS["me-delete"]
  if (path.startsWith("/me/")) return SEAM_SPECS["me-profile"]

  if (path.startsWith("/accounts/")) return SEAM_SPECS.auth

  return SEAM_SPECS.page
}

export function hasNightTopCurtain(rawPath: string, pageData: Record<string, unknown> | undefined | null): boolean {
  if (seamOf(rawPath).key !== "tournaments" || !pageData) return false
  const tournaments = pageData.tournaments as { groups?: { phase?: string; tournaments?: unknown[] }[] } | undefined
  return Boolean(
    tournaments?.groups?.some((g) => g.phase === "open" && Array.isArray(g.tournaments) && g.tournaments.length > 0),
  )
}

export type StoredSeamSnapshot = {
  key: string
  left: string
  right: string
  footerL?: string
  footerR?: string
  seamColor?: string
  glintColor?: string
  surfaceColor?: string
  atTop?: boolean
  hasCurtain?: boolean
  headHeight?: number
  ts: number
}

const SEAM_STORAGE_KEY = "ow-seam-snapshot"
const MAX_SNAPSHOT_AGE_MS = 12_000

export function writeSeamSnapshot(snapshot: StoredSeamSnapshot, storage?: Pick<Storage, "setItem"> | null): void {
  const target = storage ?? (typeof window !== "undefined" ? window.sessionStorage : null)
  if (!target) return
  try {
    target.setItem(SEAM_STORAGE_KEY, JSON.stringify(snapshot))
  } catch {
    // Private browsing or quota-blocked storage simply skips cross-load seam memory.
  }
}

export function consumeSeamSnapshot(
  currentKey: string,
  now = Date.now(),
  storage?: Pick<Storage, "getItem" | "removeItem"> | null,
): StoredSeamSnapshot | null {
  const target = storage ?? (typeof window !== "undefined" ? window.sessionStorage : null)
  if (!target) return null
  try {
    const raw = target.getItem(SEAM_STORAGE_KEY)
    target.removeItem(SEAM_STORAGE_KEY)
    if (!raw) return null
    const parsed = JSON.parse(raw) as Partial<StoredSeamSnapshot>
    if (
      typeof parsed.key !== "string" ||
      typeof parsed.left !== "string" ||
      typeof parsed.right !== "string" ||
      typeof parsed.ts !== "number"
    ) {
      return null
    }
    if (now - parsed.ts > MAX_SNAPSHOT_AGE_MS || now < parsed.ts - 1_000) return null
    if (parsed.key === currentKey) return null
    return {
      key: parsed.key,
      left: parsed.left,
      right: parsed.right,
      footerL: typeof parsed.footerL === "string" ? parsed.footerL : undefined,
      footerR: typeof parsed.footerR === "string" ? parsed.footerR : undefined,
      seamColor: typeof parsed.seamColor === "string" ? parsed.seamColor : undefined,
      glintColor: typeof parsed.glintColor === "string" ? parsed.glintColor : undefined,
      surfaceColor: typeof parsed.surfaceColor === "string" ? parsed.surfaceColor : undefined,
      atTop: typeof parsed.atTop === "boolean" ? parsed.atTop : undefined,
      hasCurtain: typeof parsed.hasCurtain === "boolean" ? parsed.hasCurtain : undefined,
      headHeight: typeof parsed.headHeight === "number" ? parsed.headHeight : undefined,
      ts: parsed.ts,
    }
  } catch {
    return null
  }
}
