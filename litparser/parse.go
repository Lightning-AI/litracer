package litparser

import (
	"strconv"
	"strings"
	"unicode"

	"github.com/deependujha/litracer/trace_event"
)

// ParseLine splits a LitData tracer line into lowercase key/value pairs.
func ParseLine(line string) map[string]string {
	result := make(map[string]string)
	ParseEventInto(line, func(key, value string) {
		result[key] = value
	})
	return result
}

// ParseEventInto walks `key: value;` pairs without allocating a map.
func ParseEventInto(line string, fn func(key, value string)) {
	i := 0
	n := len(line)
	for i < n {
		for i < n && (line[i] == ';' || line[i] == ' ') {
			i++
		}
		if i >= n {
			break
		}
		colon := strings.IndexByte(line[i:], ':')
		if colon < 0 {
			break
		}
		colon += i
		semi := strings.IndexByte(line[colon+1:], ';')
		end := n
		if semi >= 0 {
			end = colon + 1 + semi
		}
		key := asciiLowerTrim(line[i:colon])
		val := trimSpace(line[colon+1 : end])
		if key != "" {
			fn(key, val)
		}
		i = end + 1
	}
}

func asciiLowerTrim(s string) string {
	s = trimSpace(s)
	needs := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			needs = true
			break
		}
	}
	if !needs {
		return s
	}
	b := make([]byte, len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		b[i] = c
	}
	return string(b)
}

func trimSpace(s string) string {
	start, end := 0, len(s)
	for start < end && unicode.IsSpace(rune(s[start])) {
		start++
	}
	for end > start && unicode.IsSpace(rune(s[end-1])) {
		end--
	}
	return s[start:end]
}

// TimestampToMicros converts a log timestamp to Chrome-trace microseconds.
func TimestampToMicros(ts float64) float64 {
	if ts <= 0 {
		return ts
	}
	if ts < 1e12 {
		return ts * 1e6
	}
	return ts
}

// ParseEvent parses one log line into a Chrome trace event.
func ParseEvent(line string) (trace_event.TraceEvent, bool) {
	var ev trace_event.TraceEvent
	hasPh := false
	var args map[string]string
	ParseEventInto(line, func(key, value string) {
		switch key {
		case "ph":
			hasPh = true
			ev.EventType = trace_event.TraceEventType(value)
		case "name":
			ev.Name = value
		case "ts":
			ev.TimestampUs, _ = strconv.ParseFloat(value, 64)
		case "pid":
			ev.ProcessID, _ = strconv.Atoi(value)
		case "tid":
			ev.ThreadID, _ = strconv.Atoi(value)
		case "cname":
			ev.Cname = value
		case "cat":
			ev.Categories = value
		case "s":
			ev.Scope = value
		case "dur":
			ev.DurationUs, _ = strconv.ParseFloat(value, 64)
		default:
			if args == nil {
				args = make(map[string]string, 8)
			}
			args[key] = value
		}
	})
	if !hasPh || ev.Name == "" {
		return ev, false
	}
	ev.TimestampUs = TimestampToMicros(ev.TimestampUs)
	if ev.EventType == trace_event.INSTANT && ev.Scope == "" {
		ev.Scope = "t"
	}
	if ev.Categories == "" {
		ev.Categories = inferCategory(ev.Name)
	}
	ev.Args = args
	return ev, true
}

// LineToEvent is the pointer wrapper kept for tests.
func LineToEvent(line string) *trace_event.TraceEvent {
	ev, ok := ParseEvent(line)
	if !ok {
		return nil
	}
	return &ev
}

func inferCategory(name string) string {
	switch {
	case name == "download" || strings.HasPrefix(name, "download_chunk") || name == "prefetch" || strings.HasPrefix(name, "prefetch_download"):
		return "download"
	case name == "read" || strings.HasPrefix(name, "read_chunk"):
		return "read"
	case name == "delete" || strings.HasPrefix(name, "delete_chunk"):
		return "delete"
	case name == "decompress":
		return "decompress"
	case name == "batch":
		return "batch"
	case name == "sample" || strings.HasPrefix(name, "getitem") || strings.HasPrefix(name, "item_loader"):
		return "sample"
	case name == "dataloader" || name == "combined" || strings.HasPrefix(name, "iterating_"):
		return "epoch"
	case name == "lock" || strings.HasPrefix(name, "increment_lock") || strings.HasPrefix(name, "decrement_lock"):
		return "lock"
	case name == "crash" || strings.Contains(name, "crashed"):
		return "crash"
	default:
		return "other"
	}
}
