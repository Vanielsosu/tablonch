# Tablonch Configuration & Theming Reference

## Theming

The interface is made of five elements: **title** (the header), **search**
field, **list**, **hints** footer and the **message** line (errors and status
messages). Each element has its own frame switch — the search and list frames in
`[theme.frames]`, the title and hints frames in their own tables — and the
spacing is controlled by named indents.

```text
┌ window padding ────────────────────────────────────────────────┐
│ ┌ title frame ───────────────────────────────────────────────┐ │
│ │  Tablonch                                                  │ │
│ └────────────────────────────────────────────────────────────┘ │
│              ← content gap                                      │
│ ┌ search frame ──────────────────────────────────────────────┐ │
│ │        ← search indent   [ Type to search… ]               │ │
│ └────────────────────────────────────────────────────────────┘ │
│ ┌ list frame ────────────────────────────────────────────────┐ │
│ │ ▌ Firefox                             /usr/lib/firefox/…   │ │
│ │   INCY                                /opt/incy/bin/incy    │ │
│ └────────────────────────────────────────────────────────────┘ │
│ ┌ hints frame ───────────────────────────────────────────────┐ │
│ │  ↑/↓ select · PgUp/PgDn · Home/End · Tab: binary/flag …    │ │
│ └────────────────────────────────────────────────────────────┘ │
└────────────────────────────────────────────────────────────────┘
```

### Where the colors come from

Every color is resolved independently, in this priority order:

1. **Explicit `[theme.colors]` value** — `#rgb`, `#rgba`, `#rrggbb`,
   `#rrggbbaa`, `rgb(r, g, b)` (channels 0–255 or percentages), `rgba(r, g, b, a)`
   (alpha 0–1). An empty string or `"gtk"` means “inherit”.
2. **The current GTK 3 theme** — the theme name from `$GTK_THEME` or
   `~/.config/gtk-3.0/settings.ini` (default `Adwaita`), then the colors are read
   from `<theme>/gtk-3.0/gtk.css` and `@define-color` aliases, `alpha()`,
   `rgb()`/`rgba()` values and common naming variants such as
   `@theme_bg_color_breeze` are understood. This means Tablonch follows the
   desktop theme without any configuration.
3. **A built-in palette** — a dark or light fallback (the darkness is taken from
   the GTK background color when a theme was found, otherwise
   `gtk-application-prefer-dark-theme`), used when a color is neither configured
   nor present in the GTK theme.

Two small automatic repairs keep the interface readable: a foreground that is
too close to the background is replaced by a contrasting one, and a selection
color that does not stand out from the panel is derived from the accent. Both
are reported in the notes of `tablonch -print-theme`.

| Config key | GTK color it inherits | Fallback (dark / light) |
| :-- | :-- | :-- |
| `background` | `theme_bg_color` | `#1b1e22` / `#f4f5f7` |
| `panel` | `theme_base_color` | `#15181c` / `#ffffff` |
| `foreground` | `theme_fg_color`, `theme_text_color` | `#eef1f4` / `#1d2024` |
| `accent` | `theme_selected_bg_color`, `accent_color` | `#3daee9` / `#1c71d8` |
| `accent_text` | `theme_selected_fg_color` | `#ffffff` / `#ffffff` |
| `selection` | `theme_selected_bg_color` | `#3daee9` / `#1c71d8` |
| `selection_text` | `theme_selected_fg_color` | `#ffffff` / `#ffffff` |
| `border` | `borders`, `theme_borders_color` | `#3a4046` / `#c4c9cf` |
| `border_unfocused` | `unfocused_borders`, `borders` | `#2a2f34` / `#dfe3e8` |
| `hint` | `insensitive_fg_color`, `theme_unfocused_fg_color` | `#9aa2aa` / `#6b7278` |
| `error` | `error_color`, `theme_error_color` | `#ff6b6b` / `#c01c28` |

### Indents

All indents are in dp (approximately pixels at 96 dpi) and scale with the
system's text scaling factor.

| `[theme.indents]` key | Default | Where it applies |
| :-- | :-- | :-- |
| `window` | 18 | outer padding around all panels; also the distance from the window edge |
| `content` | 12 | vertical gap between panels |
| `search` | 14 | horizontal padding inside the search field and the title panel |
| `search_vertical` | 10 | vertical padding inside the search field and the title panel |
| `row` | 12 | horizontal padding of a list row (name and command columns) |
| `row_vertical` | 7 | vertical padding of a row; row height is `line height + 2 × row_vertical` |

### Frames, hints and fonts

| `[theme.frames]` key | Default | Meaning |
| :-- | :-- | :-- |
| `enabled` | `true` | master switch: when `false`, no element is framed |
| `search` / `list` | `true` | draw the frame of that element |
| `width` | 1 | border width in px |
| `radius` | 8 | corner radius in px |

| `[theme.title]` key | Default | Meaning |
| :-- | :-- | :-- |
| `show` | `true` | show the title panel at all |
| `text` | `""` | header text (empty = the product name, `Tablonch`) |
| `frame` | `true` | draw the frame around the title panel |

| `[theme.hints]` key | Default | Meaning |
| :-- | :-- | :-- |
| `show` | `true` | show the footer hints (text and frame) |
| `frame` | `true` | draw the frame around the footer hints |
| `text` | `""` | override the footer text (empty = localized default) |
| `search_placeholder` | `""` | search field placeholder (empty = localized default) |

The search field uses the accent color for its border while it has focus and
`border_unfocused` otherwise; the active row gets the `selection` fill plus a
3 px accent bar, so it is visible even with low-contrast selections.

| `[theme.fonts]` key | Default | Meaning |
| :-- | :-- | :-- |
| `family` | GTK font family or `sans-serif` | body font family |
| `size` | GTK font size, else 15 sp | body text size |
| `search_family` | `family` | search field font (`""` = same as body) |
| `search_size` | `size + 2` | search field text size |
| `title_size` | `size + 6` | title text size |
| `hint_size` | `size − 2` | footer and command column size |

Fonts are resolved with fontconfig (`fc-match <family>:style=Regular` and
`:style=Bold`); if the family is not installed, fontconfig's substitute is used
and a note is added to `-print-theme` output. The embedded Go font is always the
final fallback face.

### Icons

Icons are read from the desktop icon theme. The lookup order is: an explicit
`[[theme.icons.custom]]` entry, then the `Icon=` value of the `.desktop` file
(or the application file name for AppImages), resolved against the configured
icon theme and finally against the standard fallback themes:

1. `[theme.icons] theme` (when set);
2. the GTK icon theme (`gtk-icon-theme-name` from `settings.ini`);
3. `hicolor`, `Adwaita`, `breeze`, `breeze-dark`.

For each theme the icon is looked up in `~/.local/share/icons`,
`$XDG_DATA_DIRS/icons` and `/usr/share/icons` (plus the Flatpak/Snap icon
exports), in the size closest to the configured icon size and in
`scalable/apps` for SVG icons. `$XDG_DATA_DIRS/pixmaps` is used as a last resort.
PNG, JPEG and SVG files are supported. Icons are decoded and scaled in
background goroutines, cached by name and size, and never block a frame; while
an icon is missing the row shows a rounded monogram with the first letter of the
entry.

| `[theme.icons]` key | Default | Meaning |
| :-- | :-- | :-- |
| `enabled` | `true` | draw application icons |
| `size` | 22 | icon size in dp; the row height grows when the icons are taller than the text |
| `theme` | GTK icon theme, else `hicolor` | icon theme name to look in first |
| `[[theme.icons.custom]]` | `[]` | per-application overrides |
| `[[theme.icons.custom]].match` | required | application name, binary name or the command line, matched case-insensitively |
| `[[theme.icons.custom]].path` | required | path to a PNG/JPEG/SVG file; `~` is expanded |

```toml
[theme.icons]
enabled = true
size = 26
theme = "breeze-dark"

# Use the distribution logo instead of Bionic's own icon.
[[theme.icons.custom]]
match = "Bionic"
path = "/usr/share/pixmaps/archlinux-logo.png"
```

### Scrolling

The list scrolls with smooth, animated motion. The mouse wheel moves the list
by `speed` rows per notch (fractional steps such as `0.5` are allowed) and the
scrollbar can be clicked or dragged. With the arrow keys (and PgUp/PgDn,
Home/End) the selected row keeps its current screen position while the list
glides underneath it; near the top or bottom the view clamps and the selection
moves inside the viewport instead. Manual wheel scrolling is not undone by the
selected row.

| `[theme.scrolling]` key | Default | Meaning |
| :-- | :-- | :-- |
| `natural` | `false` | invert the wheel direction (content follows the fingers, like touchpads) |
| `speed` | 1 | rows scrolled per wheel notch, 0.1–20; fractional values are allowed |
| `smooth` | `true` | animate wheel and keyboard scrolling; `false` jumps instantly |

### Full example

```toml
# ~/.config/tablonch/config.toml

[theme.window]
width = 900
height = 620

[theme.colors]
# Empty strings (or "gtk") inherit the GTK theme color.
background = "#101418"
panel = "#1b2026"
foreground = "#e8eef5"
accent = "#f5a623"
accent_text = "#1a1205"
selection = "#f5a623"
selection_text = "#1a1205"
border = "#f5a623"
border_unfocused = "#3a4653"
hint = "#8899aa"
error = "#ff5555"

[theme.fonts]
family = "Adwaita Sans"
size = 17
search_family = "Adwaita Sans"
search_size = 19
title_size = 24
hint_size = 13

[theme.indents]
window = 26
content = 16
search = 34
search_vertical = 14
row = 20
row_vertical = 9

[theme.frames]
enabled = true
list = true
radius = 14

[theme.title]
text = "Tablonch · запуск приложений"

[theme.hints]
frame = false
text = "↑↓ выбор · Tab дополнение · Enter запуск · Esc выход"
search_placeholder = "Что запустить?"

[theme.icons]
enabled = true
size = 26
theme = "breeze-dark"

[[theme.icons.custom]]
match = "Bionic"
path = "/usr/share/pixmaps/archlinux-logo.png"

[theme.scrolling]
natural = false
speed = 1.5
smooth = true
```

`tablonch -print-theme` shows exactly what was resolved, including where the
colors came from:

```text
Tablonch 1.0.2 theme
  source:      GTK theme Breeze-Dark (/usr/share/themes/Breeze-Dark/gtk-3.0/gtk.css)
  dark:        true
  colors:
    background       #202326ff
    panel            #141618ff
    foreground       #fcfcfcff
    accent           #3daee9ff
    selection        #3daee9ff
    selection_text   #fcfcfcff
    border           #4c4e51ff
    border_unfocused #4c4e51ff
  fonts:
    family:      Noto Sans (search: Noto Sans)
    sizes:       body 13 sp · search 15 sp · title 19 sp · hint 11 sp
    faces:       3
  indents:
    window 18 · content 12 · search 14 (v 10) · row 12 (v 7) dp
  frames:
    enabled true · search true · list true · width 1 px · radius 8 px
  title:
    show true · frame true · text "Tablonch"
  hints:
    show true · frame true · placeholder "" · text ""
  icons:
    enabled true · size 22 dp · theme breeze-dark · custom 0 · roots 7
  scrolling:
    natural false · smooth true · speed 1
  window:      760 x 560 dp
  entries:     51 (favorites pinned: 0)
```

## Configuration

The launcher reads an optional TOML file and creates a default one on the first
run:

- `$XDG_CONFIG_HOME/tablonch/config.toml` (usually `~/.config/tablonch/config.toml`),
- or the path passed with `-config`.

```toml
# Interface language: en, ru, fr, es, de, it, pt, zh, ja, ko.
language = "en"

# Extra directories scanned for executables, in addition to $PATH.
# "~" is expanded to the home directory.
bin_dirs = ["~/apps/bin", "/opt/custom/bin"]

# Entries pinned to the top of the list. Matched case-insensitively against the
# application name, the binary name or a custom entry name.
favorites = ["Firefox", "kitty"]

# Manually added entries: they behave like any other launcher entry.
[[custom]]
name = "My tool"
command = "~/apps/mytool --some-flag"
keywords = ["mytool", "tool"]
```

| Key | Type | Default | Meaning |
| :-- | :-- | :-- | :-- |
| `language` | string | `"en"` | interface language: `en`, `ru`, `fr`, `es`, `de`, `it`, `pt`, `zh`, `ja`, `ko`; locale variants like `pt-BR` or `zh_CN` are accepted, unknown values fall back to English |
| `bin_dirs` | array of strings | `[]` | extra directories for Tab completion of command names, in addition to `$PATH` |
| `favorites` | array of strings | `[]` | entries pinned to the top; matched by application name, binary name or custom entry name |
| `[[custom]]` | table array | `[]` | user-defined entries |
| `[[custom]].name` | string | required | label shown in the list (falls back to the command) |
| `[[custom]].command` | string | required | command line to run |
| `[[custom]].keywords` | array of strings | `[]` | extra words that match this entry when searching |
| `[theme.window]` | table | — | `width`, `height` in dp for the initial window size |
| `[theme.colors]` | table | — | colors, see [Where the colors come from](#where-the-colors-come-from) |
| `[theme.fonts]` | table | — | families and sizes, see [Frames, hints and fonts](#frames-hints-and-fonts) |
| `[theme.indents]` | table | — | spacing, see [Indents](#indents) |
| `[theme.frames]` | table | — | search/list frames, width and radius, see above |
| `[theme.title]` | table | — | title panel: `show`, `text`, `frame` |
| `[theme.hints]` | table | — | footer hints: `show`, `frame`, `text`, `search_placeholder` |
| `[theme.icons]` | table | — | application icons: `enabled`, `size`, `theme`, `[[theme.icons.custom]]` overrides |
| `[theme.scrolling]` | table | — | `natural` direction, wheel `speed` and `smooth` animation |

Notes:

- The file is created with comments on the first run; delete it to get the
  defaults back.
- A broken configuration does not prevent the launcher from starting: it falls
  back to the defaults and shows the parsing error in the message line.
- `favorites` and `bin_dirs` entries support `~`; both are also accepted with
  surrounding spaces.
- Custom entries are searchable by name and by keywords; pressing <kbd>Enter</kbd>
  on the highlighted entry (or typing its name) runs its command.
- Every `[theme.*]` key is optional; out-of-range sizes/indents are clamped to
  sane bounds instead of failing.

