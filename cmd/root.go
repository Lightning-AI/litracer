package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/deependujha/litracer/bubbletea"
	"github.com/deependujha/litracer/litparser"
	"github.com/deependujha/litracer/os_utils"
	"github.com/deependujha/litracer/trace_writer"
	"github.com/spf13/cobra"
)

var outputFilepath string
var numWorkers int
var sinkLimit int
var quiet bool
var validate bool
var noComplete bool
var categories string

var rootCmd = &cobra.Command{
	Use:   "litracer",
	Short: "Convert Lightning AI LitData tracer logs to Chrome/Perfetto traces",
	Long:  `A tool for converting Lightning AI's LitData logs to Chrome-compatible trace files.`,
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		logFilePath := args[0]

		if !os_utils.DoesFileExist(logFilePath) {
			fmt.Fprintln(os.Stderr, "File does not exist:", logFilePath)
			os.Exit(1)
		}

		opts := litparser.ParseOptions{
			Workers: numWorkers,
			Compact: !noComplete,
		}
		if categories != "" {
			opts.Categories = make(map[string]struct{})
			for _, c := range strings.Split(categories, ",") {
				c = strings.TrimSpace(strings.ToLower(c))
				if c != "" {
					opts.Categories[c] = struct{}{}
				}
			}
		}

		if quiet || os.Getenv("TERM") == "dumb" {
			stats, err := litparser.ParseFileWithOptions(logFilePath, outputFilepath, opts)
			if err != nil {
				fmt.Fprintln(os.Stderr, "parse error:", err)
				os.Exit(1)
			}
			fmt.Println(stats.String())
			fmt.Println("wrote", formatWrote(outputFilepath))
			if validate {
				if err := validateTrace(outputFilepath, stats); err != nil {
					fmt.Fprintln(os.Stderr, "validate:", err)
					os.Exit(1)
				}
				fmt.Println("validate: ok")
			}
			return
		}

		fmt.Println()
		stats := bubbletea.Run(logFilePath, opts, outputFilepath)
		if validate {
			if err := validateTrace(outputFilepath, stats); err != nil {
				fmt.Fprintln(os.Stderr, "validate:", err)
				os.Exit(1)
			}
			fmt.Println("validate: ok")
		}
	},
}

func validateTrace(path string, stats *litparser.ParseStats) error {
	data, err := trace_writer.ReadChromeTraceJSON(path)
	if err != nil {
		return err
	}
	var doc struct {
		TraceEvents []json.RawMessage `json:"traceEvents"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return fmt.Errorf("invalid chrome trace JSON: %w", err)
	}
	if stats != nil && len(doc.TraceEvents) != stats.Events {
		return fmt.Errorf("event count mismatch: json=%d stats=%d", len(doc.TraceEvents), stats.Events)
	}
	if stats != nil && (stats.UnmatchedBegins > 0 || stats.UnmatchedEnds > 0) {
		fmt.Fprintf(os.Stderr, "warning: unmatched duration events B=%d E=%d\n", stats.UnmatchedBegins, stats.UnmatchedEnds)
	}
	return nil
}

func formatWrote(path string) string {
	info, err := os.Stat(path)
	if err != nil {
		return path
	}
	return fmt.Sprintf("%s (%s)", path, formatBytes(info.Size()))
}

func formatBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for n/div >= unit && exp < 4 {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGT"[exp])
}

func init() {
	rootCmd.Flags().StringVarP(&outputFilepath, "output", "o", "litdata_trace.json.gz", "Path to the output trace (.json or gzip Chrome JSON .json.gz)")
	rootCmd.Flags().IntVarP(&numWorkers, "workers", "w", 0, "Parse goroutines (default: GOMAXPROCS)")
	rootCmd.Flags().IntVarP(&sinkLimit, "sink", "s", 100, "Deprecated: ignored")
	rootCmd.Flags().BoolVarP(&quiet, "quiet", "q", false, "Skip the progress UI and print a one-line summary")
	rootCmd.Flags().BoolVar(&validate, "validate", false, "Parse the output JSON and exit non-zero if it is invalid")
	rootCmd.Flags().BoolVar(&noComplete, "no-complete", false, "Keep separate B/E events instead of compacting to complete (X) spans")
	rootCmd.Flags().StringVar(&categories, "cat", "", "Comma-separated categories to keep (download,read,delete,decompress,batch,sample,epoch,lock,crash)")
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
