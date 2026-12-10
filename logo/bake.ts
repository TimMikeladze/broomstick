// Bakes sweep.ascii.json into the frame files the TUI embeds.
//
//   bun logo/bake.ts                  # ohmyascii checkout at ../ohmyascii
//   OHMYASCII=~/src/ohmyascii bun logo/bake.ts
//
// Writes one file per size and theme. The light theme swaps in darker straw
// and dust so the broom keeps its contrast on a white terminal.
import { mkdtempSync, readFileSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join, resolve } from 'node:path'

const here = dirname(new URL(import.meta.url).pathname)
const checkout = resolve(process.env.OHMYASCII ?? join(here, '..', '..', 'ohmyascii'))
const piece = JSON.parse(readFileSync(join(here, 'sweep.ascii.json'), 'utf8'))

const light: Record<string, { color: string; shadow: string }> = {
  Floor: { color: '#b4b8c6', shadow: '#d6d9e2' },
  Dust: { color: '#6f7488', shadow: '#a9adbd' },
  Pile: { color: '#6f7488', shadow: '#a9adbd' },
  Handle: { color: '#a8662c', shadow: '#5a3416' },
  Binding: { color: '#c0392b', shadow: '#6a1a12' },
  Bristles: { color: '#b88a12', shadow: '#5a3e0c' },
}

const sizes = { full: [44, 12], compact: [24, 8] } as const
const work = mkdtempSync(join(tmpdir(), 'broomstick-logo-'))

for (const theme of ['dark', 'light'] as const) {
  const themed = structuredClone(piece)
  if (theme === 'light') {
    for (const object of themed.source.world.objects) Object.assign(object, light[object.name])
  }
  const path = join(work, `sweep-${theme}.ascii.json`)
  writeFileSync(path, JSON.stringify(themed))
  for (const [size, [cols, rows]] of Object.entries(sizes)) {
    const seconds = String(themed.source.world.duration)
    const bake = Bun.spawnSync(['bun', 'run', '--silent', 'cli', 'bake', path, '--format', 'json',
      '--cols', String(cols), '--rows', String(rows), '--aspect', '2', '--fps', '10',
      '--seconds', seconds, '--color', 'truecolor', '--bg', 'off'], { cwd: checkout })
    if (bake.exitCode !== 0) throw new Error(`bake ${size} ${theme}: ${bake.stderr}`)
    const out = join(here, `sweep-${size}-${theme}.json`)
    writeFileSync(out, bake.stdout)
    console.log(`${out} ${cols}x${rows}, ${JSON.parse(bake.stdout.toString()).frames.length} frames`)
  }
}
