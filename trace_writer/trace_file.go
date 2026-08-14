package trace_writer

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/deependujha/litracer/trace_event"
)

// ChromeTrace is a Perfetto / chrome://tracing document (used by tests).
type ChromeTrace struct {
	TraceEvents     []trace_event.TraceEvent `json:"traceEvents"`
	DisplayTimeUnit string                   `json:"displayTimeUnit"`
	OtherData       map[string]string        `json:"otherData,omitempty"`
}

// UsesGzip reports whether path should be written/read as gzip
// (Chrome JSON inside .json.gz). Perfetto and chrome://tracing both open this.
func UsesGzip(path string) bool {
	return strings.HasSuffix(strings.ToLower(path), ".gz")
}

// WriteChromeTrace writes a complete Chrome-trace JSON file.
// If path ends in .gz, the JSON is gzip-compressed (same format Chrome/Perfetto accept).
func WriteChromeTrace(path string, events []trace_event.TraceEvent) error {
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("write trace: %w", err)
	}
	defer f.Close()

	buf := bufio.NewWriterSize(f, 1<<20)
	var out io.Writer = buf
	var gz *gzip.Writer
	if UsesGzip(path) {
		gz, err = gzip.NewWriterLevel(buf, gzip.BestCompression)
		if err != nil {
			return fmt.Errorf("write gzip trace: %w", err)
		}
		out = gz
	}

	if _, err := io.WriteString(out, `{"traceEvents":[`); err != nil {
		return err
	}
	scratch := make([]byte, 0, 512)
	for i := range events {
		if i > 0 {
			if _, err := out.Write([]byte{','}); err != nil {
				return err
			}
		}
		scratch = events[i].AppendJSON(scratch[:0])
		if _, err := out.Write(scratch); err != nil {
			return err
		}
	}
	if _, err := io.WriteString(out, `],"displayTimeUnit":"ms","otherData":{"generated_by":"litracer"}}`); err != nil {
		return err
	}
	if gz != nil {
		if err := gz.Close(); err != nil {
			return err
		}
	}
	if err := buf.Flush(); err != nil {
		return err
	}
	return nil
}

// ReadChromeTraceJSON returns the uncompressed Chrome-trace JSON bytes.
func ReadChromeTraceJSON(path string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return MaybeGunzip(data)
}

// MaybeGunzip returns gzip-decoded bytes when data starts with the gzip magic.
func MaybeGunzip(data []byte) ([]byte, error) {
	if len(data) >= 2 && data[0] == 0x1f && data[1] == 0x8b {
		r, err := gzip.NewReader(bytes.NewReader(data))
		if err != nil {
			return nil, fmt.Errorf("gunzip: %w", err)
		}
		defer r.Close()
		out, err := io.ReadAll(r)
		if err != nil {
			return nil, fmt.Errorf("gunzip: %w", err)
		}
		return out, nil
	}
	return data, nil
}

// UnmarshalChromeTrace loads a .json or .json.gz Chrome trace.
func UnmarshalChromeTrace(path string) (*ChromeTrace, error) {
	data, err := ReadChromeTraceJSON(path)
	if err != nil {
		return nil, err
	}
	var doc ChromeTrace
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("invalid chrome trace JSON: %w", err)
	}
	return &doc, nil
}
