// bun logo/bake.ts
import { writeFileSync } from 'node:fs'
import art from './sweep.ascii.json'

// Dark and light palettes. Each ASCII cell is one square in the sprite.
const palette: Record<string, string[]> = {
  '#': ['#495782', '#20294b'],
  m: ['#96fff0', '#86f5e0'], t: ['#31d9c1', '#13c4b1'], b: ['#1495ad', '#147ca0'],
  p: ['#ffadc2', '#ff96ad'], r: ['#ff5077', '#f44368'],
  h: ['#fff7bd', '#fff7b1'], y: ['#ffdf60', '#ffda48'],
  g: ['#ffb233', '#ffac23'], o: ['#e77021', '#e67622'],
  '*': ['#c5a2ff', '#9061e8'], '+': ['#60e5cf', '#00a995'],
  '.': ['#8b99cf', '#7381ad'],
}
const fps = 10
const stroke = [0, -1, -2, -3, -4, -4, -4, -3, -2, -1, 0, 1, 2, 3, 4, 4, 4, 3, 2, 1]
const cols = { full: 36, compact: 24, inline: 3 }
type Size = keyof typeof cols

function draw(size: 'full' | 'compact', i: number) {
  const full = size === 'full'
  const width = cols[size], height = full ? 24 : 16
  const grid = Array.from({length: height}, () => Array<string>(width).fill(' '))
  const offset = stroke[i] * (full ? 1 : 0.5)
  const lift = i >= 8 && i <= 13 ? 1 : 0
  const left = full ? 7 : 4

  function sparkle(x: number, y: number, color: string, phase: number) {
    const t = (i + phase) % stroke.length
    if (t < 16) grid[y][x] = color
    if (t < 7) {
      grid[y][x-1] = grid[y][x+1] = grid[y-1][x] = grid[y+1][x] = color
    }
  }
  sparkle(left + 1, full ? 6 : 4, '*', 2)
  sparkle(width - left, full ? 15 : 11, '+', 12)
  grid[height-3][width-left-2] = '.'
  if (i < 9) grid[height-4][Math.max(0, left-i)] = 'g'

  // Pivot around the grip. The bristles lift on the way back.
  art[size].forEach((row, y) => {
    const x = left + Math.round(offset * y / (art[size].length - 1))
    const dy = Math.round(lift * y / (art[size].length - 1))
    for (let j = 0; j < row.length; j++) {
      if (row[j] !== ' ') grid[y + (full ? 1 : 0) - dy][x+j] = row[j]
    }
  })
  return grid
}

function color(key: string, theme: number, bg = false) {
  const rgb = palette[key][theme].slice(1).match(/../g)!.map(hex => parseInt(hex, 16))
  return '\x1b[' + (bg ? 48 : 38) + ';2;' + rgb.join(';') + 'm'
}

const reset = '\x1b[0m'
function ansi(size: Size, i: number, theme: number) {
  if (size === 'inline') {
    const pos = Math.round(1 - stroke[i] / 4)
    return [0, 1, 2].map(x => x === pos ? color(i < 10 ? '*' : '+', theme) + '✦' + reset : '·').join('')
  }
  const grid = draw(size, i)
  const lines = []
  // Pack two rows per terminal cell. Leave the surrounding terminal transparent.
  for (let y = 0; y < grid.length; y += 2) {
    let line = ''
    for (let x = 0; x < cols[size]; x++) {
      const top = grid[y][x], bottom = grid[y+1][x]
      if (top === ' ' && bottom === ' ') line += ' '
      else if (theme === 2) {
        const pair = top + bottom
        if (/[mtb]/.test(pair)) line += '/'
        else if (/[pr]/.test(pair)) line += '='
        else if (/[hygo]/.test(pair)) line += '|'
        else line += pair.trim()[0]
      }
      else if (top === bottom) line += color(top, theme) + '█' + reset
      else if (top === ' ') line += color(bottom, theme) + '▄' + reset
      else if (bottom === ' ') line += color(top, theme) + '▀' + reset
      else line += color(top, theme) + color(bottom, theme, true) + '▀' + reset
    }
    lines.push(line)
  }
  return lines.join('\n')
}

for (const size of ['full', 'compact', 'inline'] as const) {
  const themes = size === 'inline' ? ['dark', 'light'] : ['dark', 'light', 'plain']
  for (const [index, theme] of themes.entries()) {
    const frames = stroke.map((_, i) => ansi(size, i, index))
    const bake = { fps, cols: cols[size], rows: frames[0].split('\n').length, frames }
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

function sprite(i: number) {
  const paths = new Map<string, string>()
  draw('compact', i).forEach((row, y) => {
    for (const run of row.join('').matchAll(/(\S)\1*/g)) {
      const key = run[1], w = run[0].length
      paths.set(key, (paths.get(key) ?? '') + 'M' + run.index + ' ' + y + 'h' + w + 'v1h-' + w + 'z')
    }
  })
  return [...paths].map(([key, path]) => `<path fill="${palette[key][1]}" d="${path}"/>`).join('')
}

const mark = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="2 -2 20 20" width="200" height="200" role="img" aria-label="Broomstick">
<title>Broomstick</title>
${sprite(0)}
</svg>
`
writeFileSync(import.meta.dir + '/broom.svg', mark)

const frames = stroke.map((_, i) =>
  `<g class="frame" style="animation-delay:${(i - stroke.length) / fps}s">${sprite(i)}</g>`)
const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 810 180" width="810" height="180" role="img" aria-label="Broomstick">
<title>Broomstick</title>
<style>
.ink{fill:#192542}
@media (prefers-color-scheme:dark){.ink{fill:#eff4ff}}
.frame{opacity:0}
.frame:first-child{opacity:1}
@keyframes sweep{0%{opacity:1}${100 / stroke.length}%,100%{opacity:0}}
@media (prefers-reduced-motion:no-preference){.frame{animation:sweep ${stroke.length / fps}s steps(1,end) infinite}}
</style>
<g transform="translate(0 18) scale(9)">
${frames.join('\n')}
</g>
<path class="ink" transform="translate(219 58) scale(9)" d="${wordmark()}"/>
</svg>
`
writeFileSync(import.meta.dir + '/broomstick.svg', svg)
