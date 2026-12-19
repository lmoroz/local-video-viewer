<script setup>
  import { onBeforeMount, onBeforeUnmount, onMounted, ref } from 'vue'
  import { fadeIn, fadeOut } from '@/shared/lib/animations.js'
  import { scrollToTop } from '@/shared/lib/scrollRestoration'
  import useMuddleClickHandler from '@/shared/lib/useMuddleClickHandler.js'
  import useExternalLinks from '@/shared/lib/useExternalLinks.js'
  import { useVideoLayer } from '@/features/mini-player/model/useMiniPlayer'

  onBeforeMount(() => {
    document.addEventListener('auxclick', useMuddleClickHandler)
    document.addEventListener('click', useExternalLinks)
    document.addEventListener('auxclick', useExternalLinks)
  })
  onBeforeUnmount(() => {
    document.removeEventListener('auxclick', useMuddleClickHandler)
    document.removeEventListener('click', useExternalLinks)
    document.removeEventListener('auxclick', useExternalLinks)
  })

  onMounted(() => document.body.classList.add('is-desktop'))

  const wrapper = ref(null)
  const { layerRoute } = useVideoLayer(wrapper)

  // The video page's slot is an empty marker: it neither fades nor delays the next page.
  const isVideoPageSlot = el => el.hasAttribute?.('data-video-page-slot')
  const onEnter = (el, done) => (isVideoPageSlot(el) ? done() : fadeIn(el, done))
  const onLeave = (el, done) => (isVideoPageSlot(el) ? done() : fadeOut(el, done))
</script>

<template>
  <AppBackdrop :animated="$route.name === 'Home'" />
  <WindowTitleBar />
  <div
    ref="wrapper"
    class="wrapper">
    <!-- Every page but the video page. A video route shows VideoPageSlot here, which mounts once the
         previous page has faded out: the cue for the video layer to bring the video page into view. -->
    <router-view v-slot="{ Component, route }">
      <transition
        @before-enter="scrollToTop(route)"
        @enter="onEnter"
        @leave="onLeave"
        v-bind:css="false"
        mode="out-in">
        <keep-alive include="HomePage">
          <VideoPageSlot v-if="route.name === 'Video'" />
          <component
            v-else
            :is="Component" />
        </keep-alive>
      </transition>
    </router-view>

    <!-- The video page. It stays mounted behind a page with meta.keepsVideo, where its player becomes the
         corner mini-player (features/mini-player): a <video> taken out of the document would pause. -->
    <router-view
      v-if="layerRoute"
      :route="layerRoute"
      v-slot="{ Component }">
      <transition
        appear
        @enter="fadeIn"
        v-bind:css="false">
        <component :is="Component" />
      </transition>
    </router-view>
  </div>
</template>
