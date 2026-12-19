// bun logo/bake.ts
import { writeFileSync } from 'node:fs'
import art from './sweep.ascii.json'

const palette = {
  mint:   ['#61f5d0', '#008373'],
  blue:   ['#56bfff', '#1768bf'],
  rose:   ['#ff7396', '#d02e62'],
  coral:  ['#ff9770', '#b74227'],
  lemon:  ['#ffe58c', '#996000'],
  gold:   ['#ffb747', '#bc5500'],
  violet: ['#be98ff', '#7744ce'],
  trail:  ['#7b86b2', '#747e9c'],
  ink:    ['#eff4ff', '#192542'],
}
type Color = keyof typeof palette
type Run = { x: number, y: number, color: Color, text: string }
const cols = { full: 44, compact: 24, inline: 8 }
const rows = { full: art.full.length, compact: art.compact.length, inline: 1 }
type Size = keyof typeof cols
const fps = 10
// The head moves left along the floor, pauses, then lifts for the return.
const stroke = [6, 5, 4, 2, 0, -2, -4, -5, -6, -6, -6, -5, -4, -2, 0, 2, 4, 5, 6, 6]

function draw(size: Size, frame: number) {
  const runs: Run[] = []
  function put(x: number, y: number, color: Color, text: string) {
    runs.push({ x, y, color, text })
  }
  if (size === 'inline') {
    const row = art.inline[Math.floor(frame * art.inline.length / stroke.length)]
    const colors: Record<string, Color> = { '/': 'gold', '=': 'rose', '-': 'mint', '*': 'violet', '.': 'blue', '+': 'blue' }
    for (const [x, ch] of [...row].entries()) {
      if (ch !== ' ') put(x, 0, colors[ch], ch)
    }
    return runs
  }

  const full = size === 'full'
  const floor = art[size].length - 1
  const offset = Math.round(stroke[frame] * (full ? 1 : 0.5))
  const lift = frame >= 12 && frame <= 16 ? 1 : 0
  const left = (full ? 12 : 5) + offset
  const binding = art[size].findIndex(row => row.includes('='))
  for (let y = 0; y <= floor; y++) {
    const row = art[size][y]
    const text = row.trimStart()
    const x = left + row.length - text.length
    if (y < binding) {
      // Keep the grip up as the bristles swing back.
      if (y === binding - lift) continue
      put(x - lift, y, 'mint', text[0])
      put(x + 1 - lift, y, 'blue', text.slice(1))
    } else if (text.includes('=')) {
      put(x, y - lift, y === binding ? 'rose' : 'coral', text)
    } else {
      if (y === floor && frame >= 3 && frame <= 9) put(x - 1, y, 'lemon', '/')
      const mid = Math.ceil(text.length / 2)
      put(x, y - lift, 'lemon', text.slice(0, mid))
      put(x + mid, y - lift, 'gold', text.slice(mid))
    }
  }
  const spark = (phase: number) => ['.', '+', '*', '+', '.'][Math.floor((frame + phase) % stroke.length / 4)]
  put(full ? 9 : 4, 2, 'violet', spark(8))
  put(full ? 36 : 21, 4, 'mint', spark(1))
  put(left - 1, floor - 2, 'blue', spark(5))
  put(left + (full ? 15 : 11), floor - 1, 'violet', spark(13))
  if (full) put(left + 16, floor, 'trail', lift ? '____' : '----..')
  else if (lift) put(left + 3, floor, 'trail', '____')
  if (frame < 12) {
    put(left - 2, floor, 'gold', '.')
    put(left - (full ? 5 : 2), floor - 1, 'coral', frame < 6 ? '.' : '*')
  }
  return runs
}

function ansi(size: Size, runs: Run[], theme: number) {
  const lines = Array<string>(rows[size]).fill('')
  const ends = lines.map(() => 0)
  for (const {x, y, color, text} of runs.toSorted((a, b) => a.x - b.x)) {
    const rgb = palette[color][theme].slice(1).match(/../g)!.map(hex => parseInt(hex, 16))
    lines[y] += ' '.repeat(x - ends[y]) + '\x1b[38;2;' + rgb.join(';') + 'm' + text
    ends[y] = x + text.length
  }
  return lines.map((line, y) => line + '\x1b[0m' + ' '.repeat(cols[size] - ends[y])).join('\n')
}

for (const size of ['full', 'compact', 'inline'] as const) {
  const frames = stroke.map((_, i) => draw(size, i))
  for (const [index, theme] of ['dark', 'light'].entries()) {
    const bake = { fps, cols: cols[size], rows: rows[size],
      frames: frames.map(runs => ansi(size, runs, index)) }
    writeFileSync(import.meta.dir + '/sweep-' + size + '-' + theme + '.json', JSON.stringify(bake) + '\n')
  }
}

// Pixel lettering keeps the wordmark independent of the viewer's fonts.
const letters: Record<string, string[]> = {
  B: ['##### ', '##  ##', '##  ##', '##### ', '##  ##', '##  ##', '##### '],
  r: ['     ', '     ', '## ##', '#### ', '##   ', '##   ', '##   '],
  o: ['      ', '      ', ' #### ', '##  ##', '##  ##', '##  ##', ' #### '],
  m: ['        ', '        ', '### ### ', '## ## ##', '## ## ##', '## ## ##', '## ## ##'],
  s: ['     ', '     ', ' ####', '##   ', ' ### ', '   ##', '#### '],
  t: [' ##  ', ' ##  ', '#####', ' ##  ', ' ##  ', ' ##  ', '  ###'],
  i: ['##', '  ', '##', '##', '##', '##', '##'],
  c: ['     ', '     ', ' ####', '##   ', '##   ', '##   ', ' ####'],
  k: ['##    ', '##    ', '##  ##', '## ## ', '####  ', '## ## ', '##  ##'],
}

function wordmark() {
  let x = 0, path = ''
  for (const char of 'Broomstick') {
    const glyph = letters[char]
    glyph.forEach((line, y) => {
      for (const run of line.matchAll(/#+/g)) {
        const width = run[0].length
        path += 'M' + (x + run.index) + ' ' + y + 'h' + width + 'v1h-' + width + 'z'
      }
    })
    x += glyph[0].length + 1
  }
  return path
}

function colors(theme: number) {
  return Object.entries(palette).map(([name, pair]) => '.' + name + '{fill:' + pair[theme] + '}').join('')
}

function sprite(i: number) {
  return draw('compact', i).map(({x, y, text, color}) =>
    `<text x="${x * 10}" y="${y * 20 + 17}" class="${color}">${text}</text>`).join('')
}

const style = `${colors(1)}
@media (prefers-color-scheme:dark){${colors(0)}}
text{font:bold 17px Menlo,Consolas,monospace;white-space:pre}`

const mark = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="20 -20 200 200" width="200" height="200" role="img" aria-label="Broomstick">
<title>Broomstick</title>
<style>${style}</style>
${sprite(4)}
</svg>
`
writeFileSync(import.meta.dir + '/broom.svg', mark)

const frames = stroke.map((_, i) =>
  `<g class="frame" style="animation-delay:${(i - stroke.length) / fps}s">${sprite(i)}</g>`)
const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 840 184" width="840" height="184" role="img" aria-label="Broomstick">
<title>Broomstick</title>
<style>
${style}
.frame{opacity:0}
.frame:nth-child(5){opacity:1}
@keyframes sweep{0%{opacity:1}${100 / stroke.length}%,100%{opacity:0}}
@media (prefers-reduced-motion:no-preference){.frame{animation:sweep ${stroke.length / fps}s steps(1,end) infinite}}
</style>
<g transform="translate(0 12)">
${frames.join('\n')}
</g>
<g transform="translate(248 58) scale(9)" shape-rendering="crispEdges">
<path class="ink" d="${wordmark()}"/>
</g>
</svg>
`
writeFileSync(import.meta.dir + '/broomstick.svg', svg)
