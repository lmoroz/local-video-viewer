<script setup>
  import { SKY_HEIGHT, SKY_WIDTH } from '../lib/stars.js'

  defineProps({
    // [{ id, x, y, r, o, fill }] from makeStars
    stars: { type: Array, required: true }
  })
</script>

<template>
  <svg
    :viewBox="`0 0 ${SKY_WIDTH} ${SKY_HEIGHT}`"
    preserveAspectRatio="xMidYMid slice"
    xmlns="http://www.w3.org/2000/svg">
    <circle
      v-for="s in stars"
      :key="s.id"
      :cx="s.x"
      :cy="s.y"
      :r="s.r"
      :fill="s.fill"
      :fill-opacity="s.o" />
  </svg>
</template>
