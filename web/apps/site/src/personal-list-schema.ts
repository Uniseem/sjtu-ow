import { ApiError } from "@sjtu-ow/api"
import type { GetApiMeRegistrationsOut } from "@sjtu-ow/api"
import type { PersonalRegistrations } from "./registration-display"

type Row = Record<string, unknown>

function row(value: unknown): Row | null {
  return value !== null && typeof value === "object" && !Array.isArray(value)
    ? value as Row
    : null
}

function invalid(): never {
  throw new ApiError(502, "invalid_personal_list", "个人信息暂时无法加载，请稍后再试。")
}

function id(value: unknown): value is number {
  return typeof value === "number" && Number.isSafeInteger(value) && value > 0
}

function textFields(value: Row, names: string[]): void {
  if (names.some((name) => typeof value[name] !== "string")) invalid()
}

function booleanFields(value: Row, names: string[]): void {
  if (names.some((name) => typeof value[name] !== "boolean")) invalid()
}

function date(value: unknown): value is string {
  return typeof value === "string" && Number.isFinite(Date.parse(value))
}

function rows(value: unknown, identifier: string): Row[] {
  if (!Array.isArray(value)) invalid()
  const identifiers = new Set<number>()
  return value.map((entry: unknown) => {
    const item = row(entry)
    if (!item || !id(item[identifier])) invalid()
    const number = item[identifier] as number
    if (identifiers.has(number)) invalid()
    identifiers.add(number)
    return item
  })
}

export function personalRegistrations(raw: GetApiMeRegistrationsOut): PersonalRegistrations {
  const value = row(raw)
  if (!value) invalid()
  if (value.individual_signups !== undefined) {
    for (const signup of rows(value.individual_signups, "id")) {
      if (!id(signup.tournament_id)) invalid()
      textFields(signup, ["title", "starts_label", "tournament_status"])
      booleanFields(signup, ["role_tank", "role_damage", "role_support", "registration_open"])
      if (signup.starts_at !== null && !date(signup.starts_at)) invalid()
      if (signup.battletag !== null && typeof signup.battletag !== "string") invalid()
    }
  }
  if (value.calendar !== undefined && value.calendar !== null) {
    const calendar = row(value.calendar)
    if (!calendar) invalid()
    textFields(calendar, ["url", "webcal"])
    calendarAddress(calendar.url as string, calendar.webcal as string)
  }
  return raw
}

export function calendarAddress(https: string, webcal: string): void {
  try {
    const url = new URL(https)
    const subscription = new URL(webcal)
    if (url.protocol !== "https:" && url.protocol !== "http:") invalid()
    if (subscription.protocol !== "webcal:") invalid()
    if (url.username || url.password || subscription.username || subscription.password) invalid()
    if (url.host !== subscription.host || url.pathname !== subscription.pathname || url.search !== subscription.search) invalid()
  } catch {
    invalid()
  }
}
