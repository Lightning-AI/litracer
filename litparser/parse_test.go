package litparser

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/deependujha/litracer/trace_event"
	"github.com/deependujha/litracer/trace_writer"
)

func TestParseLine(t *testing.T) {
	line := "ts:1750000000.5;PID:100; TID:7; name: download_chunk_0;ph: B;cname: rail_load;worker_rank: 2;"
	got := ParseLine(line)
	if got["ts"] != "1750000000.5" {
		t.Fatalf("ts=%q", got["ts"])
	}
	if got["pid"] != "100" {
		t.Fatalf("pid=%q", got["pid"])
	}
	if got["tid"] != "7" {
		t.Fatalf("tid=%q", got["tid"])
	}
	if got["name"] != "download_chunk_0" {
		t.Fatalf("name=%q", got["name"])
	}
	if got["ph"] != "B" {
		t.Fatalf("ph=%q", got["ph"])
	}
	if got["worker_rank"] != "2" {
		t.Fatalf("worker_rank=%q", got["worker_rank"])
	}
}

func TestTimestampToMicros(t *testing.T) {
	if got := TimestampToMicros(1750000000.5); got != 1750000000.5*1e6 {
		t.Fatalf("seconds: got %f", got)
	}
	alreadyUs := 1.75e15
	if got := TimestampToMicros(alreadyUs); got != alreadyUs {
		t.Fatalf("micros: got %f", got)
	}
}

func TestLineToEventSkipsNoise(t *testing.T) {
	if LineToEvent("Traceback (most recent call last):") != nil {
		t.Fatal("expected skip")
	}
	if LineToEvent("") != nil {
		t.Fatal("expected skip")
	}
}

func TestLineToEventInstantCrash(t *testing.T) {
	line := "ts:1750000000060000.000;PID:100; TID:2; name: prepare_chunks_thread_crashed_TypeError;ph: I;cname: terrible;error: TypeError: Session.__init__() got an unexpected keyword argument 'data_connection_id';worker_rank: 2;"
	ev := LineToEvent(line)
	if ev == nil {
		t.Fatal("expected event")
	}
	if ev.Name != "prepare_chunks_thread_crashed_TypeError" {
		t.Fatalf("name=%s", ev.Name)
	}
	if ev.EventType != trace_event.INSTANT {
		t.Fatalf("ph=%s", ev.EventType)
	}
	if ev.Cname != "terrible" {
		t.Fatalf("cname=%s", ev.Cname)
	}
	if ev.Scope != "t" {
		t.Fatalf("scope=%q", ev.Scope)
	}
	if ev.Args["error"] == "" || !strings.Contains(ev.Args["error"], "data_connection_id") {
		t.Fatalf("args=%v", ev.Args)
	}
	if ev.TimestampUs < 1e12 {
		t.Fatalf("expected microseconds, got %f", ev.TimestampUs)
	}
}

func TestLineToEventDoesNotLeakCname(t *testing.T) {
	first := LineToEvent("ts:1;PID:1; TID:1; name: crashed;ph: I;cname: terrible;")
	second := LineToEvent("ts:2;PID:1; TID:1; name: download_chunk_0;ph: B;")
	if first == nil || second == nil {
		t.Fatal("expected both events")
	}
	if first.Cname != "terrible" {
		t.Fatalf("first cname=%s", first.Cname)
	}
	if second.Cname != "" {
		t.Fatalf("cname leaked into second event: %q", second.Cname)
	}
	if second.EventType != trace_event.BEGIN {
		t.Fatalf("second ph=%s", second.EventType)
	}
}

func TestParseFileSample(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "litdata_debug.log")
	outPath := filepath.Join(dir, "trace.json")

	src, err := os.ReadFile(filepath.Join("testdata", "sample.log"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(logPath, src, 0644); err != nil {
		t.Fatal(err)
	}

	stats, err := ParseFile(logPath, 2, 100, outPath, nil)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Complete != 2 {
		t.Fatalf("complete spans: %+v", stats)
	}
	if stats.Instant != 1 || stats.Crashes != 1 {
		t.Fatalf("instant/crash: %+v", stats)
	}
	if stats.Skipped != 3 {
		t.Fatalf("skipped traceback lines: %+v", stats)
	}
	if stats.UnmatchedBegins != 0 || stats.UnmatchedEnds != 0 {
		t.Fatalf("unmatched: %+v", stats)
	}
	if stats.Processes < 1 {
		t.Fatal("expected process metadata")
	}

	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	var doc trace_writer.ChromeTrace
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, data[:min(len(data), 200)])
	}
	if len(doc.TraceEvents) != stats.Events {
		t.Fatalf("json events %d vs stats %d", len(doc.TraceEvents), stats.Events)
	}

	var sawCrash, sawProcessName bool
	for _, e := range doc.TraceEvents {
		if e.EventType != trace_event.METADATA && e.TimestampUs < 1e12 {
			t.Fatalf("timestamp not in microseconds: %f (%s)", e.TimestampUs, e.Name)
		}
		if strings.Contains(e.Name, "prepare_chunks_thread_crashed") {
			sawCrash = true
			if e.EventType != trace_event.INSTANT {
				t.Fatalf("crash ph=%s", e.EventType)
			}
		}
		if e.Name == "process_name" {
			sawProcessName = true
		}
	}
	if !sawCrash {
		t.Fatal("missing crash instant in output")
	}
	if !sawProcessName {
		t.Fatal("missing process_name metadata")
	}
}

func TestParseEventStableNames(t *testing.T) {
	line := "ts:1786700000000000.000;PID:9; TID:3; name: download;ph: B;cat: download;cname: rail_load;chunk: 12;worker_rank: 1;"
	ev := LineToEvent(line)
	if ev == nil {
		t.Fatal("expected event")
	}
	if ev.Name != "download" || ev.Categories != "download" {
		t.Fatalf("name=%s cat=%s", ev.Name, ev.Categories)
	}
	if ev.Args["chunk"] != "12" {
		t.Fatalf("args=%v", ev.Args)
	}
	if ev.ThreadID != 3 {
		t.Fatalf("tid=%d", ev.ThreadID)
	}
}

func TestCategoryFilter(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "litdata_debug.log")
	outPath := filepath.Join(dir, "trace.json")
	src, err := os.ReadFile(filepath.Join("testdata", "sample.log"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(logPath, src, 0644); err != nil {
		t.Fatal(err)
	}
	stats, err := ParseFileWithOptions(logPath, outPath, ParseOptions{
		Workers:    1,
		Compact:    true,
		Categories: map[string]struct{}{"crash": {}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if stats.Crashes != 1 {
		t.Fatalf("expected only crash, got %+v", stats)
	}
	if stats.Begin != 0 || stats.End != 0 {
		t.Fatalf("filtered download/decompress should be gone: %+v", stats)
	}
}

func TestParseFileGzip(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "litdata_debug.log")
	jsonPath := filepath.Join(dir, "trace.json")
	gzPath := filepath.Join(dir, "trace.json.gz")
	src, err := os.ReadFile(filepath.Join("testdata", "sample.log"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(logPath, src, 0644); err != nil {
		t.Fatal(err)
	}

	jsonStats, err := ParseFile(logPath, 1, 100, jsonPath, nil)
	if err != nil {
		t.Fatal(err)
	}
	gzStats, err := ParseFile(logPath, 1, 100, gzPath, nil)
	if err != nil {
		t.Fatal(err)
	}
	if jsonStats.Events != gzStats.Events {
		t.Fatalf("event count json=%d gz=%d", jsonStats.Events, gzStats.Events)
	}

	jsonInfo, err := os.Stat(jsonPath)
	if err != nil {
		t.Fatal(err)
	}
	gzInfo, err := os.Stat(gzPath)
	if err != nil {
		t.Fatal(err)
	}
	if gzInfo.Size() >= jsonInfo.Size() {
		t.Fatalf("gzip should be smaller: json=%d gz=%d", jsonInfo.Size(), gzInfo.Size())
	}

	doc, err := trace_writer.UnmarshalChromeTrace(gzPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.TraceEvents) != gzStats.Events {
		t.Fatalf("gunzip events %d vs stats %d", len(doc.TraceEvents), gzStats.Events)
	}
}

func TestOldSecondsLogConverts(t *testing.T) {
	line := "ts:1750000000.050;PID:9; TID:1; name: decompress;ph: B;cname: cq_build_attempt_running;"
	ev := LineToEvent(line)
	if ev == nil {
		t.Fatal("expected event")
	}
	want := 1750000000.050 * 1e6
	if ev.TimestampUs != want {
		t.Fatalf("ts=%f want %f", ev.TimestampUs, want)
	}
}
