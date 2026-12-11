import type { Requester, GetApiTournamentsIdOut } from "@sjtu-ow/api"

export type GameChoice = { id: number; battletag: string; rank_tank: number | null; rank_damage: number | null; rank_support: number | null }
export type IndividualForm = {
  tournament: GetApiTournamentsIdOut["tournament"]
  game_accounts: GameChoice[]
  my_signup: GetApiTournamentsIdOut["viewer"]["my_signup"]
  problems: string[]
  can_submit: boolean
  can_cancel?: boolean
}

export function getIndividualForm(api: Requester, id: string) {
  return api<IndividualForm>("GET", "/api/tournaments/{id}/signup", { params: { id } })
}
