package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStatsOf(t *testing.T) {
	ds := []time.Duration{
		time.Millisecond,
		2 * time.Millisecond,
		3 * time.Millisecond,
		10 * time.Millisecond,
	}
	s := statsOf(ds)
	if s.Count != 4 {
		t.Fatalf("Count = %d", s.Count)
	}
	if !approxEqual(s.Min, 1) {
		t.Errorf("Min = %v, want 1", s.Min)
	}
	if !approxEqual(s.Max, 10) {
		t.Errorf("Max = %v, want 10", s.Max)
	}
	if !approxEqual(s.Avg, 4) {
		t.Errorf("Avg = %v, want 4", s.Avg)
	}
	if !approxEqual(s.P50, 2) {
		t.Errorf("P50 = %v, want 2", s.P50)
	}
	if !approxEqual(s.P95, 3) {
		t.Errorf("P95 = %v, want 3", s.P95)
	}
}

func TestStatsOfEmpty(t *testing.T) {
	s := statsOf(nil)
	if s.Count != 0 || s.Max != 0 || s.Avg != 0 {
		t.Errorf("stats of nothing = %+v", s)
	}
}

func approxEqual(a, b float64) bool {
	d := a - b
	if d < 0 {
		d = -d
	}
	return d < 0.01
}

func TestPerfProfilerReport(t *testing.T) {
	p := newPerfProfiler(true, 3)
	p.mark("first")
	time.Sleep(2 * time.Millisecond)
	p.mark("second")
	if len(p.stages) != 2 {
		t.Fatalf("stages = %+v", p.stages)
	}
	if p.stages[0].Name != "first" || p.stages[1].Name != "second" {
		t.Errorf("stage names = %+v", p.stages)
	}
	p.markFirstFrame(time.Now().Add(5 * time.Millisecond))
	p.recordBuild(5 * time.Millisecond)
	p.recordBuild(15 * time.Millisecond)
	p.recordRefilter(120 * time.Microsecond)
	p.recordKeystroke(80 * time.Microsecond)
	for i := 0; i < 3; i++ {
		p.frameDone(time.Now())
	}
	if !p.shouldStop() {
		t.Error("shouldStop = false after maxFrames frames")
	}

	th := &Theme{Source: "test theme", Fonts: fontSet{Faces: 4}}
	m := &model{
		all:      make([]Entry, 7),
		binNames: []string{"a", "b"},
		filtered: make([]Entry, 5),
	}
	r := p.report(m, th)
	if r.Entries != 7 || r.Binaries != 2 || r.Filtered != 5 {
		t.Errorf("report counts = %d/%d/%d", r.Entries, r.Binaries, r.Filtered)
	}
	if r.FontFaces != 4 || r.Theme != "test theme" {
		t.Errorf("theme fields = %d/%q", r.FontFaces, r.Theme)
	}
	if r.Frames != 3 {
		t.Errorf("Frames = %d", r.Frames)
	}
	if !approxEqual(r.Build.Avg, 10) {
		t.Errorf("build avg = %v", r.Build.Avg)
	}
	if !approxEqual(r.RefilterUs, 120) {
		t.Errorf("refilter = %v us", r.RefilterUs)
	}
	if !approxEqual(r.KeystrokeUs, 80) {
		t.Errorf("keystroke = %v us", r.KeystrokeUs)
	}
	if r.FirstFrame <= 0 {
		t.Errorf("FirstFrame = %v, want positive", r.FirstFrame)
	}
	if r.Version != version {
		t.Errorf("Version = %q", r.Version)
	}
	if len(r.Stages) != 2 {
		t.Errorf("Stages = %+v", r.Stages)
	}
}

func TestPerfWriteReport(t *testing.T) {
	p := newPerfProfiler(true, 0)
	p.frameDone(time.Now())
	r := p.report(&model{}, &Theme{Source: "t", Fonts: fontSet{Faces: 1}})
	path := filepath.Join(t.TempDir(), "perf.json")
	if err := p.writeReport(path, r); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var decoded perfReport
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if decoded.Frames != 1 || decoded.Theme != "t" {
		t.Errorf("decoded report = %+v", decoded)
	}
}

func TestProfilerDisabledRecordsNothing(t *testing.T) {
	p := newPerfProfiler(false, 5)
	p.mark("stage")
	p.recordBuild(time.Millisecond)
	p.recordRefilter(time.Millisecond)
	p.recordKeystroke(time.Millisecond)
	r := p.report(&model{}, &Theme{})
	if len(r.Stages) != 0 || r.Build.Count != 0 || r.RefilterUs != 0 || r.KeystrokeUs != 0 {
		t.Errorf("disabled profiler recorded data: %+v", r)
	}
	if p.shouldStop() {
		t.Error("disabled profiler should not stop")
	}
	for i := 0; i < 5; i++ {
		p.frameDone(time.Now())
	}
	if !p.shouldStop() {
		t.Error("maxFrames should still stop the profiler")
	}
}
