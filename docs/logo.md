# Broomstick logo

![Broomstick](../logo/broomstick.svg)

Use [broom.svg](../logo/broom.svg) for the square mark and [broomstick.svg](../logo/broomstick.svg) for the animated logo with the name. Each sweep lasts two seconds. Browsers with reduced motion enabled show a still frame.

## Terminal

Press `r` to rescan. The broom sweeps beside the Overview summary until the scan finishes. Overview needs at least 24 rows and enough columns for the broom, a two-column gap and the longest summary line. If the summary needs the space, the broom disappears and the scan counters stay visible.

| Size | Where it appears |
| --- | --- |
| 36×12 | First scan, or a still broom when no scan is loaded |
| 24×8 | Overview, opening a saved scan and smaller welcome screens |
| 3×1 | Moving sparkle beside scanning, loading and deletion progress |

## Change the artwork

Edit the character grids in [sweep.ascii.json](../logo/sweep.ascii.json). The palette, movement and lettering are in [bake.ts](../logo/bake.ts).

```sh
bun logo/bake.ts
go test ./...
```

The script uses the compact grid for both SVGs. It packs pairs of grid rows into terminal block characters for light and dark terminals and writes a plain ASCII version for terminals without color. Go embeds the generated frames at build time. Commit the generated files with the source so building the app doesn't require Bun.
