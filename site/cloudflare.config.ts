import { defineConfig } from "cf/config";

// Legacy static landing reference (vivat 0.1.x). Since 0.2 the apex
// https://vivat-ai.com (landing + portal + installers) is served by the gateway
// through Cloudflare Tunnel, and www redirects to the apex. No custom domains
// are bound here — do NOT reattach vivat-ai.com / www.vivat-ai.com to this
// Worker. The CLI's release binaries and update manifests live in the R2 bucket
// `vivat-releases` behind https://dl.vivat-ai.com.
export default defineConfig({
  accountId: "783846d6772453b87fbea8c5f6d76e37",
  worker: {
    name: "vivat-site",
    compatibilityDate: "2026-12-01",
  },
});
