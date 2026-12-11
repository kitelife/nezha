package mr

import "testing"

func TestReportFilterDropsNarrationBeforeMarker(t *testing.T) {
	filter := NewReportFilter()
	var report string
	for _, delta := range []string{
		"分析报告\nI'll start by reading the diff",
		" and examining the code.",
		"\n<<<MR_REP",
		"ORT>>>\n# MR 分析报告\n",
		"1. 结论\n",
		"需修改后合入。",
	} {
		report += filter.Write(delta)
	}
	report += filter.Finish()
	want := "# MR 分析报告\n1. 结论\n需修改后合入。"
	if report != want {
		t.Fatalf("report = %q, want %q", report, want)
	}
}

func TestReportFilterFallsBackToFirstHeading(t *testing.T) {
	filter := NewReportFilter()
	report := filter.Write("I'll check the diff first.\n分析报告\n# MR 分析报告\n## 1. 结论\n可合入。")
	report += filter.Finish()
	if report != "# MR 分析报告\n## 1. 结论\n可合入。" {
		t.Fatalf("report = %q", report)
	}
}

func TestReportFilterFallsBackToReportTitle(t *testing.T) {
	filter := NewReportFilter()
	report := filter.Write("## 阅读计划\n先读 diff。\n# MR 分析报告\n## 1. 结论\n可合入。")
	report += filter.Finish()
	if report != "# MR 分析报告\n## 1. 结论\n可合入。" {
		t.Fatalf("report = %q", report)
	}
}

func TestReportFilterWithoutHeadingKeepsAnswer(t *testing.T) {
	filter := NewReportFilter()
	report := filter.Write("没有 Markdown 标题的报告。")
	report += filter.Finish()
	if report != "没有 Markdown 标题的报告。" {
		t.Fatalf("report = %q", report)
	}
}

func TestReportFilterRemovesRepeatedMarker(t *testing.T) {
	filter := NewReportFilter()
	report := filter.Write(ReportMarker + "\n# 报告\n")
	report += filter.Write("正文\n" + ReportMarker + "\n结尾")
	report += filter.Finish()
	if report != "# 报告\n正文\n结尾" {
		t.Fatalf("report = %q", report)
	}
}

func TestReportFilterAcceptsBacktickedMarker(t *testing.T) {
	filter := NewReportFilter()
	report := filter.Write("准备输出。\n`" + ReportMarker + "`\n# 报告\n正文")
	report += filter.Finish()
	if report != "# 报告\n正文" {
		t.Fatalf("report = %q", report)
	}
}

func TestReportFilterKeepsReportBeforeTrailingMarker(t *testing.T) {
	filter := NewReportFilter()
	report := filter.Write("# MR 分析报告\n## 1. 结论\n可合入。\n" + ReportMarker)
	report += filter.Finish()
	if report != "# MR 分析报告\n## 1. 结论\n可合入。\n" {
		t.Fatalf("report = %q", report)
	}
}
