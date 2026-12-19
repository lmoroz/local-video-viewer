<script setup>
  import { computed, nextTick, ref, watch } from 'vue'
  import { formatTime } from '@/shared/lib/utils.js'

  // The bookmarks of the video, by position: a click seeks, the note is edited in place.
  const props = defineProps({
    bookmarks: {
      type: Array,
      default: () => []
    },
    // The bookmark whose note is being edited (v-model:edit-id). The page sets it for a bookmark it has just added,
    // which shows up with the next favorites:changed event.
    editId: {
      type: String,
      default: ''
    }
  })

  // out-of-view: the field to edit is not on screen (theatre mode, a scrolled page); editing is dropped, so that
  // typing does not go into a field the user does not see, and the page confirms the bookmark otherwise.
  const emit = defineEmits(['seek', 'add', 'update', 'remove', 'update:editId', 'out-of-view'])

  // The same limit as favorites.MaxNoteLength on the Go side.
  const MAX_NOTE_LENGTH = 500

  const draft = ref('')
  let input = null
  const setInput = el => (input = el)

  const editing = computed(() => (props.bookmarks.some(b => b.id === props.editId) ? props.editId : ''))

  // Brings the field into the panel's own scrolling list (that moves nothing else), then tells whether it is inside
  // the window, below the title bar.
  const revealInPanel = el => {
    const panel = el.closest('.bookmarks')
    if (!panel) return
    const top = panel.firstElementChild.getBoundingClientRect().bottom // below the sticky panel header
    const bottom = panel.getBoundingClientRect().bottom
    const rect = el.getBoundingClientRect()
    if (rect.top < top) panel.scrollTop -= top - rect.top + 8
    else if (rect.bottom > bottom) panel.scrollTop += rect.bottom - bottom + 8
  }
  const isInView = el => {
    const rect = el.getBoundingClientRect()
    const wrapper = el.closest('div.wrapper')
    // The page's sticky header covers the top of the scrolling area.
    const header = wrapper?.querySelector('.sticky.top-0')
    const top = Math.max(wrapper?.getBoundingClientRect().top ?? 0, header?.getBoundingClientRect().bottom ?? 0)
    return rect.height > 0 && rect.top >= top && rect.bottom <= window.innerHeight
  }

  watch(
    editing,
    async id => {
      if (!id) return
      draft.value = props.bookmarks.find(b => b.id === id)?.note ?? ''
      await nextTick()
      if (!input || editing.value !== id) return
      revealInPanel(input)
      // A focused field would scroll the page (and the player) to itself.
      if (!isInView(input)) {
        emit('update:editId', '')
        emit('out-of-view', id)
        return
      }
      input.focus({ preventScroll: true })
      input.select()
    },
    { immediate: true }
  )

  const startEdit = bookmark => emit('update:editId', bookmark.id)

  // Enter and leaving the field save; the field goes away once editId is cleared, and a blur that follows finds
  // nothing to save.
  const commit = bookmark => {
    if (props.editId !== bookmark.id) return
    const note = draft.value.trim()
    if (note !== bookmark.note) emit('update', bookmark.id, note)
    emit('update:editId', '')
  }

  const cancel = () => emit('update:editId', '')
</script>

<template>
  <div
    v-if="bookmarks.length > 0"
    class="bookmarks bg-linear-to-b from-gray-900/95 to-transparent border border-gray-600 overflow-y-auto flex-shrink-0 custom-scrollbar rounded-xl">
    <div class="p-4 border-b border-gray-700 font-semibold bg-gray-900/95 sticky top-0 z-10 flex items-center justify-between">
      <span class="flex items-center gap-2">
        <i class="bi bi-bookmark-fill text-amber-400" />
        Bookmarks ({{ bookmarks.length }})
      </span>
      <button
        type="button"
        class="w-10 h-10 rounded-lg bg-transparent hover:bg-gray-700 inline-flex items-center justify-center cursor-pointer"
        title="Add a bookmark at the current time (b)"
        aria-label="Add a bookmark at the current time"
        @click="emit('add')">
        <i class="bi bi-bookmark-plus text-lg text-white" />
      </button>
    </div>
    <ul>
      <li
        v-for="bookmark in bookmarks"
        :key="bookmark.id"
        class="group/bookmark flex items-start gap-3 px-3 py-2 hover:bg-gray-700 cursor-pointer text-sm transition-colors border-b border-gray-700/50 last:border-0"
        :class="{ 'bg-gray-700/50': editing === bookmark.id }"
        :title="editing === bookmark.id ? '' : `Play from ${formatTime(bookmark.seconds)}`"
        @click="editing !== bookmark.id && emit('seek', bookmark.seconds)">
        <span class="font-mono shrink-0 p-1 bg-black/90 text-amber-300 font-medium rounded-sm">
          {{ formatTime(bookmark.seconds) }}
        </span>

        <div class="flex-1 min-w-0 self-center">
          <input
            v-if="editing === bookmark.id"
            :ref="setInput"
            v-model="draft"
            type="text"
            :maxlength="MAX_NOTE_LENGTH"
            placeholder="Note"
            aria-label="Bookmark note"
            class="w-full bg-gray-950 border border-gray-600 focus:border-amber-400 rounded px-2 py-1 text-sm text-white outline-none"
            @click.stop
            @keydown.enter.prevent="commit(bookmark)"
            @keydown.esc.prevent.stop="cancel"
            @blur="commit(bookmark)" />
          <div
            v-else-if="bookmark.note"
            class="text-gray-200 break-words">
            {{ bookmark.note }}
          </div>
          <div
            v-else
            class="text-gray-500 italic">
            No note
          </div>
        </div>

        <div
          v-if="editing !== bookmark.id"
          class="flex shrink-0 opacity-0 group-hover/bookmark:opacity-100 focus-within:opacity-100 transition-opacity">
          <button
            type="button"
            class="w-8 h-8 rounded hover:bg-gray-600 inline-flex items-center justify-center text-gray-300 hover:text-white cursor-pointer"
            title="Edit the note"
            aria-label="Edit the note"
            @click.stop="startEdit(bookmark)">
            <i class="bi bi-pencil" />
          </button>
          <button
            type="button"
            class="w-8 h-8 rounded hover:bg-gray-600 inline-flex items-center justify-center text-gray-300 hover:text-red-400 cursor-pointer"
            title="Delete the bookmark"
            aria-label="Delete the bookmark"
            @click.stop="emit('remove', bookmark.id)">
            <i class="bi bi-trash" />
          </button>
        </div>
      </li>
    </ul>
  </div>
</template>

<style scoped>
  .bookmarks {
    max-height: min(22rem, calc(100vh - 200px));
  }
</style>
