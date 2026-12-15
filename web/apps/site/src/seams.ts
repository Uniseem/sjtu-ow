export type SeamDir = "a" | "b" | "level"

export type SeamSpec = {
  key: string
  dir: SeamDir
  /** Left top offset in rem (desktop scale = 1). */
  leftRem: number
  /** Right top offset in rem (desktop scale = 1). */
  rightRem: number
}

// Each route owns a deterministic diagonal seam for its foreground curtain:
// - Adjacent main navigation items strictly alternate direction:
//   活动 (A /) -> 新闻 (B \) -> 战队 (A /) -> 成员 (B \)
// - Same-direction routes carry distinct heights so navigating between two
//   same-direction pages smoothly eases height without flipping direction.
// - Detail pages take the opposite direction from their parent list page.
// - Sibling tab pages (关于/协议/隐私, 个人中心三页) also alternate.
export const SEAM_SPECS = {
  home: { key: "home", dir: "level", leftRem: 1.75, rightRem: 1.75 },
  tournaments: { key: "tournaments", dir: "a", leftRem: 2.5, rightRem: 0 },
  news: { key: "news", dir: "b", leftRem: 0, rightRem: 3.25 },
  teams: { key: "teams", dir: "a", leftRem: 3.75, rightRem: 0 },
  members: { key: "members", dir: "b", leftRem: 0, rightRem: 2.25 },
  "tournament-detail": { key: "tournament-detail", dir: "b", leftRem: 0, rightRem: 2.875 },
  "tournament-signup": { key: "tournament-signup", dir: "a", leftRem: 1.75, rightRem: 0 },
  "article-detail": { key: "article-detail", dir: "a", leftRem: 3.125, rightRem: 0 },
  "member-detail": { key: "member-detail", dir: "a", leftRem: 2, rightRem: 0 },
  about: { key: "about", dir: "b", leftRem: 0, rightRem: 2 },
  terms: { key: "terms", dir: "a", leftRem: 2.375, rightRem: 0 },
  privacy: { key: "privacy", dir: "b", leftRem: 0, rightRem: 2.75 },
  "me-profile": { key: "me-profile", dir: "a", leftRem: 2.125, rightRem: 0 },
  "me-registrations": { key: "me-registrations", dir: "b", leftRem: 0, rightRem: 2.625 },
  "me-delete": { key: "me-delete", dir: "a", leftRem: 2.875, rightRem: 0 },
  auth: { key: "auth", dir: "b", leftRem: 0, rightRem: 2 },
  page: { key: "page", dir: "a", leftRem: 2.25, rightRem: 0 },
} as const satisfies Record<string, SeamSpec>

export type SeamKey = keyof typeof SEAM_SPECS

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

export type StoredSeamSnapshot = {
  key: string
  left: string
  right: string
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
    return { key: parsed.key, left: parsed.left, right: parsed.right, ts: parsed.ts }
  } catch {
    return null
  }
}
