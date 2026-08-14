# Litracer

A tool for converting Lightning AI's LitData tracer logs to Chrome/Perfetto trace files.

<img width="1439" alt="Screenshot 2025-04-08 12 35 15 PM" src="https://github.com/user-attachments/assets/cfa919c8-2ba2-4a7a-b054-d94ccb3e15b1" />

---

## Install

- From source (this repo)

```bash
go build -o litracer .
```

- Download using go

```bash
go install github.com/deependujha/litracer@latest
```

---

## Usage

```python
from litdata.debugger import enable_tracer

enable_tracer(level="chunk", log_file="litdata_debug.log")
# level="batch" | "chunk" | "sample" | "debug"
# categories=["download", "read", "delete"]
```

```bash
python train.py
litracer --quiet --validate -o litdata_trace.json litdata_debug.log
litracer --quiet --cat download,read,delete -o io.json litdata_debug.log
# open the json in https://ui.perfetto.dev
```

Flags:

```txt
Usage:
  litracer [flags] <log_file>

Flags:
  -h, --help            help
  -o, --output string   Path to the output trace file (default "litdata_trace.json")
  -q, --quiet           Skip the progress UI and print a one-line summary
      --validate        Parse the output JSON and exit non-zero if it is invalid
      --cat string      Keep only these categories (download,read,delete,decompress,batch,sample,epoch,lock,crash)
      --no-complete     Keep separate B/E events instead of compacting to complete (X) spans
  -w, --workers int     Parse goroutines (default: GOMAXPROCS)
  -s, --sink int        Deprecated: ignored
```

Each log line is one Chrome event: `ts:<microseconds>;PID:<pid>; TID:<tid>; name: download;ph: B;cat: download;chunk: 12;...`.
Matched B/E pairs are compacted to complete (`ph: X`) spans for a smaller Perfetto file.
Old logs (`download_chunk_12`, Unix-second timestamps) still convert.
Crashes are instant events (`name: crash`, `ph: I`).
