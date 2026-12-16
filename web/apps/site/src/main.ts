import { createHead as createClientHead } from "@unhead/vue/client"
import { createHead as createServerHead } from "@unhead/vue/server"
import { createSSRApp } from "vue"
import App from "./App.vue"
import { createSiteRouter } from "./router"

// Both sides use createSSRApp: on the server it renders to a string, in the
// browser mount hydrates the server's DOM. createApp would clear the
// container and paint it again, and a hydration mismatch could never show.
export function createApp(ssr: boolean) {
  const app = createSSRApp(App)
  // On the server a component that throws must fail the render the 500 page,
  // server.ts, not log and paint half a page with a 200: Vue only rethrows
  // in development unless told so.
  if (ssr) app.config.throwUnhandledErrorInProduction = true
  const router = createSiteRouter(ssr)
  const head = ssr ? createServerHead() : createClientHead()
  head.push({
    link: [
      { rel: "icon", href: "/assets/ow/crest-favicon.svg", type: "image/svg+xml", sizes: "any" },
      { rel: "icon", href: "/assets/ow/crest-icon-64.png", type: "image/png", sizes: "64x64" },
      { rel: "icon", href: "/assets/ow/crest-icon-32.png", type: "image/png", sizes: "32x32" },
      { rel: "icon", href: "/assets/ow/crest-favicon.ico", sizes: "48x48" },
      { rel: "apple-touch-icon", href: "/assets/ow/crest-apple-180.png", sizes: "180x180" },
    ],
    meta: [
      { charset: "utf-8" },
      { name: "viewport", content: "width=device-width, initial-scale=1" },
      // The front site has one palette (design-next 325): the bar takes the night stage.
      { name: "theme-color", content: "#151c2e" },
    ],
  })
  app.use(router)
  app.use(head)
  return { app, router, head }
}
