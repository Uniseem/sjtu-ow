import type { RouteRecordRaw } from "vue-router"
import type { Component } from "vue"
import Page from "./pages/Page.vue"
import type { Load } from "./router"
import { loadEvents, loadMembers, loadNews } from "./section-loaders"
import { PageRedirect } from "@sjtu-ow/shared/navigation"

const id = ":id(\\d{1,18})"

type Opts = { auth?: "member"; guest?: boolean }
const MEMBER: Opts = { auth: "member" }

function redirected(path: string, location: string, status: 301 | 302, opts: Opts = {}): RouteRecordRaw {
  const load: Load = () => { throw new PageRedirect(location, status) }
  return { path, component: Page, meta: { load, ...opts } }
}

type PageModule = { default: Component; load?: Load }
function dynamicPage(path: string, comp: () => Promise<PageModule>, title: string, opts: Opts = {}): RouteRecordRaw {
  const load: Load = async (ctx) => {
    const mod = await comp()
    if (typeof mod.load === "function") {
      return mod.load(ctx)
    }
    return { title }
  }
  return { path, component: comp, meta: { load, earlyLoad: true, ...opts } }
}

const standardPage = () => import("./pages/StandardPage.vue")

export const PAGES: RouteRecordRaw[] = [
  { path: "/news/", component: () => import("./pages/News.vue"), meta: { load: loadNews, earlyLoad: true } },
  dynamicPage(`/news/:slug([\\w%\\u0080-\\uffff-]+)/`, () => import("./pages/ArticleDetail.vue"), "文章"),
  dynamicPage(`/admin/articles/${id}/preview/`, () => import("./pages/ArticleDetail.vue"), "文章预览", MEMBER),
  dynamicPage(`/admin/pages/${id}/preview/`, standardPage, "页面预览", MEMBER),
  dynamicPage("/about/", standardPage, "关于我们"),
  dynamicPage("/terms/", standardPage, "用户协议"),
  dynamicPage("/privacy/", standardPage, "隐私政策"),
  dynamicPage("/search/", () => import("./pages/Search.vue"), "站内搜索"),
  dynamicPage("/submit/", () => import("./pages/Submit.vue"), "投稿"),
  dynamicPage("/unsubscribe/:token/", () => import("./pages/Unsubscribe.vue"), "退订活动通知"),
  dynamicPage("/letters/", () => import("./pages/LettersWaiting.vue"), "还没发的信", MEMBER),
  dynamicPage("/letters/:batch/", () => import("./pages/LettersConfirm.vue"), "发信", MEMBER),
  dynamicPage(`/letters/:batch/${id}/`, () => import("./pages/LetterPreview.vue"), "信件预览"),
  dynamicPage("/_styleguide/emails/", () => import("./pages/EmailSamples.vue"), "邮件样张"),
  dynamicPage("/_styleguide/emails/:key/", () => import("./pages/EmailSample.vue"), "邮件预览"),
  dynamicPage("/me/", () => import("./pages/Profile.vue"), "个人中心", MEMBER),
  dynamicPage("/me/game-accounts/", () => import("./pages/GameAccounts.vue"), "游戏 ID", MEMBER),
  dynamicPage(`/me/game-accounts/${id}/`, () => import("./pages/GameAccounts.vue"), "游戏 ID 与段位", MEMBER),
  dynamicPage("/me/contacts/", () => import("./pages/Contacts.vue"), "联系方式", MEMBER),
  dynamicPage(`/me/contacts/${id}/`, () => import("./pages/Contacts.vue"), "联系方式", MEMBER),
  dynamicPage("/me/security/", () => import("./pages/Security.vue"), "账号安全", MEMBER),
  dynamicPage("/me/delete/", () => import("./pages/DeleteAccount.vue"), "注销账号", MEMBER),
  redirected("/me/teams/", "/me/", 301, MEMBER),
  dynamicPage("/me/registrations/", () => import("./pages/MyRegistrations.vue"), "我的报名", MEMBER),
  redirected("/me/scrims/", "/me/registrations/", 301, MEMBER),
  redirected("/teams/new/", "/teams/", 301),
  redirected(`/teams/${id}/`, "/teams/", 301),
  redirected(`/teams/${id}/apply/`, "/teams/", 301),
  redirected(`/teams/${id}/manage/`, "/teams/", 301),
  { path: "/members/", component: () => import("./pages/Members.vue"), meta: { load: loadMembers, earlyLoad: true } },
  dynamicPage(`/members/${id}/`, () => import("./pages/MemberDetail.vue"), "成员"),
  { path: "/tournaments/", component: () => import("./pages/Tournaments.vue"), meta: { load: loadEvents, earlyLoad: true } },
  dynamicPage(`/tournaments/${id}/`, () => import("./pages/TournamentDetail.vue"), "活动"),
  {
    path: `/tournaments/${id}/register/`,
    component: Page,
    meta: { ...MEMBER, load: ({ params }) => { throw new PageRedirect(`/tournaments/${params.id}/`, 301) } },
  },
  dynamicPage(`/tournaments/${id}/signup/`, () => import("./pages/TournamentSignup.vue"), "活动报名", MEMBER),
  redirected(`/registrations/${id}/`, "/me/registrations/", 301, MEMBER),
  redirected("/scrims/", "/tournaments/", 301),
  redirected(`/scrims/${id}/`, "/tournaments/", 301),
  dynamicPage("/accounts/login/", () => import("./pages/Login.vue"), "登录", { guest: true }),
  dynamicPage("/accounts/logout/", () => import("./pages/Logout.vue"), "退出登录"),
  dynamicPage("/accounts/inactive/", () => import("./pages/AccountResult.vue"), "账号已停用"),
  dynamicPage("/accounts/signup/", () => import("./pages/Signup.vue"), "注册", { guest: true }),
  dynamicPage("/accounts/reauthenticate/", () => import("./pages/Reauthenticate.vue"), "确认身份", MEMBER),
  dynamicPage("/accounts/email/", () => import("./pages/EmailChange.vue"), "修改邮箱", MEMBER),
  dynamicPage("/accounts/confirm-email/", () => import("./pages/ConfirmEmail.vue"), "验证邮箱"),
  dynamicPage("/accounts/password/change/", () => import("./pages/PasswordChange.vue"), "修改密码", MEMBER),
  redirected("/accounts/password/set/", "/me/security/", 301, MEMBER),
  dynamicPage("/accounts/password/reset/", () => import("./pages/PasswordReset.vue"), "找回密码"),
  dynamicPage("/accounts/password/reset/confirm/", () => import("./pages/PasswordResetCode.vue"), "找回密码"),
  dynamicPage("/accounts/password/reset/complete/", () => import("./pages/PasswordResetComplete.vue"), "设置新密码"),
  dynamicPage("/accounts/password/reset/done/", () => import("./pages/AccountResult.vue"), "密码已更新"),
  redirected("/accounts/login/code/confirm/", "/accounts/login/", 302, { guest: true }),
  dynamicPage("/:slug([\\w%\\u0080-\\uffff-]+)/", standardPage, "页面"),
]
