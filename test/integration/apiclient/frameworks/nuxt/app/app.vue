<template>
  <main>
    <p>{{ `ci-nuxt ${greeting}` }}</p>
    <button @click="n++">{{ `clicked ${n}` }}</button>
  </main>
</template>

<script setup>
const greeting = useRuntimeConfig().greeting;
const n = ref(0);
</script>
