package litparser

import (
	"fmt"
	"sort"
	"strings"

	"github.com/deependujha/litracer/trace_event"
)

// ParseStats summarizes a converted trace.
type ParseStats struct {
	Lines            int
	Events           int
	Skipped          int
	Begin            int
	End              int
	Instant          int
	Complete         int
	Metadata         int
	Crashes          int
	Processes        int
	Threads          int
	UnmatchedBegins  int
	UnmatchedEnds    int
	UnmatchedNames   []string
	DurationUs       float64
	CrashEventNames  []string
	EventsByNamePref map[string]int
	DurationByCat    map[string]float64
	CountByCat       map[string]int
}

func (s ParseStats) String() string {
	msg := fmt.Sprintf(
		"lines=%d events=%d skipped=%d B=%d E=%d X=%d I=%d unmatched_B=%d unmatched_E=%d crashes=%d processes=%d duration_ms=%.1f",
		s.Lines, s.Events, s.Skipped, s.Begin, s.End, s.Complete, s.Instant,
		s.UnmatchedBegins, s.UnmatchedEnds, s.Crashes, s.Processes, s.DurationUs/1000.0,
	)
	if len(s.DurationByCat) > 0 {
		parts := make([]string, 0, len(s.DurationByCat))
		for _, cat := range []string{"download", "read", "delete", "decompress", "batch", "sample", "epoch", "lock"} {
			if d, ok := s.DurationByCat[cat]; ok {
				parts = append(parts, fmt.Sprintf("%s=%.1fms", cat, d/1000.0))
			}
		}
		if len(parts) > 0 {
			msg += " " + strings.Join(parts, " ")
		}
	}
	if len(s.UnmatchedNames) > 0 {
		msg += " unmatched=[" + strings.Join(s.UnmatchedNames, ", ") + "]"
	}
	return msg
}

type spanKey struct {
	pid  int
	tid  int
	name string
}

func computeStats(lineCount, parsedEvents int, events []trace_event.TraceEvent) *ParseStats {
	stats := &ParseStats{
		Lines:            lineCount,
		Events:           len(events),
		Skipped:          lineCount - parsedEvents,
		EventsByNamePref: map[string]int{},
		DurationByCat:    map[string]float64{},
		CountByCat:       map[string]int{},
	}

	open := map[spanKey][]float64{}
	pids := map[int]struct{}{}
	tids := map[string]struct{}{}
	var minTs, maxTs float64
	gotTs := false

	for _, e := range events {
		pids[e.ProcessID] = struct{}{}
		tids[fmt.Sprintf("%d:%d", e.ProcessID, e.ThreadID)] = struct{}{}
		cat := e.Categories
		if cat == "" {
			cat = inferCategory(e.Name)
		}
		stats.CountByCat[cat]++

		if e.EventType != trace_event.METADATA && e.TimestampUs > 0 {
			if !gotTs {
				minTs, maxTs = e.TimestampUs, e.TimestampUs
				gotTs = true
			} else {
				if e.TimestampUs < minTs {
					minTs = e.TimestampUs
				}
				if e.TimestampUs > maxTs {
					maxTs = e.TimestampUs
				}
			}
		}

		prefix := namePrefix(e.Name)
		stats.EventsByNamePref[prefix]++

		switch e.EventType {
		case trace_event.BEGIN:
			stats.Begin++
			k := spanKey{e.ProcessID, e.ThreadID, e.Name}
			open[k] = append(open[k], e.TimestampUs)
		case trace_event.END:
			stats.End++
			k := spanKey{e.ProcessID, e.ThreadID, e.Name}
			st := open[k]
			if len(st) > 0 {
				start := st[len(st)-1]
				open[k] = st[:len(st)-1]
				if e.TimestampUs > start {
					stats.DurationByCat[cat] += e.TimestampUs - start
				}
			} else {
				stats.UnmatchedEnds++
			}
		case trace_event.INSTANT:
			stats.Instant++
			if strings.Contains(strings.ToLower(e.Name), "crash") {
				stats.Crashes++
				stats.CrashEventNames = append(stats.CrashEventNames, e.Name)
			}
		case trace_event.COMPLETE:
			stats.Complete++
			stats.DurationByCat[cat] += e.DurationUs
		case trace_event.METADATA:
			stats.Metadata++
		}
	}

	openNames := []string{}
	for k, st := range open {
		if n := len(st); n > 0 {
			stats.UnmatchedBegins += n
			openNames = append(openNames, k.name)
		}
	}
	sort.Strings(openNames)
	if len(openNames) > 8 {
		openNames = append(openNames[:8], "...")
	}
	stats.UnmatchedNames = openNames
	stats.Processes = len(pids)
	stats.Threads = len(tids)
	if gotTs {
		stats.DurationUs = maxTs - minTs
	}
	return stats
}

func namePrefix(name string) string {
	if name == "download" || name == "prefetch" || name == "read" || name == "delete" ||
		name == "decompress" || name == "batch" || name == "sample" || name == "dataloader" ||
		name == "combined" || name == "lock" || name == "crash" {
		return name
	}
	for _, p := range []string{
		"download_chunk",
		"prefetch_download_chunk",
		"decompress",
		"read_chunk",
		"delete_chunk",
		"iterating_dataloader",
		"iterating_combined_dataset",
		"iterating_dataset",
		"item_loader",
		"getitem_dataset_for_chunk_index",
		"increment_lock",
		"decrement_lock",
		"prepare_chunks_thread_crashed",
		"process_name",
		"thread_name",
	} {
		if name == p || strings.HasPrefix(name, p) {
			return p
		}
	}
	return "other"
}

func metadataEvents(events []trace_event.TraceEvent) []trace_event.TraceEvent {
	type procInfo struct {
		rank   string
		worker string
		tids   map[int]string
	}
	dataloaderPids := map[int]struct{}{}
	procs := map[int]*procInfo{}
	for _, e := range events {
		if e.Name == "dataloader" || e.Name == "iterating_dataloader" {
			dataloaderPids[e.ProcessID] = struct{}{}
		}
		p, ok := procs[e.ProcessID]
		if !ok {
			p = &procInfo{tids: map[int]string{}}
			procs[e.ProcessID] = p
		}
		if e.Args != nil {
			if v, ok := e.Args["dist_global_rank"]; ok {
				p.rank = v
			}
			if v, ok := e.Args["worker_rank"]; ok {
				p.worker = v
			}
		}
		if e.ThreadID != 0 {
			label := p.tids[e.ThreadID]
			switch e.Categories {
			case "download", "delete":
				label = "prepare"
			case "read", "sample", "decompress":
				if label == "" {
					label = "reader"
				}
			}
			if label == "" {
				label = fmt.Sprintf("tid=%d", e.ThreadID)
			}
			p.tids[e.ThreadID] = label
		}
	}

	pids := make([]int, 0, len(procs))
	for pid := range procs {
		pids = append(pids, pid)
	}
	sort.Ints(pids)

	meta := make([]trace_event.TraceEvent, 0, len(pids)*2)
	for _, pid := range pids {
		p := procs[pid]
		name := fmt.Sprintf("pid=%d", pid)
		if _, isLoader := dataloaderPids[pid]; isLoader {
			name = fmt.Sprintf("dataloader (pid=%d)", pid)
		} else if p.rank != "" || p.worker != "" {
			name = fmt.Sprintf("rank=%s worker=%s (pid=%d)", p.rank, p.worker, pid)
		}
		meta = append(meta, trace_event.NewProcessName(pid, name))

		tids := make([]int, 0, len(p.tids))
		for tid := range p.tids {
			tids = append(tids, tid)
		}
		sort.Ints(tids)
		for _, tid := range tids {
			meta = append(meta, trace_event.NewThreadName(pid, tid, p.tids[tid]))
		}
	}
	return meta
}
