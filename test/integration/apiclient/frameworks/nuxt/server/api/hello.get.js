export default defineEventHandler(() => ({ greeting: useRuntimeConfig().greeting, node: process.version }));
