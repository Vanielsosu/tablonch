# Tablonch Configuration

The full configuration guide is maintained in the [Tablonch wiki](https://github.com/Vanielsosu/tablonch/wiki/Configuration).

Tablonch reads an optional TOML file and creates a default one on first run:

- `$XDG_CONFIG_HOME/tablonch/config.toml` (usually `~/.config/tablonch/config.toml`)
- or the path passed with `-config`

Colors, fonts and icons inherit from the GTK theme by default. Delete the file to restore defaults. A broken configuration falls back to defaults and shows the parsing error in the message line.
