// NUXT_GREETING in the app's environment fills runtimeConfig.greeting when the app runs.
export default defineNuxtConfig({
  compatibilityDate: "2025-07-15",
  telemetry: false,
  runtimeConfig: { greeting: "" },
});
