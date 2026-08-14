package trace_event

import (
	"strconv"
)

// TraceEvent represents a Chrome / Perfetto trace event.
type TraceEvent struct {
	Name        string            `json:"name"`
	EventType   TraceEventType    `json:"ph"`
	TimestampUs float64           `json:"ts"`
	DurationUs  float64           `json:"dur,omitempty"`
	ProcessID   int               `json:"pid"`
	ThreadID    int               `json:"tid,omitempty"`
	Categories  string            `json:"cat,omitempty"`
	Cname       string            `json:"cname,omitempty"`
	Args        map[string]string `json:"args,omitempty"`
	Scope       string            `json:"s,omitempty"`
}

func NewProcessName(processID int, processName string) TraceEvent {
	return TraceEvent{
		Name:      "process_name",
		ProcessID: processID,
		Args:      map[string]string{"name": processName},
		EventType: METADATA,
	}
}

func NewThreadName(processID int, threadID int, threadName string) TraceEvent {
	return TraceEvent{
		Name:      "thread_name",
		ProcessID: processID,
		ThreadID:  threadID,
		Args:      map[string]string{"name": threadName},
		EventType: METADATA,
	}
}

// AppendJSON writes a compact Chrome-trace object with no extra allocations
// beyond growing dst and quoting strings.
func (e *TraceEvent) AppendJSON(dst []byte) []byte {
	dst = append(dst, `{"name":`...)
	dst = strconv.AppendQuote(dst, e.Name)
	dst = append(dst, `,"ph":`...)
	dst = strconv.AppendQuote(dst, string(e.EventType))
	dst = append(dst, `,"ts":`...)
	dst = appendChromeNumber(dst, e.TimestampUs)
	if e.DurationUs != 0 {
		dst = append(dst, `,"dur":`...)
		dst = appendChromeNumber(dst, e.DurationUs)
	}
	dst = append(dst, `,"pid":`...)
	dst = strconv.AppendInt(dst, int64(e.ProcessID), 10)
	if e.ThreadID != 0 {
		dst = append(dst, `,"tid":`...)
		dst = strconv.AppendInt(dst, int64(e.ThreadID), 10)
	}
	if e.Categories != "" {
		dst = append(dst, `,"cat":`...)
		dst = strconv.AppendQuote(dst, e.Categories)
	}
	if e.Cname != "" {
		dst = append(dst, `,"cname":`...)
		dst = strconv.AppendQuote(dst, e.Cname)
	}
	if e.Scope != "" {
		dst = append(dst, `,"s":`...)
		dst = strconv.AppendQuote(dst, e.Scope)
	}
	if len(e.Args) > 0 {
		dst = append(dst, `,"args":{`...)
		first := true
		for k, v := range e.Args {
			if !first {
				dst = append(dst, ',')
			}
			first = false
			dst = strconv.AppendQuote(dst, k)
			dst = append(dst, ':')
			dst = strconv.AppendQuote(dst, v)
		}
		dst = append(dst, '}')
	}
	dst = append(dst, '}')
	return dst
}

// appendChromeNumber writes an integer when the value is whole microseconds.
func appendChromeNumber(dst []byte, v float64) []byte {
	if v == float64(int64(v)) {
		return strconv.AppendInt(dst, int64(v), 10)
	}
	return strconv.AppendFloat(dst, v, 'f', 3, 64)
}
