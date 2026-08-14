package trace_writer

import (
	"bufio"
	"fmt"
	"os"

	"github.com/deependujha/litracer/trace_event"
)

// ChromeTrace is a Perfetto / chrome://tracing document (used by tests).
type ChromeTrace struct {
	TraceEvents     []trace_event.TraceEvent `json:"traceEvents"`
	DisplayTimeUnit string                   `json:"displayTimeUnit"`
	OtherData       map[string]string        `json:"otherData,omitempty"`
}

// WriteChromeTrace writes a complete, valid JSON trace file without
// reflecting the whole slice through encoding/json.
func WriteChromeTrace(path string, events []trace_event.TraceEvent) error {
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("write trace: %w", err)
	}
	defer f.Close()

	buf := bufio.NewWriterSize(f, 1<<20)
	if _, err := buf.WriteString(`{"traceEvents":[`); err != nil {
		return err
	}
	scratch := make([]byte, 0, 512)
	for i := range events {
		if i > 0 {
			if err := buf.WriteByte(','); err != nil {
				return err
			}
		}
		scratch = events[i].AppendJSON(scratch[:0])
		if _, err := buf.Write(scratch); err != nil {
			return err
		}
	}
	if _, err := buf.WriteString(`],"displayTimeUnit":"ms","otherData":{"generated_by":"litracer"}}`); err != nil {
		return err
	}
	if err := buf.Flush(); err != nil {
		return err
	}
	return nil
}
