import { defineConfig } from "vitest/config";

export default defineConfig({
  test: {
    include: ["packages/api/client.test.ts"],
  },
});
