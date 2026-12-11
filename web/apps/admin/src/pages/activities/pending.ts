import {
  getApiAdminAnnounceKindId,
  postApiAdminAnnounceKindIdConfirm,
  getApiAdminTournamentsIdCopyPreview,
  getApiAdminTournamentsIdPublishPreview,
  postApiAdminTournamentsIdPublishConfirm,
  getApiAdminTournamentsEditorDefaults,
  type CallExtras,
  type Requester,
  type GetApiAdminAnnounceKindIdOut,
  type GetApiAdminTournamentsEditorDefaultsOut,
} from "@sjtu-ow/api"

export interface ActivityNoticePreview {
  starts_at?: string | null
  moved_from?: string | null
  object_title?: string
  sjtu_only?: boolean
  audience: "all" | "participants"
  subject: string
  body_text: string
  body_html?: string
  preview_url?: string
  note_max?: number
  recipients: number
  problem: string
  will_wait: boolean
  preview_version: string
}

export function noticePreview(value: unknown): ActivityNoticePreview | null {
  if (value === null || typeof value !== "object") return null
  const item = value as Record<string, unknown>
  if (item.audience !== "all" && item.audience !== "participants") return null
  if (typeof item.subject !== "string" || typeof item.body_text !== "string") return null
  if (typeof item.problem !== "string" || typeof item.will_wait !== "boolean") return null
  if (typeof item.recipients !== "number" || !Number.isSafeInteger(item.recipients) || item.recipients < 0) return null
  if (item.note_max !== undefined && (typeof item.note_max !== "number" || !Number.isSafeInteger(item.note_max) || item.note_max < 0)) return null
  if (typeof item.preview_version !== "string" || !item.preview_version) return null
  return {
    ...(typeof item.starts_at === "string" || item.starts_at === null ? { starts_at: item.starts_at } : {}),
    ...(typeof item.moved_from === "string" || item.moved_from === null ? { moved_from: item.moved_from } : {}),
    ...(typeof item.object_title === "string" ? { object_title: item.object_title } : {}),
    ...(typeof item.sjtu_only === "boolean" ? { sjtu_only: item.sjtu_only } : {}),
    audience: item.audience,
    subject: item.subject,
    body_text: item.body_text,
    ...(typeof item.body_html === "string" ? { body_html: item.body_html } : {}),
    ...(typeof item.preview_url === "string" && item.preview_url.startsWith("/api/admin/announce/") ? { preview_url: item.preview_url } : {}),
    ...(typeof item.note_max === "number" && Number.isSafeInteger(item.note_max) ? { note_max: item.note_max } : {}),
    recipients: item.recipients,
    problem: item.problem,
    will_wait: item.will_wait,
    preview_version: item.preview_version,
  }
}

export type NoticeResponse = GetApiAdminAnnounceKindIdOut
export type TournamentDefaults = GetApiAdminTournamentsEditorDefaultsOut

export function getActivityNotice(
  api: Requester,
  id: number,
  audience: "all" | "participants",
  extras: CallExtras = {},
  note = "",
): Promise<NoticeResponse> {
  return getApiAdminAnnounceKindId(api, "tournament", id, { to: audience, note }, extras)
}

export function sendActivityNotice(
  api: Requester,
  id: number,
  body: { audience: "all" | "participants"; preview_version: string; note: string },
  extras: CallExtras = {},
) {
  return postApiAdminAnnounceKindIdConfirm(api, "tournament", id, body, { to: body.audience }, extras)
}

export function getTournamentCopyPreview(api: Requester, id: number, extras: CallExtras = {}) {
  return getApiAdminTournamentsIdCopyPreview(api, id, extras)
}

export function getPublishNoticePreview(api: Requester, id: number, extras: CallExtras = {}): Promise<NoticeResponse> {
  return getApiAdminTournamentsIdPublishPreview(api, id, extras)
}

export function publishWithNotice(
  api: Requester,
  id: number,
  body: { announce: boolean; preview_version: string },
  extras: CallExtras = {},
) {
  return postApiAdminTournamentsIdPublishConfirm(api, id, body, extras)
}

export function getTournamentDefaults(api: Requester, extras: CallExtras = {}): Promise<TournamentDefaults> {
  return getApiAdminTournamentsEditorDefaults(api, extras)
}
