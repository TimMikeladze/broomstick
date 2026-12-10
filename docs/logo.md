# Logo animations

The welcome screen, shown before a report is loaded, draws an ASCII logo above its text. Frames come from `tui_logo.go` and are pure functions of a frame number. The TUI ticks every 100ms while a scan or load runs, so the animations play at 10 frames per second and stop when nothing is running.

## Sweep

The wordmark ("broomstick" in the FIGlet small font) over a broom that crosses a dusty floor. Dust ahead of the bristles stays put and dust behind it is collected into a pile that grows in front of the broom. At the right edge the pile puffs up and away, then the dust settles back speck by speck. One cycle is 67 frames, about 6.7 seconds.

```
   _                               _    _      _
  | |__  _ _  ___  ___  _ __   ___| |_ (_) __ | |__
  | '_ \| '_|/ _ \/ _ \| '  \ (_-<|  _|| |/ _|| / /
  |_.__/|_|  \___/\___/|_|_|_|/__/ \__||_|\__||_\_\

                        o
                         \
                          \
                          _\_
                        //'//.:;.    `   '.    `  :
  ─────────────────────────────────────────────────
```

It plays during the first scan of a root, counted from the scan's start. It needs 52 columns and 12 spare rows. With no scan loaded, the same canvas stands still at frame 0: the wordmark over an unswept floor.

## Swish

A compact broom, 4 rows by 22 columns, rocking in place. The handle's top stays put while the bristles swing right, flick dust, swing left and flick dust the other way. One cycle is 12 frames.

```
          \               |               /
           \              |              /
           _\_           _|_   .'      _/_
          ////,         /|||\         ,\\\\
```

It plays while a saved scan opens, and during a first scan when the terminal is too small for Sweep. Below 5 spare rows no logo is drawn.

## Colors

The wordmark uses the accent color, the broom the warning color (amber on dark terminals, brown on light), dust the muted color and the floor the faint color. Each frame is plain text with an ink class per cell, so tests check widths on the plain text and the screen renders runs of the same ink with one style.
