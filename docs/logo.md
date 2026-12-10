# Logo animation

The welcome screen, shown before a report is loaded, draws a broom sweeping dust toward a pile. The art is an [ohmyascii](https://ohmyascii.vercel.app) world in `logo/sweep.ascii.json`: a wood handle, a red binding and a straw head, shaded with glyph ramps and lit from the upper left. The straw uses ` .,;:|!` so the head reads as bristles rather than a solid cone.

```
              %##
               %#*
                %##
                 ###
                  %##
                   ###
                     ##
                     *##=
                      =!|||
           ,      ,' , !!|||||
         ,,  ,' '   ,  !!!|||||:  '
  ____________,'_____'_!!||||,'__,;;;;:_______
```

## Motion

One stroke lasts 2 seconds and loops. The broom pivots at the bristle tips, so they stay on the floor: it leans back and pushes right, then lifts slightly and returns. The pile on the right swells as each stroke arrives. The floor dust is static, which keeps the loop seamless.

## Where it shows

| Screen | Logo |
| --- | --- |
| First scan of a root | Full size, 44×12, counted from the scan's start |
| Opening a saved scan | Compact, 24×8 |
| First scan in a terminal too small for full size | Compact |
| No scan loaded | Full size, first frame, standing still |

Full size needs 47 columns and 13 spare rows, compact 27 columns and 9 rows. Below that no logo is drawn. The TUI ticks every 100ms while a scan or load runs, matching the bake's 10 frames per second. The no-scan screen redraws once a second, so it shows a still frame.

## Rebake

The TUI embeds baked frames, so editing the piece needs a rebake. The bake uses the ohmyascii terminal CLI from a checkout with its dependencies installed.

```sh
bun logo/bake.ts                          # checkout at ../ohmyascii
OHMYASCII=~/src/ohmyascii bun logo/bake.ts
```

This writes `logo/sweep-{full,compact}-{dark,light}.json`, each `{ fps, cols, rows, frames[] }` with truecolor escapes and no background. The light bake swaps in darker straw, dust and floor colors (set in `bake.ts`) so the broom keeps its contrast on a white terminal. Bubble Tea downsamples the colors on 256-color terminals.

To edit the piece by eye, open `logo/` in the ohmyascii studio under **Folder (agents) → Open folder**, or play it in a terminal from the checkout with `bun run cli /path/to/broomstick/logo/sweep.ascii.json --watch`.
