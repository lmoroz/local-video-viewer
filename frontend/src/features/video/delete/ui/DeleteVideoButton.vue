<script setup>
  // Asks to delete a video; the page opens DeleteVideoDialog on click. On a card or a list row it lies over the link
  // (a sibling: no button inside a link), in an element with the class star-host, and shows while that is hovered.
  // A middle click does nothing, as on StarToggle.
  defineProps({
    // overlay: a round button on a thumbnail; icon: a bare icon; pill: an icon with a label.
    variant: {
      type: String,
      default: 'icon'
    }
  })

  // Declared so the listener is not also applied to the root element (it would fire twice per click).
  defineEmits(['click'])

  const VARIANTS = {
    icon: 'reveal w-9 h-9 justify-center rounded-lg text-lg hover:bg-gray-700/70',
    overlay: 'reveal w-8 h-8 justify-center rounded-full border border-white/10 bg-black/60 backdrop-blur-md hover:bg-black/85',
    pill: 'gap-2 px-3.5 py-1.5 rounded-full border border-gray-600/60 bg-gray-800/80 text-sm whitespace-nowrap hover:bg-gray-700/90'
  }
</script>

<template>
  <button
    type="button"
    class="inline-flex shrink-0 items-center text-gray-300 hover:text-red-400 transition cursor-pointer"
    :class="VARIANTS[variant]"
    title="Delete the video from disk"
    aria-label="Delete the video from disk"
    @click.prevent.stop="$emit('click')"
    @mousedown.middle.prevent
    @auxclick.prevent.stop>
    <i class="bi bi-trash" />
    <span v-if="variant === 'pill'">Delete</span>
  </button>
</template>

<style scoped>
  .reveal {
    opacity: 0;
  }

  .star-host:hover .reveal,
  .reveal:focus-visible {
    opacity: 1;
  }
</style>
