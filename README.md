# Tablonch

A native GUI application launcher for X11 and Wayland, written in Go with
[Gio](https://gioui.org). Type to search, press <kbd>Enter</kbd> to run. The
launcher reads `.desktop` files, Flatpak, Snap and Nix application directories
plus local `*.appimage` files, ranks results by how well they match, completes
command names and `man` flags with <kbd>Tab</kbd>, draws application icons from
the desktop icon theme, and can switch the keyboard layout to `en_us` when it
opens.

Tablonch is a fork of [golauncher](https://github.com/Vanielsosu/golauncher):
the search engine, application discovery, launching and keyboard-layout code is
the same, but the interface was rewritten from a terminal UI
([bubbletea](https://github.com/charmbracelet/bubbletea) +
[lipgloss](https://github.com/charmbracelet/lipgloss)) into a real window drawn
with Gio, with a themeable look that can inherit the GTK colors of the desktop.

![Tablonch with the default theme](docs/screenshot.png)

The same launcher with an explicit light theme and natural scrolling
(`docs/screenshot-light.png`), and with a fully custom dark/orange theme: a
custom title string, icons from `breeze-dark`, a custom icon override for one
entry, the hints frame switched off and a three-row wheel step:

![Tablonch with a custom theme](docs/screenshot-custom.png)

## The Gio rewrite

| | golauncher (TUI) | Tablonch (GUI) |
| :-- | :-- | :-- |
| rendering | text cells in a terminal emulator | drawn directly by Gio: panels, rounded frames, colors, variable fonts |
| input | keyboard only | keyboard, mouse hover and click (a click runs the entry), wheel scrolling, draggable scrollbar |
| appearance | one lipgloss style | GTK theme inheritance + per-element theming + themed application icons |
| window | the terminal window | its own native window (CPU rendering, no GPU required) |
| startup | shell + terminal + TUI | binary → window, no terminal involved |

`bubbletea` and `lipgloss` are no longer dependencies; `go.mod` contains only
Gio, the TOML parser and their transitive packages.

## Features

- Ranked search over application names, binary names and `Exec` lines: exact
  match → prefix → word start → substring → `Exec`-only, with a stable order for
  equal scores.
- Application sources: XDG `.desktop` directories, Flatpak exports, Snap, Nix
  profiles, and `*.appimage` files.
- <kbd>Tab</kbd> completion for binaries in `$PATH`, AppImage names, and flags
  parsed from `man` pages (read in the background and cached per command).
- <kbd>Enter</kbd> runs the highlighted entry with its `.desktop` arguments when
  the query is just the program name; typed flags and arguments run verbatim.
- Arrow keys pin the selection: after <kbd>↑</kbd>/<kbd>↓</kbd> (or PgUp/PgDn,
  Home/End) <kbd>Enter</kbd> launches exactly the highlighted item and never
  substitutes a fuzzy match.
- Mouse support: hover highlights a row, a single click runs it, the wheel
  scrolls the list, the scrollbar can be dragged or clicked, and the search field
  is clickable and editable.
- Application icons from the desktop icon theme (PNG, JPEG and SVG; the GTK
  icon theme is preferred, `hicolor`/`Adwaita`/`breeze` are fallbacks), with a
  monogram placeholder when no icon is installed and per-application custom
  icons from the configuration.
- Scroll settings: the wheel step and natural (inverted) scrolling are
  configurable; the scrollbar is a rounded pill that stays inside the list frame.
- Optional keyboard-layout switch to `en_us` on start, with an option to restore
  the previous layout on exit.
- UTF-8 input (Cyrillic included), paste, Home/End/Delete editing.
- Themeable interface: colors (GTK theme colors by default, or any `#hex`,
  `rgb()`, `rgba()`), indents of every panel (including the search field),
  frames for every element (including the title and hints switches), a custom
  title string, footer hints and placeholder text, application icons (on/off,
  size, icon theme, per-app overrides) and a font family and size per role.
- Configuration file with interface language (English, Russian, French, Spanish,
  German, Italian, Portuguese, Chinese, Japanese, Korean), extra binary
  directories, custom entries and a favorites list.
- No daemon: the window is ready in ~39 ms cold, and a frame (rebuild + upload)
  takes ~0.1 ms of CPU, so typing is immediate.

## Requirements

### Build-time

| Dependency | Why it is needed | Install |
| :-- | :-- | :-- |
| Go **1.26+** | compiler (`go build`); the SVG icon decoder requires Go 1.26 | `pacman -S go` / `apt install golang-go` / `dnf install golang` / `nix-shell -p go` |
| A C compiler (cgo) + pkg-config | Gio talks to X11/Wayland/EGL through cgo | `pacman -S gcc pkgconf` / `apt install build-essential pkg-config` / `dnf groupinstall "Development Tools"` |
| X11 / Wayland / EGL / xkbcommon headers | windowing, input, clipboard, OpenGL ES context | see the per-distro command below |
| Network access | first build downloads the modules pinned in `go.sum` | only the first build; later builds use the module cache |

```sh
# Arch
sudo pacman -S go gcc pkgconf libx11 libx11-xcb libxcursor libxrandr \
    libxinerama libxi libxext libxkbcommon libxkbcommon-x11 \
    wayland wayland-protocols mesa egl-wayland

# Debian / Ubuntu
sudo apt install golang gcc pkg-config libx11-dev libx11-xcb-dev \
    libxcursor-dev libxrandr-dev libxinerama-dev libxi-dev libxext-dev \
    libxkbcommon-dev libxkbcommon-x11-dev libwayland-dev wayland-protocols \
    libegl-dev libgles2 libgl1-mesa-dev

# Fedora
sudo dnf install golang gcc pkgconf-pkg-config libX11-devel libX11-xcb \
    libXcursor-devel libXrandr-devel libXinerama-devel libXi-devel \
    libXext-devel libxkbcommon-devel libxkbcommon-x11-devel \
    wayland-devel mesa-libEGL-devel mesa-libGLES-devel
```

Gio links only what it finds: an X11-only or Wayland-only system works too, but
the matching headers must be installed. This environment is X11 with Mesa's
software renderer, which is enough — the interface is 2D, so no GPU features are
required.

### Runtime

| Dependency | Needed for | Install (examples) |
| :-- | :-- | :-- |
| An X11 or Wayland session | the launcher window | comes with your desktop |
| A GTK 3 theme *(optional)* | default colors from the desktop | usually already installed; Breeze, Adwaita, … |
| A desktop icon theme *(optional)* | application icons | `hicolor`, Adwaita, breeze; icon themes are usually already installed |
| fontconfig + a font with the glyphs of your language | readable text | the font tooling and the fonts below |
| `man` from `man-db` *(optional)* | <kbd>Tab</kbd> completion of command flags | `pacman -S man-db` / `apt install man-db` / `dnf install man-db` |
| `mmsg`, `swaymsg`, `niri`, `hyprctl`, `xkblayout-state` or `xkb-switch` *(optional)* | keyboard-layout switching | comes with your compositor; on X11 `pacman -S xkb-switch` / `apt install xkb-switch` |
| `flatpak` *(optional)* | launching Flatpak applications | `pacman -S flatpak` / `apt install flatpak` |

None of the optional tools is required: features are detected at runtime and
simply stay disabled when a tool is missing. `.desktop`, AppImage, Snap and Nix
entries are read from the file system and do not need their CLIs.

### Fonts

Text is rendered with the font family selected in `[theme.fonts]`. When the
family is not set, the GTK font (`~/.config/gtk-3.0/settings.ini`, falling back
to `Noto Sans`, `Adwaita Sans`, `sans-serif` and finally the embedded Go font),
is used. The embedded Go font always stays in the face list, so Latin, Cyrillic,
Greek and the arrows used by the interface are available even with a minimal
system font set.

| `language` | What the selected family must cover |
| :-- | :-- |
| `en`, `fr`, `es`, `de`, `it`, `pt` | Latin and its accents — almost every sans font |
| `ru` | Cyrillic — covered by the embedded fallback face as well |
| `zh`, `ja`, `ko` | CJK — **no** embedded fallback: set `family`/`search_family` to a font with CJK coverage (Noto Sans CJK, Source Han Sans, Sarasa Gothic, …) |

```sh
# Arch
sudo pacman -S noto-fonts noto-fonts-cjk
# Debian / Ubuntu
sudo apt install fonts-dejavu-core fonts-noto-cjk
# Fedora
sudo dnf install dejavu-sans-fonts google-noto-sans-cjk-fonts

fc-list :lang=ru family | head   # Cyrillic
fc-list :lang=zh family | head   # Chinese (also :lang=ja, :lang=ko)
fc-match "Noto Sans"             # what Gio will load for the family
```

## Installation

### One-off build (no installation)

```sh
git clone https://github.com/Vanielsosu/tablonch   # the fork's future home
cd tablonch
go build -trimpath -ldflags="-s -w" -o tablonch .
./tablonch
```

(While the fork is not published yet, run the same commands in a local checkout.)

### Install into `$PATH`

```sh
go build -trimpath -ldflags="-s -w" -o tablonch .
install -Dm755 tablonch ~/.local/bin/tablonch   # per user
# or, system-wide:
sudo install -Dm755 tablonch /usr/local/bin/tablonch
```

The stripped binary is ~10.7 MB (the old TUI binary was ~6.6 MB); the extra size
is Gio's renderer, the embedded fallback font, the X11/Wayland/EGL glue and the
SVG icon decoder.

## Usage

```sh
tablonch [flags]
```

Tablonch opens its own window; it does not need a terminal (start it from a
hotkey, a panel button or your autostart file). The window title and the X11
`WM_CLASS` / Wayland `app_id` are `tablonch`, so window-manager rules can match
it.

| Flag | Meaning |
| :-- | :-- |
| `-config PATH` | use another configuration file |
| `-layout N` | keyboard layout to switch to on start, 1-based (default `1`, the first layout); `0` disables switching |
| `-restore-layout` | restore the previous layout when the launcher exits |
| `-print-theme` | print the resolved theme (colors, fonts, indents, frames, hints) and exit |
| `-screenshot PATH` | render the interface off-screen to a PNG and exit (works without a display) |
| `-perf` | run the built-in performance probe and print a JSON report |
| `-perf-frames N` | number of frames to measure with `-perf` (default `120`) |
| `-perf-out PATH` | write the `-perf` report to a file instead of stdout |
| `-timing` | print startup and frame timings to stderr |
| `-version` | print the version and exit |

### Keys and mouse

| Input | Action |
| :-- | :-- |
| ↑/↓, PgUp/PgDn, Home/End | move the selection |
| <kbd>Tab</kbd> / <kbd>Shift+Tab</kbd> | complete a binary name from `$PATH` (or an AppImage name); after a space, cycle through flags from `man` |
| <kbd>Enter</kbd> | run the highlighted entry, or the typed command line if it contains arguments or flags |
| <kbd>Esc</kbd> / <kbd>Ctrl+C</kbd> / <kbd>Ctrl+Q</kbd> | quit |
| mouse over the list | highlight a row |
| click a row | run it (and keep the search field focused) |
| drag the scrollbar / click the scrollbar track | scroll the list with the mouse |
| wheel | scroll the list; [theme.scrolling] `natural` inverts the direction and `speed` sets the rows per notch |
| click the search field | focus it |

### Search and selection

An empty query keeps the original `.desktop` order. As soon as something is
typed, results are ranked by match quality:

1. exact match with the name or binary;
2. match at the start of the name/binary (`term` → `Terminal`);
3. match at the start of a word (`manager` → `File Manager`);
4. match in the middle (`term` → `XTerm`);
5. matches found only in the `Exec` line (sorted last).

Within one tier results are ordered by match position; equal scores keep the
original order. The cursor jumps to the best match on every query change.

<kbd>Tab</kbd> fills in a candidate and also selects the matching list entry, so
<kbd>Enter</kbd> runs that entry with its `.desktop` arguments. Once the query
contains arguments or flags (`firefox --help`), <kbd>Enter</kbd> runs exactly
what was typed. After navigating with the arrow keys, <kbd>Enter</kbd> always
launches the highlighted item; fuzzy substitution is disabled until the query
changes.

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

The mouse wheel scrolls the list in whole rows; clicking the scrollbar track
jumps to that position and dragging the thumb scrolls smoothly. Keyboard
navigation (<kbd>PgUp</kbd>/<kbd>PgDn</kbd>, arrows) always keeps the selection
visible, while manual scrolling is not undone by the selected row.

| `[theme.scrolling]` key | Default | Meaning |
| :-- | :-- | :-- |
| `natural` | `false` | invert the wheel direction (content follows the fingers, like touchpads) |
| `speed` | 1 | rows scrolled per wheel notch, 1–20 |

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
speed = 3
```

`tablonch -print-theme` shows exactly what was resolved, including where the
colors came from:

```text
Tablonch 0.2.0 theme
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
    natural false · speed 1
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
| `[theme.scrolling]` | table | — | `natural` direction and wheel `speed` |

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

## Application sources

`.desktop` files are read from:

- `$XDG_DATA_HOME/applications` (`~/.local/share/applications`);
- `$XDG_DATA_DIRS/*/applications` (default `/usr/local/share`, `/usr/share`);
- `/var/lib/flatpak/exports/share/applications` and
  `~/.local/share/flatpak/exports/share/applications` (Flatpak);
- `/var/lib/snapd/desktop/applications` (Snap) and
  `~/.nix-profile/share/applications` (Nix), when present.

Flatpak entries are matched by application name and by application ID
(`org.gnome.baobab`). File-forwarding markers are stripped from `Exec`
(`--file-forwarding`, `@@u %U @@`) because they cannot be launched directly, so
<kbd>Enter</kbd> runs `flatpak run … org.gnome.baobab`.

AppImages are discovered in `~/AppImages`, `~/Applications`, `~/AppImage` and
first-level subdirectories of `/opt`; additional directories can be listed in
`$TABLONCH_APPIMAGE_DIRS` (colon-separated; the legacy
`GOLAUNCHER_APPIMAGE_DIRS` is still read). A file has to match `*.appimage`
(case-insensitive) and be executable. The entry name is the file name without
the suffix, and it is started by absolute path, so spaces in the path are fine.
If a `.desktop` entry already launches the same AppImage — or an AppImage with
the same application identity, e.g. `osu!` and `osu` — the raw file is not listed
twice; a `.desktop` entry pointing at a deleted file is ignored, so a working
AppImage is never hidden.

## Keyboard layout

On start the launcher can switch the keyboard layout to `en_us`, so the first
keystroke is Latin. Backends are detected in this order:

1. `TABLONCH_LAYOUT_CMD` — an arbitrary shell command (overrides everything);
   the legacy `GOLAUNCHER_LAYOUT_CMD` is still read;
2. MangoWM — `mmsg dispatch switch_keyboard_layout,<N>`;
3. Sway — `swaymsg input * xkb_switch_layout <N>`;
4. X11 — `xkblayout-state` or `xkb-switch` (only outside a Wayland session).

For other compositors pass your own command, for example:

```sh
# Hyprland
TABLONCH_LAYOUT_CMD="hyprctl switchxkblayout all 0" tablonch

# niri
TABLONCH_LAYOUT_CMD="niri msg action switch-layout 0" tablonch
```

## Window manager integration

Tablonch is a normal application window, so it is usually bound to the same
hotkey as the old TUI launcher, but nothing needs to be wrapped in a terminal:

```sh
tablonch &        # or just run it from a hotkey
```

The window title and `WM_CLASS`/`app_id` are `tablonch`.

### i3 (X11)

```text
# ~/.config/i3/config
bindsym $mod+p exec --no-startup-id tablonch

for_window [class="tablonch"] floating enable, border none, move position center
for_window [class="tablonch"] resize set 760 560
```

### awesome (X11)

```lua
-- ~/.config/awesome/rc.lua
awful.key({ modkey }, "p", function()
    awful.spawn("tablonch", { tag = mouse.screen.selected_tag })
end, { description = "application launcher", group = "launcher" })

-- in the client rules table
{ rule = { class = "tablonch" },
  properties = { floating = true, width = 760, height = 560, ontop = true,
                 focus = true, placement = awful.placement.centered } },
```

### MangoWM (Wayland)

```ini
# ~/.config/mango/config.conf
bind=SUPER,p,spawn,tablonch

window_rule=is_floating:1,stay_focused:1,is_overlay:1,app_id:tablonch,width:760,height:560
```

### Hyprland (Wayland)

```ini
# ~/.config/hypr/hyprland.conf
bind = SUPER, P, exec, tablonch

windowrule = float, class:^(tablonch)$
windowrule = size 760 560, class:^(tablonch)$
windowrule = center, class:^(tablonch)$
windowrule = stayfocused, class:^(tablonch)$
```

### Sway (Wayland)

```text
# ~/.config/sway/config
bindsym $mod+p exec tablonch
for_window [app_id="tablonch"] floating enable, border none, move position center
for_window [app_id="tablonch"] resize set 760 560
```

Window-rule syntax changes between compositor releases; if a rule is rejected,
check the syntax for your version.

## Performance

Measured on an AMD Ryzen 9 5950X (32 threads) under X11 with Mesa's software
renderer (llvmpipe — the window is drawn on the CPU here; a real GPU only helps
the final upload). The GUI and the old TUI were benchmarked back to back in the
same session. Reproduce with:

```sh
go test -run XXX -bench . -benchmem -benchtime 1s   # micro-benchmarks
./tablonch -perf -perf-frames 240 -perf-out report.json   # live frame report
./tablonch -timing                                        # startup stages (stderr)
./tablonch -screenshot shot.png                           # off-screen render
```

### Search and launch (shared with the old TUI engine)

| Benchmark | Tablonch (GUI) | golauncher (TUI) |
| :-- | --: | --: |
| Scan `.desktop` files | 880 µs, 1.01 MB, 9.3k allocs | 882 µs, 1.03 MB, 9.3k allocs |
| Scan `$PATH` binaries | 1.49 ms, 464 kB, 6.3k allocs | 1.59 ms, 464 kB, 6.3k allocs |
| Build the initial model (full scan) | 1.01 ms, 1.03 MB, 9.9k allocs | 1.08 ms, 1.06 MB, 9.9k allocs |
| Refilter one query | 2.7 µs, 5.6 kB, 3 allocs | 2.5 µs, 4.8 kB, 3 allocs |
| Keystroke → updated UI (median of 5 runs) | **65 µs, 20 kB, 3 allocs** | 94 µs, 85 kB, 21 allocs |
| Launch a process | 173 µs | 183 µs |
| Tab completion (binary/flags) | 17.6 µs | — |
| Icon file resolution (theme lookup) | 145 µs, done in the background | — |

The engine is unchanged and benchmarks within noise (the scan times move by a
few percent between runs). The new GUI rebuilds a complete frame in **about
1.45× less CPU and 4.2× less memory per keystroke** than bubbletea+lipgloss,
which had to format the whole view as an ANSI string. Icon lookup is the only
new filesystem work; it runs off the UI goroutine, is cached per name and size,
and never shows up in the frame budget.

### GUI-specific costs

| Measurement | Result |
| :-- | --: |
| Startup → first frame (cold) | **38.8 ms** |
| — config load | 4.7 ms |
| — theme resolution, GTK color parse, fontconfig, Gio shaper | 28.4 ms |
| — `.desktop`/`$PATH` scan | 1.9 ms |
| — process spawn, window creation, EGL context, first upload | ~4 ms (remainder) |
| Frame build (layout of the whole interface, live) | 0.095 ms avg, p50 0.038 ms, p95 0.104 ms |
| Frame build, isolated benchmark | 45 µs |
| Frame build after scrolling | 19.6 µs |
| Live refilter on every simulated keystroke | 4.8 µs average |
| Headless frame render (software rasterizer) | 5.56 ms |
| TUI first paint for comparison (pty) | 2.3 ms |
| Binary size | 10.7 MB (stripped) vs 6.6 MB TUI |

The cold-start gap against the TUI is the price of a real window: Gio must parse
the fonts, initialize its shaper and create an EGL context before the first
frame. After that, a keystroke costs tens of microseconds — far below a display
refresh — and the CPU stays idle while the window is open (there is no polling
loop; frames are only produced when something changes).

Theme resolution is a pure function and includes the GTK CSS parse: ~15 ms with
cold caches, ~1 ms for the GTK part when warm; application icons are decoded
lazily, so the first frames are not delayed by image decoding.

## Development

```sh
go build ./...                       # build
go vet ./...                         # static checks
go test ./...                        # unit tests
go test -run XXX -bench . -benchtime=2s .   # benchmarks
go run . -screenshot /tmp/shot.png   # verify rendering without a display
```

Layout of the code:

| File | Purpose |
| :-- | :-- |
| `main.go` | flags, wiring, `-print-theme`/`-screenshot`/`-perf` entry points |
| `app.go` | Gio window loop, keyboard/mouse handling, async messages, frame timing |
| `ui.go` | the whole interface: panels, frames, list with hit testing, scrollbar |
| `icons.go` | icon theme lookup (theme/size/fallback), PNG/JPEG/SVG decoding, scaling and cache |
| `theme.go` | theme resolution: config > GTK > built-in palette, contrast repairs |
| `gtk.go` | GTK 3 settings.ini + `gtk-3.0/gtk.css` `@define-color` parser |
| `fonts.go` | fontconfig lookup, font parsing, `text.Shaper` with Go-font fallback |
| `perf.go` | performance report (`-perf`) and stage timing helpers |
| `screenshot.go` | off-screen rendering (`-screenshot`) through `gpu/headless` |
| `model.go` | GUI-neutral model: filtering, ranking, Tab/Enter logic |
| `desktop.go` | `.desktop`/`$PATH` scanning, match ranking, `man` flag parsing |
| `config.go` | TOML configuration: defaults, loading, first-run file creation |
| `i18n.go` | interface strings for 10 languages (en, ru, fr, es, de, it, pt, zh, ja, ko) |
| `appimage.go` | AppImage discovery and identity helpers |
| `launcher.go` | process launching, `Exec` sanitising |
| `layout.go` | keyboard-layout backends |
| `*_test.go` | unit tests (headless rendering included) and benchmarks |
| `docs/` | screenshots used by this README |

## License

MIT — see [LICENSE](LICENSE).
