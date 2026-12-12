import { hue } from "@sjtu-ow/shared/initial"
import type { PublicPlay, RoleCode, RoleItem } from "@sjtu-ow/ui/types"

export const TEAM_ROLES = [
  { code: "tank", label: "坦克" },
  { code: "damage", label: "输出" },
  { code: "support", label: "支援" },
] as const

const ROLE_LABELS: Record<RoleCode, string> = {
  tank: "坦克",
  damage: "输出",
  support: "支援",
}

function isRoleCode(value: string): value is RoleCode {
  return value === "tank" || value === "damage" || value === "support"
}

export interface PlaySource {
  main_role: string
  roles: string[]
  ranks?: Partial<Record<RoleCode, { score?: number | null; label?: string; is_expired?: boolean }>>
}

function rankStrength(score: number): number {
  if (score >= 41 && score <= 45) return score - 41 + 20
  if (score >= 20 && score <= 40) return score + 5
  return score
}

export function memberPlay(source: PlaySource): PublicPlay {
  const mainRole = isRoleCode(source.main_role) ? source.main_role : null
  const ordered = TEAM_ROLES.map((item) => item.code).filter((code) => source.roles.includes(code))
  if (mainRole && ordered.includes(mainRole)) {
    ordered.sort((a, b) => Number(b === mainRole) - Number(a === mainRole))
  }
  const isFlex = ordered.length === TEAM_ROLES.length || source.main_role === "flex"
  const roles: RoleItem[] = ordered.map((code) => ({
    code,
    label: ROLE_LABELS[code],
    main: !isFlex && mainRole !== null && code === mainRole,
  }))

  let mainRank: PublicPlay["main_rank"] = null
  const validRank = (code: RoleCode) => {
    const slot = source.ranks?.[code]
    return slot?.label && slot.label !== "未定级" ? slot : null
  }
  let chosen: RoleCode | null = null
  if (mainRole && validRank(mainRole)) {
    chosen = mainRole
  } else {
    const candidates = ordered.length ? ordered : TEAM_ROLES.map((r) => r.code)
    let bestStrength = -1
    for (const code of candidates) {
      const slot = validRank(code)
      if (!slot) continue
      const strength = slot.score != null ? rankStrength(slot.score) : -1
      if (chosen === null || strength > bestStrength) {
        chosen = code
        bestStrength = strength
      }
    }
  }
  if (chosen) {
    const slot = validRank(chosen)
    if (slot?.label) {
      mainRank = {
        label: slot.label,
        role_label: ROLE_LABELS[chosen],
        stale: Boolean(slot.is_expired),
      }
    }
  }
  return { roles, is_flex: isFlex, main_rank: mainRank }
}

export function teamScene(id: number): string {
  return `/static/img/placeholders/hue-${hue(id)}.svg`
}
