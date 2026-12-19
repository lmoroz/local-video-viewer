// Star fields for the backdrop: generated once from a fixed seed, so the sky
// is the same on every start and rasterised only once (no per-frame work).

// The SVG viewBox the stars are placed in; the layer covers the window with
// preserveAspectRatio="xMidYMid slice".
export const SKY_WIDTH = 1600
export const SKY_HEIGHT = 1000

const TINTS = ['#ffffff', '#ffffff', '#ffffff', '#dbe7ff', '#c7d7fe', '#ffeedd']

// mulberry32: a tiny deterministic PRNG.
const random = seed => {
  let a = seed >>> 0
  return () => {
    a = (a + 0x6d2b79f5) >>> 0
    let t = a
    t = Math.imul(t ^ (t >>> 15), t | 1)
    t ^= t + Math.imul(t ^ (t >>> 7), t | 61)
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296
  }
}

/**
 * @param {number} count
 * @param {number} seed
 * @param {{ rMin: number, rMax: number, oMin: number, oMax: number, yMax?: number }} opts
 *   radius and opacity ranges; yMax limits the stars to the top part of the sky (0..1)
 */
export const makeStars = (count, seed, { rMin, rMax, oMin, oMax, yMax = 1 }) => {
  const rnd = random(seed)
  return Array.from({ length: count }, (_, i) => ({
    id: i,
    x: +(rnd() * SKY_WIDTH).toFixed(1),
    y: +(rnd() * SKY_HEIGHT * yMax).toFixed(1),
    // Cubed: most stars are small, a few are bright.
    r: +(rMin + rnd() ** 3 * (rMax - rMin)).toFixed(2),
    o: +(oMin + rnd() * (oMax - oMin)).toFixed(2),
    fill: TINTS[Math.floor(rnd() * TINTS.length)]
  }))
}
