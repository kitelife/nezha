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

var (
	// markerLine matches the marker on its own line. Models sometimes wrap it
	// in inline code or emphasis despite the prompt, so a short run of
	// backticks, tildes, asterisks or underscores on either side is accepted
	// and removed together with the marker.
	markerLine = regexp.MustCompile(`(?m)^[ \t>]*(?:[` + "`" + `~*_]{1,3}[ \t]*)?` +
		regexp.QuoteMeta(ReportMarker) + `[ \t]*(?:[` + "`" + `~*_]{1,3})?[ \t]*\r?\n?`)
	reportTitle   = regexp.MustCompile(`(?m)^#{1,6}[ \t]+MR[ \t]*分析报告[ \t]*$`)
	reportHeading = regexp.MustCompile(`(?m)^#{1,6}[ \t]+\S`)
)

// ReportFilter turns a streamed answer into just the final report. The model
// often narrates what it is about to do ("I'll start by reading the diff...")
// before it settles down to the report; the marker keeps that out of the page.
// When a model ignores the marker, the fixed report title is preferred over the
// first Markdown heading, so a "## 阅读计划" preamble does not become the report.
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
		return stripMarker(delta)
	}
	f.pending.WriteString(delta)
	text := f.pending.String()

	if loc := markerLine.FindStringIndex(text); loc != nil {
		f.ready = true
		f.pending.Reset()
		before, after := text[:loc[0]], text[loc[1]:]
		// A repeated marker can end up after an already-written report. Keep
		// that report instead of discarding everything ahead of the marker.
		if strings.TrimSpace(after) == "" && hasReportTitle(before) {
			report, _ := extractReport(before)
			return stripMarker(report)
		}
		return stripMarker(strings.TrimLeft(after, "\r\n"))
	}

	if len(text) > maxPreambleBytes {
		f.ready = true
		f.pending.Reset()
		if report, ok := extractReport(text); ok {
			return stripMarker(report)
		}
		// No heading to anchor on: rather than lose a report, treat all of it
		// as the answer.
		return stripMarker(text)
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
	return stripMarker(report)
}

// extractReport prefers the fixed report title over any other heading, then
// falls back to the first Markdown heading, dropping the narration ahead of it.
func extractReport(text string) (string, bool) {
	text = strings.TrimLeft(text, "\r\n \t")
	if loc := reportTitle.FindStringIndex(text); loc != nil {
		return strings.TrimLeft(text[loc[0]:], "\r\n"), true
	}
	if loc := reportHeading.FindStringIndex(text); loc != nil {
		return strings.TrimLeft(text[loc[0]:], "\r\n"), true
	}
	return text, false
}

func hasReportTitle(text string) bool {
	return reportTitle.MatchString(text)
}

// stripMarker removes every marker line, including the backticks or emphasis a
// model may have wrapped around it.
func stripMarker(text string) string {
	text = markerLine.ReplaceAllString(text, "")
	return strings.ReplaceAll(text, ReportMarker, "")
}
