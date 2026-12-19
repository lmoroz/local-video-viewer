<script setup>
  import { computed } from 'vue'
  import { useDocumentVisibility } from '@vueuse/core'
  import { makeStars } from '../lib/stars.js'

  const props = defineProps({
    // Runs the light animation (Home only); elsewhere the backdrop is static.
    animated: { type: Boolean, default: false }
  })

  // TEMPORARY (#58, concept review): pick a concept with
  // localStorage.setItem('lvv-backdrop-concept', 'nebula' | 'grid' | 'orbit') and a reload.
  const CONCEPTS = ['nebula', 'grid', 'orbit']
  const stored = localStorage.getItem('lvv-backdrop-concept')
  const concept = CONCEPTS.includes(stored) ? stored : CONCEPTS[0]

  // A hidden or minimised window keeps the animation paused where it was.
  const visibility = useDocumentVisibility()
  const running = computed(() => props.animated && visibility.value === 'visible')

  // Every animation advances in steps() on one shared clock instead of every
  // display frame: each frame with a change re-renders every backdrop-filter
  // (cards, headers) on top, which is what an animated backdrop costs. All
  // durations and delays are multiples of the step, so all layers change in
  // the same frame. Nebula and orbit: 20 Hz; grid: 25 Hz (its lines move faster).
  const STEP_20HZ = 0.05

  const dimStars = makeStars(260, 7, { rMin: 0.45, rMax: 1.5, oMin: 0.25, oMax: 0.8 })
  const brightStars = makeStars(36, 11, { rMin: 0.9, rMax: 2, oMin: 0.7, oMax: 1 })
  const skyStars = makeStars(140, 23, { rMin: 0.45, rMax: 1.4, oMin: 0.2, oMax: 0.75, yMax: 0.6 })
  const orbitStars = makeStars(150, 31, { rMin: 0.45, rMax: 1.3, oMin: 0.2, oMax: 0.7 })

  // Grid concept: static rays to the vanishing point; the cross lines run
  // from the horizon towards the viewer, staggered over one period.
  const rays = Array.from({ length: 41 }, (_, i) => 800 + (i - 20) * 260)
  // 12 lines, 3 s apart; bd-floor runs 36 s.
  const FLOOR_PERIOD = 36
  // The curve sampled by the bd-floor keyframes: 1 / distance, k = 10.
  const floorProgress = t => (1 / (1 + 10 * (1 - t)) - 1 / 11) / (1 - 1 / 11)
  const floorLines = Array.from({ length: 12 }, (_, i) => ({
    id: i,
    delay: `${(-i * FLOOR_PERIOD) / 12}s`,
    // Where the line stands when the animation is off (reduced motion).
    p: floorProgress(i / 12).toFixed(4)
  }))

  // Orbit concept: static rings around a "star" near the top right corner
  // (radii in vmax), a few planets riding them and one slowly turning dashed ring.
  const rings = [
    { r: 9 },
    { r: 16 },
    { r: 36 },
    { r: 50 },
    { r: 66, dashed: true },
    { r: 85 }
  ]
  // angle: where the planet starts (clockwise from 3 o'clock); 90–180° is on screen.
  const planets = [
    { r: 16, period: 70, angle: 120, size: 5, color: '#93c5fd' },
    { r: 36, period: 140, angle: 150, size: 7, color: '#c4b5fd' },
    { r: 50, period: 210, angle: 100, size: 4, color: '#67e8f9' },
    { r: 66, period: 300, angle: 165, size: 6, color: '#a5b4fc' }
  ].map(p => ({
    ...p,
    style: {
      animationDuration: `${p.period}s`,
      animationTimingFunction: `steps(${Math.round(p.period / STEP_20HZ)})`,
      animationDelay: `${(Math.round(((-p.angle / 360) * p.period) / STEP_20HZ) * STEP_20HZ).toFixed(2)}s`,
      // Where the planet stands when the animation is off (reduced motion).
      transform: `rotate(${p.angle}deg)`
    }
  }))
</script>

<template>
  <div
    class="app-backdrop"
    :class="[`app-backdrop--${concept}`, { 'is-running': running }]"
    aria-hidden="true">
    <!-- Concept 1: nebula clouds drifting over a star field -->
    <template v-if="concept === 'nebula'">
      <div class="bd-layer nebula-base" />
      <StarField
        class="bd-layer"
        :stars="dimStars" />
      <div class="bd-cloud bd-cloud--a bd-anim" />
      <div class="bd-cloud bd-cloud--b bd-anim" />
      <div class="bd-cloud bd-cloud--c bd-anim" />
      <StarField
        class="bd-layer bd-twinkle bd-anim"
        :stars="brightStars" />
    </template>

    <!-- Concept 2: a perspective grid floor running towards a glowing horizon -->
    <template v-else-if="concept === 'grid'">
      <div class="bd-layer grid-base" />
      <StarField
        class="bd-layer"
        :stars="skyStars" />
      <div class="grid-glow bd-anim" />
      <div class="grid-floor">
        <svg
          class="bd-layer"
          viewBox="0 0 1600 1000"
          preserveAspectRatio="none"
          xmlns="http://www.w3.org/2000/svg">
          <line
            v-for="x in rays"
            :key="x"
            x1="800"
            y1="0"
            :x2="x"
            y2="1000"
            vector-effect="non-scaling-stroke" />
        </svg>
        <div
          v-for="line in floorLines"
          :key="line.id"
          class="grid-line bd-anim"
          :style="{ animationDelay: line.delay, '--p': line.p }" />
      </div>
      <div class="grid-horizon" />
    </template>

    <!-- Concept 3: orbit rings of a star off the top right corner -->
    <template v-else>
      <div class="bd-layer orbit-base" />
      <div class="bd-layer orbit-dots" />
      <StarField
        class="bd-layer"
        :stars="orbitStars" />
      <div class="orbit-center">
        <div class="orbit-core bd-anim" />
        <div
          v-for="ring in rings"
          :key="ring.r"
          class="orbit-ring"
          :class="{ 'orbit-ring--dashed': ring.dashed }"
          :style="{ width: `${ring.r * 2}vmax`, height: `${ring.r * 2}vmax` }" />
        <div
          class="orbit-ring orbit-ring--turning bd-anim"
          style="width: 50vmax; height: 50vmax" />
        <div
          v-for="p in planets"
          :key="p.r"
          class="orbit-spin bd-anim"
          :style="p.style">
          <div
            class="orbit-planet"
            :style="{ left: `${p.r}vmax`, width: `${p.size}px`, height: `${p.size}px`, '--planet': p.color }" />
        </div>
      </div>
    </template>

    <div class="bd-layer bd-vignette" />
    <div class="bd-layer bd-noise" />
  </div>
</template>

<style scoped>
  .app-backdrop {
    position: fixed;
    inset: 0;
    z-index: -1;
    overflow: hidden;
    pointer-events: none;
    contain: strict;
    background: #04050b;
  }

  .bd-layer {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
  }

  /* Animations run only on Home, never with reduced motion; elsewhere they stay
     paused where they were, so leaving Home does not make the sky jump. */
  .app-backdrop .bd-anim {
    animation-play-state: paused;
  }

  .app-backdrop.is-running .bd-anim {
    animation-play-state: running;
  }

  .bd-vignette {
    background: radial-gradient(ellipse 75% 70% at 50% 45%, transparent 55%, rgb(0 0 0 / 0.45));
  }

  /* Static grain: hides gradient banding on the dark base. */
  .bd-noise {
    opacity: 0.05;
    background-image: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='200' height='200'%3E%3Cfilter id='n'%3E%3CfeTurbulence type='fractalNoise' baseFrequency='0.8' numOctaves='4' stitchTiles='stitch'/%3E%3C/filter%3E%3Crect width='100%25' height='100%25' filter='url(%23n)' opacity='0.6'/%3E%3C/svg%3E");
  }

  /* ---------- Concept 1: nebula ---------- */

  .nebula-base {
    background:
      radial-gradient(ellipse 80% 60% at 50% 110%, rgb(30 27 75 / 0.55), transparent 70%),
      linear-gradient(#03040a, #070815);
  }

  .bd-cloud {
    position: absolute;
    width: 80vmax;
    height: 80vmax;
    border-radius: 50%;
    will-change: transform;
  }

  .bd-cloud--a {
    left: -24vmax;
    top: -34vmax;
    background: radial-gradient(closest-side, rgb(139 92 246 / 0.5), rgb(124 58 237 / 0.16) 50%, transparent);
  }

  .bd-cloud--b {
    right: -30vmax;
    top: -4vmax;
    background: radial-gradient(closest-side, rgb(59 130 246 / 0.42), rgb(37 99 235 / 0.12) 55%, transparent);
  }

  .bd-cloud--c {
    left: 8vmax;
    bottom: -48vmax;
    background: radial-gradient(closest-side, rgb(20 184 166 / 0.34), rgb(13 148 136 / 0.09) 55%, transparent);
  }

  .bd-twinkle {
    will-change: opacity;
  }

  /* steps(N) applies to each keyframe segment: segment length / 0.05 s = 20 Hz.
     The drift keyframes sample an ease-in-out curve (0, .156, .5, .844, 1). */
  @media (prefers-reduced-motion: no-preference) {
    .bd-cloud--a {
      animation: bd-drift-a 70s steps(350) infinite alternate;
    }

    .bd-cloud--b {
      animation: bd-drift-b 90s steps(450) infinite alternate;
    }

    .bd-cloud--c {
      animation: bd-drift-c 80s steps(400) infinite alternate;
    }

    .bd-twinkle {
      animation: bd-twinkle 7s steps(140) infinite alternate;
    }
  }

  @keyframes bd-drift-a {
    25% {
      transform: translate3d(2.19vmax, 1.4vmax, 0) scale(1.023);
    }
    50% {
      transform: translate3d(7vmax, 4.5vmax, 0) scale(1.075);
    }
    75% {
      transform: translate3d(11.81vmax, 7.6vmax, 0) scale(1.127);
    }
    100% {
      transform: translate3d(14vmax, 9vmax, 0) scale(1.15);
    }
  }

  @keyframes bd-drift-b {
    25% {
      transform: translate3d(-1.87vmax, 1.87vmax, 0) scale(0.984);
    }
    50% {
      transform: translate3d(-6vmax, 6vmax, 0) scale(0.95);
    }
    75% {
      transform: translate3d(-10.13vmax, 10.13vmax, 0) scale(0.916);
    }
    100% {
      transform: translate3d(-12vmax, 12vmax, 0) scale(0.9);
    }
  }

  @keyframes bd-drift-c {
    25% {
      transform: translate3d(2.5vmax, -1.25vmax, 0) scale(1.016);
    }
    50% {
      transform: translate3d(8vmax, -4vmax, 0) scale(1.05);
    }
    75% {
      transform: translate3d(13.5vmax, -6.75vmax, 0) scale(1.084);
    }
    100% {
      transform: translate3d(16vmax, -8vmax, 0) scale(1.1);
    }
  }

  @keyframes bd-twinkle {
    from {
      opacity: 0.35;
    }
    to {
      opacity: 1;
    }
  }

  /* ---------- Concept 2: horizon grid ---------- */

  .grid-base {
    background: linear-gradient(#02030a 0%, #050818 45%, #0b1233 62%, #04060f 63%, #020308 100%);
  }

  .grid-glow {
    position: absolute;
    left: -10%;
    right: -10%;
    top: 38%;
    height: 48%;
    background: radial-gradient(50% 50% at 50% 50%, rgb(56 189 248 / 0.22), rgb(99 102 241 / 0.08) 45%, transparent 72%);
    will-change: opacity;
  }

  .grid-horizon {
    position: absolute;
    left: 0;
    right: 0;
    top: 62%;
    height: 1px;
    background: linear-gradient(90deg, transparent, rgb(125 211 252 / 0.55) 30%, rgb(186 230 253 / 0.8) 50%, rgb(125 211 252 / 0.55) 70%, transparent);
  }

  .grid-floor {
    position: absolute;
    left: 0;
    right: 0;
    top: 62%;
    bottom: 0;
    overflow: hidden;
    mask-image: linear-gradient(transparent, #000 30%);
  }

  .grid-floor line {
    stroke: rgb(56 189 248 / 0.28);
    stroke-width: 1px;
  }

  .grid-line {
    position: absolute;
    left: 0;
    right: 0;
    top: 0;
    height: 1px;
    transform-origin: 50% 0;
    transform: translateY(calc(var(--p) * 38vh)) scaleY(calc(0.4 + var(--p) * 2.1));
    background: linear-gradient(90deg, rgb(56 189 248 / 0.15), rgb(56 189 248 / 0.5) 25% 75%, rgb(56 189 248 / 0.15));
    will-change: transform;
  }

  /* 25 Hz: 36 s / 20 segments = 1.8 s = steps(45); 9 s = steps(225). */
  @media (prefers-reduced-motion: no-preference) {
    .grid-line {
      animation: bd-floor 36s steps(45) infinite;
    }

    .grid-glow {
      animation: bd-breathe 9s steps(225) infinite alternate;
    }
  }

  /* 1 / distance (k = 10): how a line on a flat floor approaches in perspective. */
  @keyframes bd-floor {
    0% {
      transform: translateY(0vh) scaleY(0.4);
    }
    5% {
      transform: translateY(0.181vh) scaleY(0.41);
    }
    10% {
      transform: translateY(0.38vh) scaleY(0.421);
    }
    15% {
      transform: translateY(0.6vh) scaleY(0.433);
    }
    20% {
      transform: translateY(0.844vh) scaleY(0.447);
    }
    25% {
      transform: translateY(1.118vh) scaleY(0.462);
    }
    30% {
      transform: translateY(1.425vh) scaleY(0.479);
    }
    35% {
      transform: translateY(1.773vh) scaleY(0.498);
    }
    40% {
      transform: translateY(2.171vh) scaleY(0.52);
    }
    45% {
      transform: translateY(2.631vh) scaleY(0.545);
    }
    50% {
      transform: translateY(3.167vh) scaleY(0.575);
    }
    55% {
      transform: translateY(3.8vh) scaleY(0.61);
    }
    60% {
      transform: translateY(4.56vh) scaleY(0.652);
    }
    65% {
      transform: translateY(5.489vh) scaleY(0.703);
    }
    70% {
      transform: translateY(6.65vh) scaleY(0.768);
    }
    75% {
      transform: translateY(8.143vh) scaleY(0.85);
    }
    80% {
      transform: translateY(10.133vh) scaleY(0.96);
    }
    85% {
      transform: translateY(12.92vh) scaleY(1.114);
    }
    90% {
      transform: translateY(17.1vh) scaleY(1.345);
    }
    95% {
      transform: translateY(24.067vh) scaleY(1.73);
    }
    100% {
      transform: translateY(38vh) scaleY(2.5);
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

  /* ---------- Concept 3: orbits ---------- */

  .orbit-base {
    background:
      radial-gradient(circle at 82% 9%, rgb(30 64 175 / 0.42), transparent 42%),
      radial-gradient(circle at 4% 96%, rgb(88 28 135 / 0.3), transparent 45%),
      linear-gradient(#04050b, #06070f);
  }

  .orbit-dots {
    background-image: radial-gradient(rgb(148 163 184 / 0.3) 1px, transparent 1.4px);
    background-size: 26px 26px;
    mask-image: radial-gradient(circle at 82% 9%, #000 10%, transparent 80%);
  }

  .orbit-center {
    position: absolute;
    left: 82%;
    top: 9%;
    width: 0;
    height: 0;
  }

  .orbit-core {
    position: absolute;
    left: -10vmax;
    top: -10vmax;
    width: 20vmax;
    height: 20vmax;
    border-radius: 50%;
    background: radial-gradient(closest-side, rgb(224 242 254 / 0.75), rgb(96 165 250 / 0.25) 22%, rgb(59 130 246 / 0.08) 50%, transparent);
    will-change: opacity;
  }

  .orbit-ring {
    position: absolute;
    left: 0;
    top: 0;
    border-radius: 50%;
    border: 1px solid rgb(148 163 184 / 0.22);
    transform: translate(-50%, -50%);
  }

  .orbit-ring--dashed {
    border-style: dashed;
    border-color: rgb(125 211 252 / 0.28);
  }

  .orbit-ring--turning {
    border: 2px dashed rgb(165 180 252 / 0.3);
    will-change: transform;
  }

  .orbit-spin {
    position: absolute;
    left: 0;
    top: 0;
    width: 0;
    height: 0;
    will-change: transform;
  }

  .orbit-planet {
    position: absolute;
    top: 0;
    border-radius: 50%;
    transform: translate(-50%, -50%);
    background: var(--planet);
    box-shadow:
      0 0 6px 1px var(--planet),
      0 0 18px 4px rgb(147 197 253 / 0.25);
  }

  /* 20 Hz; the planets' duration, steps and delay come from the script. */
  @media (prefers-reduced-motion: no-preference) {
    .orbit-spin {
      animation-name: bd-spin;
      animation-iteration-count: infinite;
    }

    .orbit-ring--turning {
      animation: bd-spin-ring 300s steps(6000) infinite;
    }

    .orbit-core {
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
</style>
