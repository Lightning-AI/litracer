package litparser

import (
	"bufio"
	"fmt"
	"os"
	"runtime"
	"sync"

	"github.com/deependujha/litracer/trace_event"
	"github.com/deependujha/litracer/trace_writer"
)

// ParseOptions controls conversion. Zero value uses GOMAXPROCS workers and
// compact complete events (B/E pairs become ph=X).
type ParseOptions struct {
	Workers    int
	Categories map[string]struct{}
	Compact    bool
	Progress   chan int
}

// ParseFile converts a LitData tracer log into a Chrome/Perfetto JSON file.
func ParseFile(filepath string, numWorkers int, sinkLimit int, outputFile string, parsedLinesCountChan chan int) (*ParseStats, error) {
	_ = sinkLimit
	return ParseFileWithOptions(filepath, outputFile, ParseOptions{
		Workers:  numWorkers,
		Compact:  true,
		Progress: parsedLinesCountChan,
	})
}

// ParseFileWithOptions is the full conversion entry point.
func ParseFileWithOptions(filepath, outputFile string, opts ParseOptions) (*ParseStats, error) {
	if opts.Progress != nil {
		defer close(opts.Progress)
	}

	lines, err := readLines(filepath)
	if err != nil {
		return nil, err
	}

	workers := opts.Workers
	if workers < 1 {
		workers = runtime.GOMAXPROCS(0)
		if workers < 1 {
			workers = 1
		}
	}
	if workers > len(lines) && len(lines) > 0 {
		workers = len(lines)
	}

	parsed := parseLines(lines, workers, opts.Progress)
	if len(opts.Categories) > 0 {
		filtered := parsed[:0]
		for i := range parsed {
			if _, ok := opts.Categories[parsed[i].Categories]; ok {
				filtered = append(filtered, parsed[i])
			}
		}
		parsed = filtered
	}

	parsedCount := len(parsed)
	meta := metadataEvents(parsed)
	all := make([]trace_event.TraceEvent, 0, len(meta)+len(parsed))
	all = append(all, meta...)
	all = append(all, parsed...)
	if opts.Compact {
		all = compactComplete(all)
	}

	stats := computeStats(len(lines), parsedCount, all)
	if err := trace_writer.WriteChromeTrace(outputFile, all); err != nil {
		return nil, err
	}
	return stats, nil
}

func parseLines(lines []string, workers int, progress chan int) []trace_event.TraceEvent {
	if len(lines) == 0 {
		return nil
	}
	if workers < 1 {
		workers = 1
	}
	parts := make([][]trace_event.TraceEvent, workers)
	var wg sync.WaitGroup
	chunk := (len(lines) + workers - 1) / workers
	for w := 0; w < workers; w++ {
		lo := w * chunk
		hi := lo + chunk
		if hi > len(lines) {
			hi = len(lines)
		}
		if lo >= hi {
			continue
		}
		wg.Add(1)
		go func(slot, lo, hi int) {
			defer wg.Done()
			out := make([]trace_event.TraceEvent, 0, hi-lo)
			for i := lo; i < hi; i++ {
				if ev, ok := ParseEvent(lines[i]); ok {
					out = append(out, ev)
				}
			}
			parts[slot] = out
			if progress != nil {
				progress <- hi - lo
			}
		}(w, lo, hi)
	}
	wg.Wait()

	total := 0
	for _, p := range parts {
		total += len(p)
	}
	events := make([]trace_event.TraceEvent, 0, total)
	for _, p := range parts {
		events = append(events, p...)
	}
	return events
}

func compactComplete(events []trace_event.TraceEvent) []trace_event.TraceEvent {
	type key struct {
		pid  int
		tid  int
		name string
	}
	stacks := make(map[key][]int, 64)
	drop := make([]bool, len(events))
	for i := range events {
		e := &events[i]
		switch e.EventType {
		case trace_event.BEGIN:
			k := key{e.ProcessID, e.ThreadID, e.Name}
			stacks[k] = append(stacks[k], i)
		case trace_event.END:
			k := key{e.ProcessID, e.ThreadID, e.Name}
			st := stacks[k]
			if len(st) == 0 {
				continue
			}
			bi := st[len(st)-1]
			stacks[k] = st[:len(st)-1]
			b := &events[bi]
			b.EventType = trace_event.COMPLETE
			dur := e.TimestampUs - b.TimestampUs
			if dur < 0 {
				dur = 0
			}
			b.DurationUs = dur
			drop[i] = true
		}
	}
	out := make([]trace_event.TraceEvent, 0, len(events))
	for i := range events {
		if !drop[i] {
			out = append(out, events[i])
		}
	}
	return out
}

func readLines(filepath string) ([]string, error) {
	file, err := os.Open(filepath)
	if err != nil {
		return nil, fmt.Errorf("failed to open file: %w", err)
	}
	defer file.Close()

	var lines []string
	scanner := bufio.NewScanner(file)
	buf := make([]byte, 0, 64*1024)
	scanner.Buffer(buf, 4*1024*1024)
	for scanner.Scan() {
		lines = append(lines, scanner.Text())
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("error reading file: %w", err)
	}
	return lines, nil
}
