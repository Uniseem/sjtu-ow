import type { GetApiMeCalendarOut } from "@sjtu-ow/api"

export type PersonalSignup = {
  id: number
  tournament_id: number
  title: string
  starts_at: string | null
  starts_label: string
  battletag: string | null
  role_tank: boolean
  role_damage: boolean
  role_support: boolean
  tournament_status: string
  registration_open: boolean
}

export type PersonalRegistrations = {
  individual_signups?: PersonalSignup[]
  calendar?: GetApiMeCalendarOut | null
}

export function signupStatus(signup: PersonalSignup): { kind: string; label: string } {
  if (signup.tournament_status === "cancelled") return { kind: "off", label: "已取消" }
  if (signup.tournament_status === "finished") return { kind: "done", label: "已结束" }
  return { kind: "ok", label: "已报名" }
}
