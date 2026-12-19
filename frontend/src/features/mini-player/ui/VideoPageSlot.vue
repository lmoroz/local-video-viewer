<script setup>
  import { useVideoPageSlot } from '@/features/mini-player/model/useMiniPlayer'

  // What the main layer of app/App.vue shows for a video route. The video page itself lives in the video
  // layer; this empty marker mounts after the previous page's leave transition, which is when the video
  // layer brings the video page into view.
  useVideoPageSlot()
</script>

<template>
  <div
    data-video-page-slot
    hidden />
</template>
