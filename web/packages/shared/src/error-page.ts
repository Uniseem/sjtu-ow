// The error pages, word for word from the old site's templates/errors/*.html
// (that tree lives on the old branch): their own
// small document with error.css, no site stylesheet, no script, nothing to
// hydrate. 503 is the old
// maintenance page: what the visitor sees when Go cannot be reached.

export type ErrorStatus = 403 | 404 | 429 | 500 | 503

type Body = { title: string; code: string; html: string }

function escape(text: string): string {
  return text.replaceAll("&", "&amp;").replaceAll("<", "&lt;").replaceAll(">", "&gt;").replaceAll('"', "&quot;")
}

function body(status: ErrorStatus, requestId: string | null): Body {
  switch (status) {
    case 403:
      return {
        title: "没有权限 · SJTU-OW",
        code: "403",
        html: `<h1>没有权限</h1>
      <p>你没有权限查看这个页面。</p>
      <p>如果尚未登录，请先登录后再试。</p>
      <div class="actions">
        <a href="/accounts/login/">去登录</a>
        <a class="secondary" href="/">回到首页</a>
      </div>`,
      }
    case 429:
      return {
        title: "操作太频繁 · SJTU-OW",
        code: "429",
        html: `<h1>操作太频繁</h1>
      <p>请稍后再试。</p>
      <div class="actions">
        <a href="/">回到首页</a>
      </div>`,
      }
    case 500:
      return {
        title: "服务器出错 · SJTU-OW",
        code: "500",
        html: `<h1>服务器出错了</h1>
      <p>请稍后再试。向管理员反馈时，请附上下面的请求编号。</p>
      ${requestId ? `<p class="request-id">请求编号：${escape(requestId)}</p>` : "<p>当前没有请求编号。</p>"}
      <div class="actions">
        <a href="/">回到首页</a>
      </div>`,
      }
    case 503:
      return {
        title: "维护中 · SJTU-OW",
        code: "503",
        html: `<h1>网站维护中</h1>
      <p>
        正在升级或暂时无法处理新的请求。已经生成的公开页面仍然可以浏览，请稍后再试需要登录或提交的操作。
      </p>
      <div class="actions">
        <a href="/">回到首页</a>
      </div>`,
      }
    default:
      return {
        title: "页面不存在 · SJTU-OW",
        code: "404",
        html: `<h1>页面不存在</h1>
      <p>内容可能已经下线，或者网址有误。</p>
      <div class="actions">
        <a href="/">回到首页</a>
        <a class="secondary" href="/tournaments/">查看活动</a>
        <a class="secondary" href="/teams/">浏览战队</a>
      </div>`,
      }
  }
}

export const ERROR_CSS = "/static/css/error.css"

export function errorDocument(status: ErrorStatus, requestId: string | null = null): string {
  const page = body(status, requestId)
  return `<!DOCTYPE html>
<html lang="zh-Hans">
  <head>
    <meta charset="utf-8">
    <meta name="viewport" content="width=device-width, initial-scale=1">
    <meta name="theme-color" content="#151c2e">
    <title>${page.title}</title>
    <link rel="icon" href="/assets/ow/crest-favicon.svg" type="image/svg+xml" sizes="any">
    <link rel="icon" href="/assets/ow/crest-favicon.ico" sizes="48x48">
    <link rel="stylesheet" href="${ERROR_CSS}">
  </head>
  <body>
    <header>
      <a href="/" class="brand"><svg class="mark" viewBox="0 0 256 256" aria-hidden="true"><circle cx="128" cy="128" r="128" fill="#fff"/><circle cx="128" cy="128" r="124" fill="none" stroke="#1F4E9E" stroke-width="3.2"/><circle cx="128" cy="128" r="119" fill="none" stroke="#1F4E9E" stroke-width="1.8"/><circle cx="128" cy="128" r="78" fill="none" stroke="#1F4E9E" stroke-width="13" stroke-dasharray="6.2 6.05"/><circle cx="128" cy="128" r="74.5" fill="none" stroke="#1F4E9E" stroke-width="6.2"/><path fill="#F99E1A" d="M87.49 70.49A70.35 70.35 0 0 1 168.51 70.49L156.69 85.95A50.90 50.90 0 0 0 99.31 85.95Z"/><path fill="#41454B" d="M172.88 73.83A70.35 70.35 0 1 1 83.12 73.83L94.95 89.29A50.90 50.90 0 0 0 83.53 152.77L116.50 119.80L125.95 91.20L125.95 136.60L95.43 167.12A50.90 50.90 0 0 0 160.57 167.12L130.05 136.60L130.05 91.20L139.50 119.80L172.47 152.77A50.90 50.90 0 0 0 161.05 89.29Z"/></svg>SJTU-OW</a>
    </header>
    <main>
      <p class="code" aria-hidden="true">${page.code}</p>
      ${page.html}
    </main>
  </body>
</html>
`
}
