export type Section = "home" | "news" | "tournaments" | "teams" | "members"

export function coverPlaceholder(id: number, kind: "article" | "tournament" = "article"): string {
  const offset = { article: 0, tournament: 13 }[kind]
  return `/static/img/placeholders/cover-${String(((id + offset) % 36) + 1).padStart(2, "0")}.svg`
}

export const SECTION_PICTURES: Record<Section, { light: string; dark: string }> = {
  home: { light: "section-home-light.svg", dark: "cover-02.svg" },
  news: { light: "section-news-light.svg", dark: "cover-20.svg" },
  tournaments: { light: "section-tournaments-light.svg", dark: "cover-07.svg" },
  teams: { light: "section-teams-light.svg", dark: "cover-01.svg" },
  members: { light: "section-members-light.svg", dark: "cover-33.svg" },
}
