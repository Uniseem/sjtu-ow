import type {
  GetApiAdminTournamentsIdBoardOut,
  GetApiAdminTournamentsIdOut,
  GetApiAdminTournamentsOut,
} from "@sjtu-ow/api"

export type ActivityAction = "publish" | "finish" | "cancel" | "delete"
export type Tournament = NonNullable<GetApiAdminTournamentsIdOut["tournament"]>
export type TournamentRow = GetApiAdminTournamentsOut["tournaments"][number]
export type TournamentBoard = GetApiAdminTournamentsIdBoardOut
export type TournamentEntry = TournamentBoard["entries"][number]
export type Role = "tank" | "damage" | "support"

export const statusOptions = [
  { value: "", label: "全部状态" },
  { value: "draft", label: "草稿" },
  { value: "published", label: "已发布" },
  { value: "finished", label: "已结束" },
  { value: "cancelled", label: "已取消" },
] as const

export function statusLabel(status: string): string {
  return statusOptions.find((option) => option.value === status)?.label ?? status
}

export function actionLabel(action: ActivityAction): string {
  if (action === "finish") return "标记为已结束"
  if (action === "publish") return "发布活动"
  if (action === "cancel") return "取消活动"
  return "删除活动"
}

export function activityHref(id?: number): string {
  return id === undefined ? "/admin/tournaments/" : `/admin/tournaments/edit/${id}/`
}

export function actionHref(id: number, action: ActivityAction): string {
  if (action === "delete") return `/admin/tournaments/delete/${id}/`
  if (action !== "cancel") return `/admin/tournaments/${id}/action/${action}/`
  return `/admin/tournaments/${id}/${action}/`
}

export function notifyHref(id: number, participants = false): string {
  return `/admin/announce/tournament/${id}/${participants ? "?to=participants" : ""}`
}

export function timestamp(value: string | null | undefined): string {
  if (!value) return "—"
  const date = new Date(value)
  if (!Number.isFinite(date.getTime())) return "—"
  const parts = new Intl.DateTimeFormat("zh-CN", {
    timeZone: "Asia/Shanghai",
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
    hourCycle: "h23",
  }).formatToParts(date)
  const part = (type: Intl.DateTimeFormatPartTypes) => parts.find((item) => item.type === type)?.value ?? ""
  return `${part("year")}.${part("month")}.${part("day")} ${part("hour")}:${part("minute")}`
}

export function noticeTime(value: string | null | undefined): string {
  const formatted = timestamp(value)
  if (formatted === "—") return formatted
  const [date, time] = formatted.split(" ")
  const [, month, day] = date!.split(".")
  return `${Number(month)} 月 ${Number(day)} 日 ${time}`
}

export function localMinute(value: string | null | undefined): string {
  if (!value) return ""
  const text = timestamp(value)
  return text === "—" ? "" : text.replaceAll(".", "-").replace(" ", "T")
}

export function keepSeconds(value: string, committed: string | null): string | null {
  if (!value) return null
  if (localMinute(committed) === value) return committed
  const date = new Date(`${value}:00+08:00`)
  return Number.isFinite(date.getTime()) ? date.toISOString() : null
}

export function queryText(value: unknown): string {
  return typeof value === "string" ? value : ""
}

export function numericId(value: unknown): number {
  const id = Number(value)
  return Number.isSafeInteger(id) && id > 0 ? id : 0
}

export function record(value: unknown): Record<string, unknown> | null {
  return value !== null && typeof value === "object" && !Array.isArray(value)
    ? value as Record<string, unknown>
    : null
}
