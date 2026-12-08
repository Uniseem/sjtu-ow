export const socialLoginStart = "/api/auth/oidc/start"


export async function beginSocialLogin(event: SubmitEvent): Promise<void> {
  const form = event.currentTarget
  if (!(form instanceof HTMLFormElement)) return
  const values = new FormData(form, event.submitter)
  const body = new URLSearchParams()
  for (const [name, value] of values) body.set(name, String(value))
  const response = await fetch(socialLoginStart, {
    method: "POST", headers: { Accept: "application/json" }, body, redirect: "error",
  })
  if (!response.ok) throw new Error("无法开始登录")
  const payload: { url?: string } = await response.json()
  const target = new URL(payload.url ?? "")
  if (target.protocol !== "https:" || target.username || target.password) throw new Error("登录地址无效")
  window.location.assign(target.href)
}
