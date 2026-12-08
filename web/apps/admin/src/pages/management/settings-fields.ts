import type { GetApiAdminSettingsOut } from "@sjtu-ow/api"
export type Settings = NonNullable<GetApiAdminSettingsOut['settings']>
export type SettingsValues = Pick<Settings,
  'max_game_accounts' | 'site_description' | 'from_name' | 'email_subject_prefix' | 'smtp_host' | 'smtp_port' | 'smtp_security' | 'smtp_username' | 'from_address' | 'founded_on' | 'qq_group_url' |
  'team_max_members' | 'team_max_captained' | 'tournament_reminder_hours' | 'scrim_reminder_hours'>
export type SettingField = { name: keyof SettingsValues; label: string; kind: 'text' | 'number' | 'email' | 'url' | 'date' | 'textarea' | 'checkbox' | 'select'; help?: string; required?: boolean; maxlength?: number; min?: number; max?: number; choices?: { value: string; label: string }[] }
export type SettingSection = { title: string; fields: SettingField[] }
export const settingsSections: SettingSection[] = [
  { title: '站点信息', fields: [
    { name: 'site_description', label: "站点简介", kind: 'textarea' },
    { name: 'founded_on', label: "社区成立日期", kind: 'date' },
    { name: 'qq_group_url', label: "QQ 群链接", kind: 'url' },
  ] },
  { title: '邮件发送', fields: [
    { name: 'from_name', label: "发件人名称", kind: 'text', required: true, maxlength: 100 },
    { name: 'from_address', label: "发件地址", kind: 'email' },
    { name: 'email_subject_prefix', label: "邮件主题前缀", kind: 'text', required: true, maxlength: 40 },
    { name: 'smtp_host', label: "SMTP 服务器", kind: 'text', maxlength: 255 },
    { name: 'smtp_port', label: "SMTP 端口", kind: 'number', min: 1, max: 65535, required: true },
    { name: 'smtp_security', label: "加密方式", kind: 'select', choices: [{ value: 'none', label: '无' }, { value: 'starttls', label: 'STARTTLS' }, { value: 'ssl', label: 'SSL' }], required: true, maxlength: 16 },
    { name: 'smtp_username', label: "SMTP 账号", kind: 'text', maxlength: 255 },
  ] },
  { title: '社区参数', fields: [
    { name: 'max_game_accounts', label: "每人最多游戏 ID", kind: 'number', min: 0, max: 2147483647, required: true },
    { name: 'team_max_members', label: "战队人数上限（含队长）", kind: 'number', min: 1, required: true },
    { name: 'team_max_captained', label: "每人最多担任队长数", kind: 'number', min: 1, required: true },
    { name: 'tournament_reminder_hours', label: "赛事提前提醒小时数", kind: 'number', min: 0, required: true },
    { name: 'scrim_reminder_hours', label: "内战提前提醒小时数", kind: 'number', min: 0, required: true },
  ] },
]
export function settingsValues(settings: Settings): SettingsValues {
  return {
    max_game_accounts:settings.max_game_accounts, site_description: settings.site_description, from_name: settings.from_name, from_address: settings.from_address,
    email_subject_prefix: settings.email_subject_prefix, smtp_host: settings.smtp_host, smtp_port: settings.smtp_port,
    smtp_security: settings.smtp_security, smtp_username: settings.smtp_username, founded_on: settings.founded_on,
    qq_group_url: settings.qq_group_url, team_max_members: settings.team_max_members, team_max_captained: settings.team_max_captained,
    tournament_reminder_hours: settings.tournament_reminder_hours, scrim_reminder_hours: settings.scrim_reminder_hours,
  }
}
