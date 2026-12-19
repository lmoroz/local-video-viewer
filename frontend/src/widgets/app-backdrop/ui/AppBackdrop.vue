<script setup>
  import { computed } from 'vue'
  import { useDocumentVisibility } from '@vueuse/core'
  import { makeStars } from '../lib/stars.js'

  const props = defineProps({
    // Runs the light animation (Home only); elsewhere the backdrop is static.
    animated: { type: Boolean, default: false }
  })

  // A hidden window (minimised, or fully covered by other windows) keeps the
  // animation paused where it was.
  const visibility = useDocumentVisibility()
  const running = computed(() => props.animated && visibility.value === 'visible')

  // Every animation advances in steps() on one shared 20 Hz clock instead of
  // every display frame: each frame with a change re-renders every
  // backdrop-filter on top (cards, headers, title bar), which is what an
  // animated backdrop costs (measured in #58: 22 % GPU at 100 Hz, 4.5 % at
  // 20 Hz). All durations and delays are multiples of the step, so all layers
  // change in the same frame.
  const STEP = 0.05

  const stars = makeStars(150, 31, { rMin: 0.45, rMax: 1.3, oMin: 0.2, oMax: 0.7 })

  // Static rings around a "star" near the top right corner (radii in vmax).
  const rings = [{ r: 9 }, { r: 16 }, { r: 36 }, { r: 50 }, { r: 66, dashed: true }, { r: 85 }]

  // Planets riding the rings. angle: where a planet starts, clockwise from
  // 3 o'clock; roughly 90–200° is on screen.
  const planets = [
    { r: 16, period: 70, angle: 120, size: 5, color: '#93c5fd' },
    { r: 36, period: 140, angle: 150, size: 7, color: '#c4b5fd' },
    { r: 50, period: 210, angle: 100, size: 4, color: '#67e8f9' },
    { r: 66, period: 300, angle: 165, size: 6, color: '#a5b4fc' }
  ].map(p => ({
    ...p,
    style: {
      animationDuration: `${p.period}s`,
      animationTimingFunction: `steps(${Math.round(p.period / STEP)})`,
      animationDelay: `${(Math.round((-p.angle / 360) * (p.period / STEP)) * STEP).toFixed(2)}s`,
      // Where the planet stands when there is no animation (reduced motion).
      transform: `rotate(${p.angle}deg)`
    }
  }))
</script>

<template>
  <div
    class="app-backdrop"
    :class="{ 'is-running': running }"
    aria-hidden="true">
    <div class="bd-layer bd-base" />
    <div class="bd-layer bd-dots" />
    <StarField
      class="bd-layer"
      :stars="stars" />
    <div class="bd-center">
      <div class="bd-core bd-anim" />
      <div
        v-for="ring in rings"
        :key="ring.r"
        class="bd-ring"
        :class="{ 'bd-ring--dashed': ring.dashed }"
        :style="{ width: `${ring.r * 2}vmax`, height: `${ring.r * 2}vmax` }" />
      <div class="bd-ring bd-ring--turning bd-anim" />
      <div
        v-for="p in planets"
        :key="p.r"
        class="bd-spin bd-anim"
        :style="p.style">
        <div
          class="bd-planet"
          :style="{ left: `${p.r}vmax`, width: `${p.size}px`, height: `${p.size}px`, '--planet': p.color }" />
      </div>
    </div>
    <div class="bd-layer bd-vignette" />
    <div class="bd-layer bd-noise" />
  </div>
</template>

<style scoped>
  .app-backdrop {
    /* The window is translucent with an acrylic backdrop: a little of the desktop shows through. */
    --base-alpha: 0.84;
    position: fixed;
    inset: 0;
    z-index: -1;
    overflow: hidden;
    pointer-events: none;
    contain: strict;
  }

  .bd-layer {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
  }

  /* Animations run only on Home and never with reduced motion; elsewhere they
     stay paused where they were, so leaving Home does not make the sky jump. */
  .app-backdrop .bd-anim {
    animation-play-state: paused;
  }

  .app-backdrop.is-running .bd-anim {
    animation-play-state: running;
  }

  .bd-base {
    background:
      radial-gradient(circle at 82% 9%, rgb(30 64 175 / 0.42), transparent 42%),
      radial-gradient(circle at 4% 96%, rgb(88 28 135 / 0.3), transparent 45%),
      linear-gradient(rgb(4 5 11 / var(--base-alpha)), rgb(6 7 15 / var(--base-alpha)));
  }

  .bd-dots {
    background-image: radial-gradient(rgb(148 163 184 / 0.3) 1px, transparent 1.4px);
    background-size: 26px 26px;
    mask-image: radial-gradient(circle at 82% 9%, #000 10%, transparent 80%);
  }

  .bd-center {
    position: absolute;
    left: 82%;
    top: 9%;
    width: 0;
    height: 0;
  }

  .bd-core {
    position: absolute;
    left: -10vmax;
    top: -10vmax;
    width: 20vmax;
    height: 20vmax;
    border-radius: 50%;
    background: radial-gradient(closest-side, rgb(224 242 254 / 0.75), rgb(96 165 250 / 0.25) 22%, rgb(59 130 246 / 0.08) 50%, transparent);
    will-change: opacity;
  }

  .bd-ring {
    position: absolute;
    left: 0;
    top: 0;
    border-radius: 50%;
    border: 1px solid rgb(148 163 184 / 0.22);
    transform: translate(-50%, -50%);
  }

  .bd-ring--dashed {
    border-style: dashed;
    border-color: rgb(125 211 252 / 0.28);
  }

  .bd-ring--turning {
    width: 50vmax;
    height: 50vmax;
    border: 2px dashed rgb(165 180 252 / 0.3);
    will-change: transform;
  }

  /* A zero-size pivot at the star: rotating it carries the planet along its ring. */
  .bd-spin {
    position: absolute;
    left: 0;
    top: 0;
    width: 0;
    height: 0;
    will-change: transform;
  }

  .bd-planet {
    position: absolute;
    top: 0;
    border-radius: 50%;
    transform: translate(-50%, -50%);
    background: var(--planet);
    box-shadow:
      0 0 6px 1px var(--planet),
      0 0 18px 4px rgb(147 197 253 / 0.25);
  }

  .bd-vignette {
    background: radial-gradient(ellipse 75% 70% at 50% 45%, transparent 55%, rgb(0 0 0 / 0.45));
  }

  /* Static grain: hides gradient banding on the dark base. */
  .bd-noise {
    opacity: 0.05;
    background-image: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='200' height='200'%3E%3Cfilter id='n'%3E%3CfeTurbulence type='fractalNoise' baseFrequency='0.8' numOctaves='4' stitchTiles='stitch'/%3E%3C/filter%3E%3Crect width='100%25' height='100%25' filter='url(%23n)' opacity='0.6'/%3E%3C/svg%3E");
  }

  /* 20 Hz: steps(N) = duration / 0.05 s (per keyframe segment); the planets'
     duration, steps and delay come from the script. */
  @media (prefers-reduced-motion: no-preference) {
    .bd-spin {
      animation-name: bd-spin;
      animation-iteration-count: infinite;
    }

    .bd-ring--turning {
      animation: bd-spin-ring 300s steps(6000) infinite;
    }

    .bd-core {
      animation: bd-breathe 8s steps(160) infinite alternate;
    }
  }

  /* An explicit "from": an implicit one would start at the static rotate() fallback. */
  @keyframes bd-spin {
    from {
      transform: rotate(0);
    }
    to {
      transform: rotate(1turn);
    }
  }

  @keyframes bd-spin-ring {
    from {
      transform: translate(-50%, -50%) rotate(0);
    }
    to {
      transform: translate(-50%, -50%) rotate(1turn);
    }
  }

  @keyframes bd-breathe {
    from {
      opacity: 0.65;
    }
    to {
      opacity: 1;
    }
  }
</style>
