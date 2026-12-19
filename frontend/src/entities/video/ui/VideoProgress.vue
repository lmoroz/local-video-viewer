<script setup>
  import { computed } from 'vue'
  import { getProgressState } from '../model/progress'

  // Overlay for a video thumbnail (the parent is `relative`): progress bar at the bottom, "watched" mark at the top right.
  const props = defineProps({
    video: {
      type: Object,
      required: true
    },
    // Icon-only mark for small thumbnails (video page sidebar).
    compact: {
      type: Boolean,
      default: false
    }
  })

  const state = computed(() => getProgressState(props.video))
</script>

<template>
  <template v-if="state.percent > 0">
    <div class="pointer-events-none absolute inset-x-0 bottom-0 z-20 h-1.5 bg-black/50">
      <div
        class="h-full bg-red-600"
        :style="{ width: `${state.percent}%` }" />
    </div>
    <div
      v-if="state.watched"
      class="absolute z-20 flex items-center gap-1 rounded bg-black/75 font-medium text-white"
      :class="compact ? 'top-0.5 right-0.5 px-1 text-[10px]' : 'top-2 right-2 px-1.5 py-0.5 text-xs'"
      title="Watched">
      <i class="bi bi-check-lg text-green-400" />
      <span v-if="!compact">Watched</span>
    </div>
  </template>
</template>
