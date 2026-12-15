package main

import "testing"

func TestExportFileName(t *testing.T) {
	cases := map[string]string{
		"《静夜思》 李白":            "《静夜思》 李白",
		"a/b\\c":              "abc",
		`bad<>:"/\|?*name`:    "badname",
		"  .hidden.  ":        "hidden",
		"":                    "古文赏析",
		"   ":                 "古文赏析",
		"...":                 "古文赏析",
		"line\nbreak\x01name": "linebreakname",
	}
	for input, want := range cases {
		if got := exportFileName(input); got != want {
			t.Errorf("exportFileName(%q) = %q, want %q", input, got, want)
		}
	}
}
