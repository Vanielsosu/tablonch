package main

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"time"
)

// ---------------------------------------------------------------------------
// Performance instrumentation.
//
// The launcher only has to be fast in three places: startup until the first
// frame, re-filtering on each keystroke and drawing one frame. -perf measures
// all three in a real window and writes a JSON report; go test -bench measures
// the pure logic without a display (see bench_test.go and ui_bench_test.go).
// ---------------------------------------------------------------------------

// perfStage is one startup step with its duration.
type perfStage struct {
	Name string  `json:"name"`
	Ms   float64 `json:"ms"`
}

// perfStats summarises a series of durations in milliseconds.
type perfStats struct {
	Count int     `json:"count"`
	Min   float64 `json:"min_ms"`
	Avg   float64 `json:"avg_ms"`
	P50   float64 `json:"p50_ms"`
	P95   float64 `json:"p95_ms"`
	Max   float64 `json:"max_ms"`
}

// perfReport is the JSON document produced by -perf.
type perfReport struct {
	Version     string      `json:"version"`
	Generated   time.Time   `json:"generated"`
	Theme       string      `json:"theme_source"`
	Entries     int         `json:"entries"`
	Binaries    int         `json:"binaries"`
	Filtered    int         `json:"filtered_with_empty_query"`
	FontFaces   int         `json:"font_faces"`
	Window      [2]int      `json:"window"`
	Stages      []perfStage `json:"startup_stages"`
	FirstFrame  float64     `json:"startup_to_first_frame_ms"`
	Frames      int         `json:"frames"`
	Build       perfStats   `json:"frame_build"`
	Interval    perfStats   `json:"frame_interval"`
	RefilterUs  float64     `json:"refilter_avg_us"`
	KeystrokeUs float64     `json:"keystroke_avg_us"`
}

// perfProfiler records startup and frame timings. A nil profiler is not used:
// the application always creates one, and the enabled flag only controls
// whether frames are collected or a report is written.
type perfProfiler struct {
	enabled   bool
	maxFrames int

	start time.Time
	last  time.Time

	stages []perfStage

	firstFrame   time.Time
	lastFrame    time.Time
	frames       int
	builds       []time.Duration
	intervals    []time.Duration
	window       [2]int
	refilterSum  time.Duration
	refilterRuns int
	keySum       time.Duration
	keyRuns      int
}

func newPerfProfiler(enabled bool, maxFrames int) *perfProfiler {
	now := time.Now()
	return &perfProfiler{enabled: enabled, maxFrames: maxFrames, start: now, last: now}
}

// mark records the duration since the previous mark under name.
func (p *perfProfiler) mark(name string) {
	now := time.Now()
	if p.enabled {
		p.stages = append(p.stages, perfStage{Name: name, Ms: durationMs(now.Sub(p.last))})
	}
	p.last = now
}

// markFirstFrame records the time from process start to the first frame.
func (p *perfProfiler) markFirstFrame(now time.Time) {
	if p.firstFrame.IsZero() {
		p.firstFrame = now
	}
}

// recordBuild records the time spent building one frame.
func (p *perfProfiler) recordBuild(d time.Duration) {
	if p.enabled {
		p.builds = append(p.builds, d)
	}
}

// frameDone records the frame cadence.
func (p *perfProfiler) frameDone(now time.Time) {
	p.frames++
	if !p.lastFrame.IsZero() && p.enabled {
		p.intervals = append(p.intervals, now.Sub(p.lastFrame))
	}
	p.lastFrame = now
}

// shouldStop reports whether the requested number of frames has been drawn.
func (p *perfProfiler) shouldStop() bool {
	return p.maxFrames > 0 && p.frames >= p.maxFrames
}

// recordRefilter stores a re-filter duration (keystroke benchmark).
func (p *perfProfiler) recordRefilter(d time.Duration) {
	if p.enabled {
		p.refilterSum += d
		p.refilterRuns++
	}
}

// recordKeystroke stores the time to process one keystroke.
func (p *perfProfiler) recordKeystroke(d time.Duration) {
	if p.enabled {
		p.keySum += d
		p.keyRuns++
	}
}

// simulateInput exercises the interactive hot paths while in -perf mode, so the
// report also contains refilter and keystroke timings when nobody is typing.
func (p *perfProfiler) simulateInput(m *model) {
	if !p.enabled {
		return
	}
	queries := []string{
		"f", "fi", "fir", "fire", "firef", "firefo", "firefox",
		"firefo", "firef", "fire", "fir", "fi", "f", "",
	}
	q := queries[p.frames%len(queries)]
	t0 := time.Now()
	m.SetQuery(q)
	p.recordRefilter(time.Since(t0))

	t1 := time.Now()
	if p.frames%2 == 0 {
		m.MoveDown()
	} else {
		m.MoveUp()
	}
	p.recordKeystroke(time.Since(t1))
}

// report builds the report document from the current model state.
func (p *perfProfiler) report(m *model, th *Theme) perfReport {
	r := perfReport{
		Version:   version,
		Generated: time.Now(),
		Entries:   len(m.all),
		Binaries:  len(m.binNames),
		Filtered:  len(m.filtered),
		FontFaces: th.Fonts.Faces,
		Window:    p.window,
		Stages:    p.stages,
		Frames:    p.frames,
		Build:     statsOf(p.builds),
		Interval:  statsOf(p.intervals),
		Theme:     th.Source,
	}
	if th.Fonts.Faces > 0 {
		r.FontFaces = th.Fonts.Faces
	}
	if !p.firstFrame.IsZero() {
		r.FirstFrame = durationMs(p.firstFrame.Sub(p.start))
	}
	if p.refilterRuns > 0 {
		r.RefilterUs = float64(p.refilterSum.Nanoseconds()) / 1000 / float64(p.refilterRuns)
	}
	if p.keyRuns > 0 {
		r.KeystrokeUs = float64(p.keySum.Nanoseconds()) / 1000 / float64(p.keyRuns)
	}
	return r
}

// writeReport writes the JSON report to path ("-" means stdout).
func (p *perfProfiler) writeReport(path string, r perfReport) error {
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if path == "" || path == "-" {
		_, err = os.Stdout.Write(data)
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// printStages writes a compact human-readable summary to stderr (-timing).
func (p *perfProfiler) printStages(r perfReport) {
	var total float64
	fmt.Fprintln(os.Stderr, "\n[timing] Tablonch startup:")
	for _, s := range r.Stages {
		fmt.Fprintf(os.Stderr, "  %-22s %8.2f ms\n", s.Name, s.Ms)
		total += s.Ms
	}
	fmt.Fprintf(os.Stderr, "  %-22s %8.2f ms\n", "sum of stages", total)
	fmt.Fprintf(os.Stderr, "[timing] first frame: %.2f ms · frames: %d · build avg %.2f ms · interval avg %.2f ms\n",
		r.FirstFrame, r.Frames, r.Build.Avg, r.Interval.Avg)
}

func durationMs(d time.Duration) float64 { return float64(d.Nanoseconds()) / 1e6 }

// statsOf computes min/avg/p50/p95/max in milliseconds.
func statsOf(ds []time.Duration) perfStats {
	if len(ds) == 0 {
		return perfStats{}
	}
	ms := make([]float64, len(ds))
	var sum float64
	for i, d := range ds {
		ms[i] = durationMs(d)
		sum += ms[i]
	}
	sort.Float64s(ms)
	pick := func(q float64) float64 {
		idx := int(q * float64(len(ms)-1))
		if idx < 0 {
			idx = 0
		}
		if idx >= len(ms) {
			idx = len(ms) - 1
		}
		return ms[idx]
	}
	return perfStats{
		Count: len(ms),
		Min:   ms[0],
		Avg:   sum / float64(len(ms)),
		P50:   pick(0.50),
		P95:   pick(0.95),
		Max:   ms[len(ms)-1],
	}
}
