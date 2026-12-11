import type { SaveCurrent } from "@sjtu-ow/shared/autosave"
import type { Tournament } from "./domain"
import { record } from "./domain"

export type TournamentValues = {
  title: string
  summary: string
  description: string
  cover_image_id: number | null
  starts_at: string | null
  registration_opens_at: string | null
  registration_closes_at: string | null
  sjtu_only: boolean
  participant_contact: string
}

export function tournamentValues(item: Tournament): TournamentValues {
  return {
    title: item.title,
    summary: item.summary,
    description: item.description,
    cover_image_id: item.cover_image_id,
    starts_at: item.starts_at,
    registration_opens_at: item.registration_opens_at,
    registration_closes_at: item.registration_closes_at,
    sjtu_only: item.sjtu_only,
    participant_contact: item.participant_contact ?? "",
  }
}

export function blankTournament(): TournamentValues {
  return {
    title: "",
    summary: "",
    description: "",
    cover_image_id: null,
    starts_at: null,
    registration_opens_at: null,
    registration_closes_at: null,
    sjtu_only: false,
    participant_contact: "",
  }
}

function nullableString(value: unknown): value is string | null {
  return value === null || typeof value === "string"
}

export function currentTournament(value: unknown): SaveCurrent<TournamentValues> | null {
  const outer = record(value)
  if (!outer) return null
  const item = record(outer.values) ?? record(outer.tournament) ?? outer
  const version = outer.version ?? item.version
  if (!Number.isSafeInteger(version) || Number(version) < 0) return null
  const textKeys = ["title", "summary", "description"] as const
  if (textKeys.some((key) => typeof item[key] !== "string")) return null
  const dateKeys = ["starts_at", "registration_opens_at", "registration_closes_at"] as const
  if (dateKeys.some((key) => !nullableString(item[key]))) return null
  if (item.cover_image_id !== null && !Number.isSafeInteger(item.cover_image_id)) return null
  if (typeof item.sjtu_only !== "boolean") return null
  return {
    version: Number(version),
    values: {
      title: String(item.title),
      summary: String(item.summary),
      description: String(item.description),
      cover_image_id: item.cover_image_id as number | null,
      starts_at: item.starts_at as string | null,
      registration_opens_at: item.registration_opens_at as string | null,
      registration_closes_at: item.registration_closes_at as string | null,
      sjtu_only: item.sjtu_only,
      participant_contact: typeof item.participant_contact === "string" ? item.participant_contact : "",
    },
  }
}
