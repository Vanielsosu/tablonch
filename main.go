package main

import (
	"flag"
	"fmt"
	"image/color"
	"os"
	"strings"
	"time"

	"gioui.org/app"
)

// version is set at build time:
//
//	go build -ldflags "-X main.version=0.1.0"
var version = "dev"

// appName is the product name shown in the title bar and the header.
const appName = "Tablonch"

// appID is the X11 WM_CLASS / Wayland app_id; window-manager rules match it.
const appID = "tablonch"

func main() {
	// Identifies the window to the compositor before any window is created, so
	// floating/tiling rules can match "tablonch".
	app.ID = appID
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	var (
		layoutIndex = flag.Int("layout", 1,
			"layout to select on start (1 = first layout in xkb_rules_layout, 0 = do not switch)")
		layoutBack = flag.Bool("restore-layout", false,
			"restore the previous layout when the launcher exits")
		timing = flag.Bool("timing", false,
			"print startup and frame timings to stderr")
		showVersion = flag.Bool("version", false, "print the version and exit")
		configFile  = flag.String("config", "",
			"path to the config file (default: $XDG_CONFIG_HOME/tablonch/config.toml)")
		printTheme = flag.Bool("print-theme", false,
			"print the resolved theme (colors, fonts, indents, frames) and exit")
		screenshot = flag.String("screenshot", "",
			"render one frame to this PNG file (headless, no display needed) and exit")
		perfMode   = flag.Bool("perf", false, "measure startup and frame timings and write a JSON report")
		perfFrames = flag.Int("perf-frames", 120, "number of frames to measure in -perf mode")
		perfOut    = flag.String("perf-out", "", "write the -perf JSON report to this file (default: stdout)")
	)
	flag.Parse()

	if *showVersion {
		fmt.Printf("%s %s\n", strings.ToLower(appName), version)
		return nil
	}

	perf := newPerfProfiler(*perfMode, 0)
	if *perfMode {
		perf.maxFrames = *perfFrames
	}
	perf.mark("process start")

	// The layout is switched before the first frame: keyboard input is Latin
	// right away. On exit it is restored when -restore-layout is set.
	restore := setupLayout(*layoutIndex > 0, *layoutIndex-1, *layoutBack)

	// Configuration: created with defaults on the first run.
	cfg, cfgErr := loadConfig(*configFile)
	perf.mark("config loaded")

	// Theme: explicit config colors first, then the GTK theme, then built-in.
	th := resolveTheme(cfg.Theme)
	perf.mark("theme resolved")

	// Scanning .desktop files, $PATH and AppImages.
	m := newModel(cfg, cfgErr)
	perf.mark("entries scanned")

	if *printTheme {
		printThemeInfo(m, th)
		if restore != nil {
			restore()
		}
		return nil
	}

	if *screenshot != "" {
		err := renderScreenshot(m, th, cfg, *screenshot)
		if restore != nil {
			restore()
		}
		return err
	}

	a := newApp(m, th, cfg, perf)
	if cfgErr != "" {
		fmt.Fprintf(os.Stderr, "config: %s\n", cfgErr)
	}

	done := make(chan error, 1)
	go func() { done <- a.run() }()

	// The main goroutine belongs to the window system (app.Main blocks
	// forever), so shutdown and reporting happen in a separate goroutine.
	go func() {
		err := <-done
		if restore != nil {
			restore()
		}
		report := perf.report(&a.m, a.th)
		if *perfMode {
			if werr := perf.writeReport(*perfOut, report); werr != nil {
				fmt.Fprintf(os.Stderr, "perf report: %v\n", werr)
			}
		}
		if *timing {
			perf.printStages(report)
			fmt.Fprintf(os.Stderr, "[timing] total: %v\n", time.Since(perf.start))
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
		os.Exit(0)
	}()

	app.Main()
	return nil
}

// printThemeInfo writes the fully resolved theme: useful for debugging which
// GTK palette entry or config value produced each color.
func printThemeInfo(m model, th *Theme) {
	fmt.Printf("%s %s theme\n", appName, version)
	fmt.Printf("  source:      %s\n", th.Source)
	fmt.Printf("  dark:        %v\n", th.Dark)
	fmt.Printf("  colors:\n")
	for _, c := range []struct {
		name string
		val  color.NRGBA
	}{
		{"background", th.Bg}, {"panel", th.Panel}, {"foreground", th.Fg},
		{"accent", th.Accent}, {"accent_text", th.AccentText},
		{"selection", th.Selection}, {"selection_text", th.SelectionFg},
		{"border", th.Border}, {"border_unfocused", th.BorderIdle},
		{"hint", th.Hint}, {"error", th.Error},
	} {
		fmt.Printf("    %-16s #%02x%02x%02x%02x\n", c.name, c.val.R, c.val.G, c.val.B, c.val.A)
	}
	fmt.Printf("  fonts:\n")
	fmt.Printf("    family:      %s (search: %s)\n", th.Fonts.Family, th.Fonts.SearchFamily)
	fmt.Printf("    sizes:       body %d sp · search %d sp · title %d sp · hint %d sp\n",
		int(th.Fonts.Size), int(th.Fonts.SearchSize), int(th.Fonts.TitleSize), int(th.Fonts.HintSize))
	fmt.Printf("    faces:       %d\n", th.Fonts.Faces)
	fmt.Printf("  indents:\n")
	fmt.Printf("    window %d · content %d · search %d (v %d) · row %d (v %d) dp\n",
		th.Indents.Window, th.Indents.Content, th.Indents.Search, th.Indents.SearchVertical,
		th.Indents.Row, th.Indents.RowVertical)
	fmt.Printf("  frames:\n")
	fmt.Printf("    enabled %v · search %v · list %v · width %d px · radius %d px\n",
		th.Frames.Enabled, th.Frames.Search, th.Frames.List,
		th.Frames.Width, th.Frames.Radius)
	fmt.Printf("  title:\n")
	fmt.Printf("    show %v · frame %v · text %q\n",
		th.Title.Show, th.Title.Frame, th.Title.Text)
	fmt.Printf("  hints:\n")
	fmt.Printf("    show %v · frame %v · placeholder %q · text %q\n",
		th.Hints.Show, th.Hints.Frame, th.Hints.Placeholder, th.Hints.Text)
	fmt.Printf("  icons:\n")
	fmt.Printf("    enabled %v · size %d dp · theme %s · custom %d · roots %d\n",
		th.Icons.Enabled, th.Icons.Size, th.Icons.Theme, len(th.Icons.Custom), len(th.Icons.Dirs))
	fmt.Printf("  scrolling:\n")
	fmt.Printf("    natural %v · smooth %v · speed %g\n", th.Scrolling.Natural, th.Scrolling.Smooth, th.Scrolling.Speed)
	fmt.Printf("  window:      %d x %d dp\n", th.Width, th.Height)
	if len(th.Notes) > 0 {
		fmt.Printf("  notes:\n")
		for _, n := range th.Notes {
			fmt.Printf("    - %s\n", n)
		}
	}
	fmt.Printf("  entries:     %d (favorites pinned: %d)\n", len(m.all), len(m.favorites))
}
