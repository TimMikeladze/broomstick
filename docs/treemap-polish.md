# Treemap polish

The treemap in Browse (`t`) and Charts drew every edge as a box-drawing rule on top of the box's fill. In a terminal that leaves a colored stripe on each side of every rule, a dark seam through every nested folder, and junction glyphs (`┬ ┴ ┼`) all over the map. Labels truncated sizes to `3.50 …`, the "Rest" of a folder was a near-black hole inside a colored box, selection only inverted the title text, and every nested box in a folder had the same color.

## Approach

Each box gives up its right column and bottom row as a gutter, and nothing is drawn with box-drawing glyphs. Gutters between top-level boxes are the terminal background. Gutters inside a folder are a dark shade of its hue. The bottom gutter is a half block (`▀`) whose upper half keeps the color above it, so a horizontal gutter is about as thick as a one-column vertical one. Column 0 of the map is a gutter too.

A nested box never draws a gutter on a side it shares with its container, so nested edges don't double up with the parent's. The old code laid children into the parent's outer rectangle and overwrote the parent's edges, which caused the stripes and the offset "Rest" boxes.

A folder that holds nested boxes gets a header row in a darker shade of its hue, with the name on the left and the size and share of the open folder on the right. A narrow header drops the share, then shortens the size, then truncates the name.

The fills are the chart palette hues darkened until white text clears WCAG AA (4.5:1), plus six more hues, so thirteen folders get their own color before the rest fold into "Other". Nested boxes shift the parent's hue by a few degrees each, with saturation capped so shifted blues don't turn electric, and are darkened again if needed to keep 4.5:1. "Rest" is the parent's hue faded toward gray. "Other" and "Files and small folders" are neutral grays. The legend swatches and share bars use the same fills.

Names indent one cell. A size that doesn't fit falls back to `3.5 GB`, then `3.5G`, then `4G`, instead of an ellipsis. A nested folder narrower than five columns or shorter than two rows joins "Rest", and the folder is laid out again, so a folder has no unlabeled nested slivers.

A top-level folder that would draw under four columns or one row inside its gutters joins "Other" instead, and the map is laid out again. Folding shortens the size list in Browse, which can give the map more rows, so the check repeats until every box fits.

On a 256-color terminal the shades come from colors it can show, since the nearest palette entry to two different shades is often the same. The thirteen fills have hand-picked color-cube stand-ins that are distinct and keep 4.5:1. A nested box walks small hue and lightness steps from its folder's color until it finds a cube color that the header, the gutter and the boxes touching it don't use, skipping near-black results. Gutters inside a folder and the neutral boxes use the 256-color gray ramp, because a tinted dark gray rounds to another hue on the cube. The legend swatches use the same stand-ins.

The selected top-level box gets a solid header in the selection color and gutters in that color on its left, right and bottom. The color is light on a dark terminal and dark on a light one. Without color (`NO_COLOR` or an Ascii profile), the gutters fall back to the old joined rules and the selected header shows in reverse video.

Mouse reporting on the map switches from cell motion to all motion. Hovering a box lightens it and puts its path, size and share in the detail line. A key press drops the hover, so the detail line follows the selection again. Motion events redraw the map, so the renderer caches text-color lookups and builds one style per run of equal cells: a 290x83 map of a real home folder renders in about 2 ms, down from 17 ms.

## Checklist

- Done: gutters and header strips, palette and nested hue shifts, label fitting, thin-box folding, selection frame, no-color fallback, hover, legend share bars, tests (grid invariants, label fitting, contrast of every fill and shade, hover), help text, docs, live check in tmux at 290x83, 120x40 and 80x24, with `NO_COLOR=1` and with a 256-color profile, grid invariants on a real scan at all three sizes, and the light theme as rendered output.
- Done after review: top-level slivers fold into "Other", 256-color shades picked from the color cube with touching boxes kept apart, gray-ramp gutters and neutrals on 256 colors.
- Left: nothing in scope. On 256 colors the cube has no dark orange, so an orange folder's header is olive-brown.
