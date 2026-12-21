import { defineConfig } from "cf/config";

// Static site for https://vivat-ai.com — deployed with `cf deploy ./public`
// from this directory (see site/README.md). The CLI's release binaries and
// update manifests are NOT served here; they live in the R2 bucket
// `vivat-releases` behind https://dl.vivat-ai.com.
export default defineConfig({
  accountId: "783846d6772453b87fbea8c5f6d76e37",
  worker: {
    name: "vivat-site",
    compatibilityDate: "2026-12-01",
    domains: ["vivat-ai.com", "www.vivat-ai.com"],
  },
});
