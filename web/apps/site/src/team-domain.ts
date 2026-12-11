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

export function memberPlay(source: PlaySource): PublicPlay {
  const codes = TEAM_ROLES.map((item) => item.code).filter((code) => source.roles.includes(code))
  const isFlex = codes.length === 3 || source.main_role === "flex"
  const primary: RoleCode | null = isRoleCode(source.main_role)
    ? source.main_role
    : (codes[0] ?? null)
  const roles: RoleItem[] = codes.map((code) => ({
    code,
    label: ROLE_LABELS[code],
    main: !isFlex && code === primary,
  }))
  let mainRank: PublicPlay["main_rank"] = null
  const rankRole = primary ?? codes[0] ?? null
  if (rankRole && source.ranks) {
    const slot = source.ranks[rankRole]
    if (slot?.label && slot.label !== "未定级") {
      mainRank = {
        label: slot.label,
        role_label: ROLE_LABELS[rankRole],
        stale: Boolean(slot.is_expired),
      }
    }
  }
  return { roles, is_flex: isFlex, main_rank: mainRank }
}

export function teamScene(id: number): string {
  return `/static/img/placeholders/hue-${hue(id)}.svg`
}
