import type { CallExtras, Requester } from "@sjtu-ow/api"
import type { SaveRequest } from "@sjtu-ow/shared/autosave"
import * as generated from "@sjtu-ow/api"
import { formReceipt } from "./save-projection"

export type UserBasics = NonNullable<generated.PatchApiAdminUsersIdIn["changes"]> & { nickname: string; is_sjtu: boolean }
export type RolesPage = generated.GetApiAdminRolesOut
export type Role = RolesPage["groups"][number]
export type Rule = Role["restrictions"][number]
export type Feature = RolesPage["features"][number]
export type UserRulesPage = generated.GetApiAdminUsersIdFeatureRulesOut
export type HomePage = generated.GetApiAdminHomeOut
export type SetupCheck = NonNullable<HomePage["setup"]>["required"][number]
export type BackupPage = generated.GetApiAdminSettingsBackupOut
export type BackupValues = BackupPage["values"]
export type CheckReceipt = generated.PostApiAdminSettingsTestStorageOut
export type AdminUserDetailOut = generated.GetApiAdminUsersIdOut

export const getHome = generated.getApiAdminHome
export const getRoles = generated.getApiAdminRoles
export const getUserRules = generated.getApiAdminUsersIdFeatureRules
export const addUserRule = generated.postApiAdminUsersIdFeatureRules
export const deleteUserRule = generated.deleteApiAdminUsersIdFeatureRulesRule
export const addRestriction = generated.postApiAdminRolesIdRestrictions
export const deleteRestriction = generated.deleteApiAdminRolesIdRestrictionsRule
export const getBackup = generated.getApiAdminSettingsBackup
export const testStorage = generated.postApiAdminSettingsTestStorage
export const getAdminUser = generated.getApiAdminUsersId

export async function patchUser(api: Requester, id: string, body: SaveRequest<UserBasics>, extras: CallExtras = {}) {
  const response = await generated.patchApiAdminUsersId(api, id, body, extras)
  return formReceipt(response, { nickname: "", is_sjtu: false })
}
