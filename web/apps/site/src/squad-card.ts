export type SquadIdentityInput = {
  name?: string | null
  game_id?: string | null
}

export type SquadIdentity = {
  /** Main display handle (player nickname or BattleTag stem). */
  primary: string
  /** Optional inline BattleTag discriminator (e.g. "#3333") when game_id is promoted. */
  tag: string
  /** Optional secondary BattleTag line when primary is a distinct nickname. */
  secondary: string
}

export type SquadDeclarationInput = {
  id: number
  motto?: string | null
  note?: string | null
  quote?: string | null
}

export type SquadDeclaration = {
  text: string
  isPersonal: boolean
}

export type SquadRankSlotCode = "tank" | "damage" | "support"

export type SquadRankInfo = {
  score?: number | null
  label?: string | null
  is_expired?: boolean
}

export type SquadRanksInput = Partial<Record<SquadRankSlotCode, SquadRankInfo | null>> | null | undefined

export type SquadRankSlot = {
  code: SquadRankSlotCode
  roleLabel: string
  filled: boolean
  rankLabel: string
  stale: boolean
  title: string
}

const SQUAD_RANK_ORDER: readonly { code: SquadRankSlotCode; roleLabel: string }[] = [
  { code: "tank", roleLabel: "坦克" },
  { code: "damage", roleLabel: "输出" },
  { code: "support", roleLabel: "支援" },
]

const REDUNDANT_ROLE_NAME_RE =
  /^(?:(?:校队|青训队?|公开队|一队|二队|三队|主力|替补|第一|第二|第三|一号?|二号?)\s*)?(?:主\s*|副\s*)?(?:坦克|重装|主坦|副坦|主\s*t|副\s*t|t\s*位|输出|自由人|枪位|长枪|短枪|支援|辅助|主奶|副奶|主辅|副辅|奶位|全能|补位|全能补位|教练|主教练|助教|领队)$/i

const BATTLETAG_RE = /^(.+?)(#[A-Za-z0-9]{1,8})$/

export const SQUAD_FALLBACK_QUOTES = [
  "功崇惟志，业广惟勤。",
  "山高路远，止不住行者征途。",
  "世界总需要英雄。",
  "心有猛虎，细嗅蔷薇。",
  "行百里者半九十。",
  "纵有疾风起，人生不言弃。",
  "凡是过往，皆为序章。",
  "长风破浪会有时，直挂云帆济沧海。",
  "不驰于空想，不骛于虚声。",
  "星光不问赶路人，时光不负有心人。",
  "知不足而奋进，望远山而前行。",
  "流水不争先，争的是滔滔不绝。",
] as const

export function isRedundantSquadRoleName(raw: string): boolean {
  const clean = raw.trim()
  if (!clean) return false
  return REDUNDANT_ROLE_NAME_RE.test(clean)
}

export function splitBattleTag(gameId: string): { stem: string; discriminator: string } {
  const clean = gameId.trim()
  const matched = clean.match(BATTLETAG_RE)
  if (!matched) return { stem: clean, discriminator: "" }
  return { stem: matched[1]!.trim(), discriminator: matched[2]! }
}

export function resolveSquadIdentity(input: SquadIdentityInput): SquadIdentity {
  const rawName = (input.name ?? "").trim()
  const rawGame = (input.game_id ?? "").trim()

  if (!rawGame) {
    return { primary: rawName || "未知选手", tag: "", secondary: "" }
  }

  const { stem, discriminator } = splitBattleTag(rawGame)
  const lowerName = rawName.toLowerCase()
  const sameAsGame = lowerName === rawGame.toLowerCase() || lowerName === stem.toLowerCase()

  if (!rawName || sameAsGame || isRedundantSquadRoleName(rawName)) {
    return { primary: stem || rawGame, tag: stem ? discriminator : "", secondary: "" }
  }

  return { primary: rawName, tag: "", secondary: rawGame }
}

export function resolveSquadDeclaration(input: SquadDeclarationInput): SquadDeclaration {
  const personal = (input.motto ?? "").trim() || (input.note ?? "").trim()
  if (personal) {
    return { text: personal, isPersonal: true }
  }
  const apiQuote = (input.quote ?? "").trim()
  if (apiQuote) {
    return { text: apiQuote, isPersonal: false }
  }
  const idx = Math.abs(Math.trunc(Number(input.id) || 0)) % SQUAD_FALLBACK_QUOTES.length
  return { text: SQUAD_FALLBACK_QUOTES[idx]!, isPersonal: false }
}

export function resolveSquadRankSlots(ranks?: SquadRanksInput): SquadRankSlot[] {
  return SQUAD_RANK_ORDER.map(({ code, roleLabel }) => {
    const slot = ranks?.[code]
    const label = (slot?.label ?? "").trim()
    const filled = Boolean(label && label !== "未定级")
    const stale = Boolean(filled && slot?.is_expired)
    const title = filled
      ? stale
        ? `${roleLabel}：${label}（段位已过期）`
        : `${roleLabel}：${label}`
      : `${roleLabel}：未填段位`
    return {
      code,
      roleLabel,
      filled,
      rankLabel: filled ? label : "",
      stale,
      title,
    }
  })
}
