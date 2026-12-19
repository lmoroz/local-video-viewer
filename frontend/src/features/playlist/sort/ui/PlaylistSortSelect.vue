<script setup>
  import { PLAYLIST_SORT_OPTIONS, usePlaylistSort } from '../model/usePlaylistSort'

  const props = defineProps({
    playlistId: {
      type: String,
      required: true
    },
    // Smaller paddings and font for the video page sidebar header.
    compact: {
      type: Boolean,
      default: false
    }
  })

  const sortBy = usePlaylistSort(() => props.playlistId)
</script>

<template>
  <label
    class="flex min-w-0 items-center text-gray-300"
    :class="compact ? 'gap-1.5 text-sm' : 'gap-3'"
    title="Sort order">
    <i
      class="bi bi-filter"
      :class="compact ? 'text-xl' : 'text-2xl'" />
    <span class="relative min-w-0">
      <select
        v-model="sortBy"
        class="max-w-full bg-gray-900/95 border-gray-800 rounded-md shadow-sm focus:border-blue-500 focus:ring-blue-500 appearance-none"
        :class="compact ? 'py-1 pl-2 pr-7' : 'py-2 pl-3 pr-10'">
        <option
          v-for="option in PLAYLIST_SORT_OPTIONS"
          :key="option.value"
          :value="option.value">
          {{ option.label }}
        </option>
      </select>
      <span class="pointer-events-none absolute inset-y-0 right-0 flex items-center px-2 text-gray-400">
        <i class="bi bi-chevron-down" />
      </span>
    </span>
  </label>
</template>
