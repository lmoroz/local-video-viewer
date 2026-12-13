<script setup>
  import { ref, computed, onMounted, watch } from 'vue'
  import { DialogService } from '@bindings/github.com/lmoroz/local-video-viewer/internal/desktop'
  import { settings } from '@/entities/settings/model/useSettings'
  import { normalizePath, uniquePaths } from '@/shared/lib/libraryPath'

  const HISTORY_LIMIT = 10

  const props = defineProps({
    modelValue: {
      type: String,
      default: ''
    }
  })

  const emit = defineEmits(['update:modelValue', 'search'])

  const localPath = ref(props.modelValue)
  const showHistory = ref(false)
  const history = computed(() => settings.value.history ?? [])

  onMounted(() => {
    // History saved by earlier versions may hold one folder in several spellings.
    const cleaned = uniquePaths(history.value)
    if (cleaned.join('\n') !== history.value.join('\n')) settings.value.history = cleaned
  })

  watch(
    () => props.modelValue,
    newValue => {
      localPath.value = newValue
    }
  )

  const submitPath = () => {
    const path = normalizePath(localPath.value)
    if (!path) return

    localPath.value = path
    emit('update:modelValue', path)
    emit('search', path)

    addToHistory(path)
    showHistory.value = false
  }

  // The newest spelling of a folder goes first and replaces its older ones.
  const addToHistory = path => {
    settings.value.history = uniquePaths([path, ...history.value]).slice(0, HISTORY_LIMIT)
  }

  const openPath = path => {
    localPath.value = path
    submitPath()
  }

  let browsing = false

  // The native dialog is modal to this window; the flag covers the moment before it appears.
  const browseFolder = async () => {
    if (browsing) return
    browsing = true
    try {
      const picked = await DialogService.PickFolder(normalizePath(localPath.value), '')
      if (picked) openPath(picked)
    } catch (err) {
      console.error('[PickFolder]', err)
    } finally {
      browsing = false
    }
  }

  const removeFromHistory = index => {
    settings.value.history = history.value.filter((_, i) => i !== index)
  }

  // The popup follows clicks and typing as well as focus: after a submit the field keeps focus,
  // so a second click fires no `focus` event.
  const openHistory = () => {
    showHistory.value = true
  }

  const closeHistory = () => {
    showHistory.value = false
  }
</script>

<template>
  <div class="relative w-full max-w-2xl mx-auto">
    <div class="flex gap-2">
      <input
        v-model="localPath"
        type="text"
        placeholder="Enter path to playlists folder and press Enter..."
        class="w-full px-4 py-2 text-white bg-gray-800 border border-gray-700 rounded-lg focus:outline-none focus:ring-2 focus:ring-blue-500 placeholder-gray-500"
        @focus="openHistory"
        @click="openHistory"
        @input="openHistory"
        @blur="closeHistory"
        @keydown.enter="submitPath"
        @keydown.esc="closeHistory" />

      <JustButton
        label="Browse for a folder"
        @click="browseFolder">
        <i class="bi bi-folder2-open text-lg" />
      </JustButton>
    </div>

    <!-- History Popup: mousedown.prevent keeps focus in the field while picking, removing or scrolling -->
    <div
      v-if="showHistory && history.length > 0"
      class="absolute z-9999 w-full mt-1 bg-gray-800 border border-gray-700 rounded-lg shadow-lg max-h-60 overflow-y-auto"
      @mousedown.prevent>
      <ul>
        <li
          v-for="(item, index) in history"
          :key="index"
          class="flex text-gray-300 items-center hover:bg-gray-700">
          <div
            class="px-4 py-2 cursor-pointer truncate w-100 flex-grow"
            @mousedown.prevent="openPath(item)">
            {{ item }}
          </div>
          <button
            @click.stop.prevent="removeFromHistory(index)"
            class="text-gray-400 hover:text-red-500 ml-2 cursor-pointer px-2 hover:bg-gray-600 rounded-sm my-2 me-2">
            &times;
          </button>
        </li>
      </ul>
    </div>
  </div>
</template>
