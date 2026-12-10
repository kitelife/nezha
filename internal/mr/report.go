package mr

import (
	"regexp"
	"strings"
)

// ReportMarker separates the final report from the model's narration and tool
// preparation. Everything before it is dropped from the stored report.
const ReportMarker = "<<<MR_REPORT>>>"

// maxPreambleBytes bounds how much text is held before the marker appears. A
// model that ignores the marker would otherwise keep the whole answer in
// memory until the run ends.
const maxPreambleBytes = 128 << 10

var reportHeading = regexp.MustCompile(`(?m)^#{1,6}[ \t]+\S`)

// ReportFilter turns a streamed answer into just the final report. The model
// often narrates what it is about to do ("I'll start by reading the diff...")
// before it settles down to the report; the marker keeps that out of the page.
// When a model ignores the marker, the first Markdown heading is used as the
// start, which also drops such narration.
type ReportFilter struct {
	pending strings.Builder
	ready   bool
}

// NewReportFilter returns a filter for one streamed answer.
func NewReportFilter() *ReportFilter {
	return &ReportFilter{}
}

// Write accepts a streamed delta and returns the part that belongs in the
// report, which may be empty while the preamble is still arriving.
func (f *ReportFilter) Write(delta string) string {
	if delta == "" {
		return ""
	}
	if f.ready {
		return strings.ReplaceAll(delta, ReportMarker, "")
	}
	f.pending.WriteString(delta)
	text := f.pending.String()

	if index := strings.Index(text, ReportMarker); index >= 0 {
		f.ready = true
		f.pending.Reset()
		report := text[index+len(ReportMarker):]
		return strings.ReplaceAll(strings.TrimLeft(report, "\r\n"), ReportMarker, "")
	}

	if len(text) > maxPreambleBytes {
		f.ready = true
		f.pending.Reset()
		if report, ok := extractReport(text); ok {
			return strings.ReplaceAll(report, ReportMarker, "")
		}
		// No heading to anchor on: rather than lose a report, treat all of it
		// as the answer.
		return strings.ReplaceAll(text, ReportMarker, "")
	}
	return ""
}

// Finish returns whatever still belongs to the report when the model never
// emitted the marker.
func (f *ReportFilter) Finish() string {
	if f.ready {
		return ""
	}
	f.ready = true
	text := f.pending.String()
	f.pending.Reset()
	report, _ := extractReport(text)
	return strings.ReplaceAll(report, ReportMarker, "")
}

// extractReport starts the report at the first Markdown heading, dropping the
// narration ahead of it.
func extractReport(text string) (string, bool) {
	text = strings.TrimLeft(text, "\r\n \t")
	if loc := reportHeading.FindStringIndex(text); loc != nil {
		return strings.TrimLeft(text[loc[0]:], "\r\n"), true
	}
	return text, false
}
