import { expect, test, vi } from "vitest"
import { createClient } from "@sjtu-ow/api"
import { afterAdminWrite } from "./use-action"

test("held-letter navigation wins over a successful action's return-to-list callback", async () => {
  const assign = vi.fn()
  const success = vi.fn()
  const client = createClient({ location: () => "/admin/tournaments/9/cancel/", assign, fetch: async () => Response.json({ saved: true, letters: { batch: "held-123", count: 2 } }) })
  const result = await client("POST", "/api/admin/tournaments/9/cancel", {})
  await afterAdminWrite(result, success)
  expect(assign).toHaveBeenCalledWith("/admin/letters/held-123/?back=%2Fadmin%2Ftournaments%2F9%2Fcancel%2F")
  expect(success).not.toHaveBeenCalled()
  await afterAdminWrite({ saved: true }, success)
  expect(success).toHaveBeenCalledOnce()
})
