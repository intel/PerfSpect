// Copyright (C) 2021-2025 Intel Corporation
// SPDX-License-Identifier: BSD-3-Clause

package instructions

import (
	"strings"
	"testing"

	"perfspect/internal/instructions"
	"perfspect/internal/script"
	"perfspect/internal/table"
)

// TestAPXEstimateWithNothingAnalyzable covers a collection with no annotatable symbols
// (stripped or agentless JIT code). A 0.00% gain derived from no data would read as a
// measurement saying APX would not help, rather than as an absence of evidence.
func TestAPXEstimateWithNothingAnalyzable(t *testing.T) {
	for _, tc := range []struct {
		name    string
		outputs map[string]script.ScriptOutput
	}{
		{"no script output at all", map[string]script.ScriptOutput{}},
		{"script ran but found nothing", map[string]script.ScriptOutput{
			script.HotCodeAnnotateScriptName: {Stdout: "########## perf_event ##########\ncycles:upp\n"},
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fields := apxEstimateTableValues(tc.outputs)
			if len(fields) != 1 {
				t.Fatalf("got %d fields, want a single explanatory one; a full table of "+
					"zeroes would imply APX was evaluated and found not to help", len(fields))
			}
			v := fields[0].Values[0]
			if !strings.Contains(v, "not available") {
				t.Errorf("field value = %q, want it to say the estimate is not available", v)
			}
			// It must not present a number that could be mistaken for a result.
			if strings.Contains(v, "0.00%") {
				t.Errorf("field value = %q, want no percentage at all", v)
			}
		})
	}
}

// TestAPXEstimatePopulatedWhenSymbolsExist is the counterpart: given real annotated
// output, the full estimate is reported rather than the placeholder.
func TestAPXEstimatePopulatedWhenSymbolsExist(t *testing.T) {
	// Minimal sectioned output with one annotated symbol carrying stack traffic.
	stdout := strings.Join([]string{
		"########## perf_event ##########",
		"cycles:upp",
		"########## perf_report ##########",
		" 50.00% |prog|prog|[.] hot",
		"########## annotate_0 ##########",
		"sym=hot",
		"dso=prog",
		" Percent |	Source code & Disassembly of prog for cycles:upp",
		"    0.00 :   1000:   push   %rbp",
		"    0.00 :   1001:   mov    %rsp,%rbp",
		"   50.00 :   1004:   mov    %rax,-0x8(%rbp)",
		"   50.00 :   1008:   mov    -0x8(%rbp),%rbx",
		"",
	}, "\n")
	fields := apxEstimateTableValues(map[string]script.ScriptOutput{
		script.HotCodeAnnotateScriptName: {Stdout: stdout},
	})
	if len(fields) < 5 {
		t.Fatalf("got %d fields, want the full estimate", len(fields))
	}
	var names []string
	for _, f := range fields {
		names = append(names, f.Name)
	}
	joined := strings.Join(names, ",")
	for _, want := range []string{"Estimated Gain (realistic)", "GP Spill/Reload Cost", "Caveat"} {
		if !strings.Contains(joined, want) {
			t.Errorf("fields %v, want one named %q", names, want)
		}
	}
}

// TestAPXEstimateWithheldWithoutPreciseSampling covers precise_ip=0: the spill costs are
// noise, so no number is shown. Skid (precise_ip=1) is biased but bounded, so it stays.
func TestAPXEstimateWithheldWithoutPreciseSampling(t *testing.T) {
	annotated := strings.Join([]string{
		"########## perf_report ##########",
		" 50.00% |prog|prog|[.] hot",
		"########## annotate_0 ##########",
		"sym=hot",
		"dso=prog",
		"   50.00 :   1004:   mov    %rax,-0x8(%rsp)",
		"   50.00 :   1008:   mov    -0x8(%rsp),%rbx",
		"",
	}, "\n")
	for _, tc := range []struct {
		name     string
		header   string
		withheld bool
	}{
		{"recorded precise_ip 0", "########## perf_event ##########\ncycles:u\n########## precise_ip ##########\n\n", true},
		{"older collection, plain event", "########## perf_event ##########\ncycles:u\n", true},
		{"skid is still estimated", "########## perf_event ##########\ncycles:up\n########## precise_ip ##########\n1\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fields := apxEstimateTableValues(map[string]script.ScriptOutput{
				script.HotCodeAnnotateScriptName: {Stdout: tc.header + annotated},
			})
			got := len(fields) == 1 && strings.Contains(fields[0].Values[0], "not precise")
			if got != tc.withheld {
				t.Errorf("withheld = %v, want %v (fields %+v)", got, tc.withheld, fields)
			}
		})
	}
}

// TestObjdumpMissingReported checks that a target without objdump is named as the cause
// in the JIT note and the Insights, rather than left to look like stripped binaries.
func TestObjdumpMissingReported(t *testing.T) {
	stdout := strings.Join([]string{
		"########## perf_event ##########", "cycles:u",
		"########## objdump_missing ##########", "objdump not found",
		"########## jit_inject ##########", "ok",
		"########## perf_report ##########",
		" 99.91% |java|jitted-11880-397.so|[.] Spill.spill(long)",
		"########## annotate_0 ##########", "sym=Spill.spill(long)", "dso=jitted-11880-397.so", "",
	}, "\n")
	outputs := map[string]script.ScriptOutput{script.HotCodeAnnotateScriptName: {Stdout: stdout}}

	var jitNote, unannotatable string
	for _, f := range collectionInfoTableValues(outputs) {
		switch f.Name {
		case "JIT Analysis":
			jitNote = f.Values[0]
		case "Unannotatable Binaries":
			unannotatable = f.Values[0]
		}
	}
	if !strings.Contains(jitNote, "objdump was not found") {
		t.Errorf("JIT Analysis = %q, want it to name the missing objdump", jitNote)
	}
	if strings.Contains(unannotatable, "-g") || !strings.Contains(unannotatable, "install binutils") {
		t.Errorf("Unannotatable Binaries = %q, want binutils advice instead of -g", unannotatable)
	}
	if insights := collectionInfoInsights(outputs, table.TableValues{}); len(insights) != 1 {
		t.Errorf("got %d insights, want 1 naming the missing objdump", len(insights))
	}

	clean := map[string]script.ScriptOutput{script.HotCodeAnnotateScriptName: {
		Stdout: strings.Replace(stdout, "########## objdump_missing ##########\nobjdump not found\n", "", 1)}}
	if insights := collectionInfoInsights(clean, table.TableValues{}); len(insights) != 0 {
		t.Errorf("got %d insights, want none when objdump is present", len(insights))
	}
}

// TestDroppedSamplesReported checks corrupt samples surface in the collection table and as
// an insight, so a skewed profile is not presented as clean.
func TestDroppedSamplesReported(t *testing.T) {
	outputs := map[string]script.ScriptOutput{script.HotCodeAnnotateScriptName: {Stdout: strings.Join([]string{
		"########## perf_event ##########", "cycles:upp",
		"########## dropped_samples ##########", "1\t99.9800",
		"########## perf_report ##########",
		" 100.000000%|java|app.so|[.] hot", "",
	}, "\n")}}
	var note string
	for _, f := range collectionInfoTableValues(outputs) {
		if f.Name == "Corrupt Samples Dropped" {
			note = f.Values[0]
		}
	}
	if want := "1 sample(s), carrying 99.98% of recorded event weight"; note != want {
		t.Errorf("Corrupt Samples Dropped = %q, want %q", note, want)
	}
	insights := collectionInfoInsights(outputs, table.TableValues{})
	if len(insights) != 1 || !strings.HasPrefix(insights[0].Justification, "1 sample(s), carrying 99.98% of recorded event weight were dropped: ") {
		t.Errorf("insights = %+v, want one naming the dropped weight", insights)
	}
}

// TestDroppedNote checks the note names its unit, and reads "none" when nothing was dropped.
func TestDroppedNote(t *testing.T) {
	for _, tc := range []struct {
		r    instructions.Result
		want string
	}{
		{instructions.Result{}, "none"},
		{instructions.Result{DroppedSamples: 3, DroppedPct: 50}, "3 sample(s), carrying 50.00% of recorded event weight"},
	} {
		if got := droppedNote(tc.r); got != tc.want {
			t.Errorf("droppedNote(%+v) = %q, want %q", tc.r, got, tc.want)
		}
	}
}

// TestBySymbolTableCollapsed checks the by-symbol table renders collapsed, with its
// description outside the collapsed block so readers know whether to expand it.
func TestBySymbolTableCollapsed(t *testing.T) {
	tv := table.TableValues{Fields: []table.Field{
		{Name: "GSTK%", Values: []string{"1.00", "0.50"}},
		{Name: "Symbol", Values: []string{"a", "b"}},
	}}
	html := registerPressureBySymbolHTMLRenderer(tv, "target")
	details := strings.Index(html, "<details>")
	if details < 0 || !strings.Contains(html, "Show / hide table (2 symbols)</summary>") {
		t.Fatalf("table not collapsed: %s", html)
	}
	if desc := strings.Index(html, "If no symbol is shared"); desc < 0 || desc > details {
		t.Errorf("description missing or inside the collapsed block: %s", html)
	}
	if tbl := strings.Index(html, "<table"); tbl < details {
		t.Errorf("table outside the collapsed block: %s", html)
	}

	empty := registerPressureBySymbolHTMLRenderer(table.TableValues{TableDefinition: table.TableDefinition{NoDataFound: "none here"}}, "target")
	if strings.Contains(empty, "<details>") || !strings.Contains(empty, "none here") {
		t.Errorf("empty table = %q, want the plain no-data message", empty)
	}
}
