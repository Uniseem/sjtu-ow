export const rankTiers = [
  { start: 0, label: "青铜" },
  { start: 5, label: "白银" },
  { start: 10, label: "黄金" },
  { start: 15, label: "白金" },
  { start: 41, label: "翡翠" },
  { start: 20, label: "钻石" },
  { start: 25, label: "大师" },
  { start: 30, label: "宗师" },
  { start: 35, label: "英杰" },
]

export function validRankScore(score: unknown): score is number {
  return typeof score === "number" && Number.isInteger(score) && score >= 0 && score <= 45
}

export function rankLabel(score: number | null | undefined): string | null {
  if (!validRankScore(score)) return null
  if (score === 40) return "前 500"
  const tier = rankTiers.find(({ start }) => score >= start && score < start + 5)
  return tier ? `${tier.label} ${5 - (score - tier.start)}` : null
}

export function rankStrength(score: number): number {
  if (score >= 41 && score <= 45) return score - 21
  if (score >= 20 && score <= 40) return score + 5
  return score
}
