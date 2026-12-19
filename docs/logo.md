# Broomstick logo

![Broomstick](../logo/broomstick.svg)

Use [broom.svg](../logo/broom.svg) for the square mark and [broomstick.svg](../logo/broomstick.svg) for the animated logo with the name. Both use the compact terminal drawing and switch palettes with the background preference. The animation takes two seconds per sweep. Browsers with reduced motion enabled show the middle of the stroke.

## Terminal

| Size | Where it appears |
| --- | --- |
| 44×12 | First scan, or a still broom when no scan is loaded |
| 24×8 | Opening a saved scan, or when the larger drawing doesn't fit |
| 8×1 | Title bar, progress messages and short terminals |

The title bar broom sweeps while a background scan runs. The percentage next to Scanning uses the previous scan's entry count. The broom also appears while reading folders, history and APFS data, checking paths to mark and deleting queued items.

## Change the artwork

Edit the rows in [sweep.ascii.json](../logo/sweep.ascii.json). The palette, movement and lettering are in [bake.ts](../logo/bake.ts).

```sh
bun logo/bake.ts
go test ./...
```

The script writes the SVGs and the light and dark ANSI frames in `logo/`. Commit the generated files with the source. Go embeds the frames at build time, so building the app doesn't require Bun.
