import {
  getApiAdminTournamentsIdCopyPreview,
  getApiAdminTournamentsEditorDefaults,
  type CallExtras,
  type Requester,
  type GetApiAdminTournamentsEditorDefaultsOut,
} from "@sjtu-ow/api"

export type TournamentDefaults = GetApiAdminTournamentsEditorDefaultsOut

export function getTournamentCopyPreview(api: Requester, id: number, extras: CallExtras = {}) {
  return getApiAdminTournamentsIdCopyPreview(api, id, extras)
}

export function getTournamentDefaults(api: Requester, extras: CallExtras = {}): Promise<TournamentDefaults> {
  return getApiAdminTournamentsEditorDefaults(api, extras)
}
