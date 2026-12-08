// Copyright (C) 2021-2025 Intel Corporation
// SPDX-License-Identifier: BSD-3-Clause

package script

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// selectionSnippet cuts the symbol-selection block out of the rendered hot code annotate
// script, so it can run against a fixture report without perf.
func selectionSnippet(t *testing.T) string {
	t.Helper()
	rendered := GetParameterizedScriptByName(HotCodeAnnotateScriptName, map[string]string{
		"Duration": "1", "Frequency": "1", "PIDs": "", "TopSymbols": "1", "Jobs": "1",
		"IncludeKernel": "false", "JIT": "false", "Symfs": "",
	}).ScriptTemplate
	const start = `SYMLIST="$WORKDIR/symlist.tsv"`
	const end = `if [ -s "$UNRESOLVED" ]; then`
	a := strings.Index(rendered, start)
	b := strings.Index(rendered, end)
	if a < 0 || b < a {
		t.Fatalf("selection block not found in rendered script (start %d, end %d)", a, b)
	}
	return rendered[a:b]
}

// runSelection runs the selection block on report with the given --top and returns the
// symlist and unresolved files.
func runSelection(t *testing.T, report string, top string) (symlist, unresolved string) {
	t.Helper()
	for _, tool := range []string{"bash", "awk", "sort", "head", "cut"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s not available: %v", tool, err)
		}
	}
	dir := t.TempDir()
	reportPath := filepath.Join(dir, "report.txt")
	if err := os.WriteFile(reportPath, []byte(report), 0o600); err != nil {
		t.Fatal(err)
	}
	script := "WORKDIR=\"$1\"\nREPORT_OUT=\"$2\"\ntop=\"$3\"\n" + selectionSnippet(t)
	cmd := exec.Command("bash", "-c", script, "selection", dir, reportPath, top) // #nosec G204
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("selection block failed: %v\n%s", err, out)
	}
	sl, err := os.ReadFile(filepath.Join(dir, "symlist.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	un, err := os.ReadFile(filepath.Join(dir, "unresolved.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	return string(sl), string(un)
}

// TestHotCodeSelectionSumsAcrossComms checks that symbols are ranked by HOT% summed over
// every comm they appear under, not by their heaviest single perf report row.
func TestHotCodeSelectionSumsAcrossComms(t *testing.T) {
	report := strings.Join([]string{
		"#",
		"# Overhead|Command|Shared Object|Symbol",
		"#",
		"     5.00%|main|app|[.] solo_hot",
		"     4.00%|main|app|[.] solo_warm",
		"     3.00%|worker-1|app|[.] spread",
		"     3.00%|worker-2|app|[.] spread",
		"     3.00%|worker-3|app|[.] spread",
		"     2.50%|java|[JIT] tid 42|[.] 0x00007f00deadbeef",
		"     1.00%|main|libstdc++.so.6|[.] std::vector<int, std::allocator<int> >::push_back(int const&)",
		"",
	}, "\n")

	t.Run("top 2 keeps the spread symbol", func(t *testing.T) {
		symlist, unresolved := runSelection(t, report, "2")
		// Ranking by single row would pick solo_hot and solo_warm; spread sums to 9%.
		want := "app\tspread\napp\tsolo_hot\n"
		if symlist != want {
			t.Errorf("symlist = %q, want %q", symlist, want)
		}
		// The JIT row is unannotatable: recorded for coverage, not selected.
		if want := "2.50\t[JIT] tid 42\t0x00007f00deadbeef\n"; unresolved != want {
			t.Errorf("unresolved = %q, want %q", unresolved, want)
		}
	})

	t.Run("all symbols, names with spaces intact", func(t *testing.T) {
		symlist, _ := runSelection(t, report, "10")
		want := "app\tspread\napp\tsolo_hot\napp\tsolo_warm\n" +
			"libstdc++.so.6\tstd::vector<int, std::allocator<int> >::push_back(int const&)\n"
		if symlist != want {
			t.Errorf("symlist = %q, want %q", symlist, want)
		}
	})

	t.Run("equal sums keep report order", func(t *testing.T) {
		tied := "     2.00%|main|app|[.] first\n     2.00%|main|app|[.] second\n"
		symlist, _ := runSelection(t, tied, "2")
		if want := "app\tfirst\napp\tsecond\n"; symlist != want {
			t.Errorf("symlist = %q, want %q", symlist, want)
		}
	})
}

// TestHotCodeStrippedDisassembly runs the stripped-binary pass with perf, readelf and
// objdump stubbed, checking address matching, the frame-pointer walk, ambiguous basenames
// and the translation of objdump vaddrs to the file offsets perf reports.
func TestHotCodeStrippedDisassembly(t *testing.T) {
	for _, tool := range []string{"bash", "awk", "sort", "timeout"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s not available: %v", tool, err)
		}
	}
	rendered := GetParameterizedScriptByName(HotCodeAnnotateScriptName, map[string]string{
		"Duration": "1", "Frequency": "1", "PIDs": "", "TopSymbols": "1", "Jobs": "1",
		"IncludeKernel": "false", "JIT": "false", "Symfs": "",
	}).ScriptTemplate
	a := strings.Index(rendered, "# Pass 3 - stripped")
	b := strings.LastIndex(rendered, `rm -rf "$WORKDIR"`)
	if a < 0 || b < a {
		t.Fatalf("stripped pass not found in rendered script (start %d, end %d)", a, b)
	}

	// perf reports 0x1004 and 0x1010 in every case; base is where objdump places them.
	for _, tc := range []struct {
		name    string
		readelf string
		base    int
	}{
		{"pie", "  LOAD 0x001000 0x0000000000001000 0x0000000000001000 0x000020 0x000020 R E 0x1000\n", 0x1000},
		{"non-pie", "  LOAD 0x000000 0x0000000000400000 0x0000000000400000 0x0004f0 0x0004f0 R   0x1000\n" +
			"  LOAD 0x001000 0x0000000000401000 0x0000000000401000 0x000020 0x000020 R E 0x1000\n", 0x401000},
		{"no readelf output", "", 0x1000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			bin := filepath.Join(dir, "bin")
			if err := os.Mkdir(bin, 0o700); err != nil {
				t.Fatal(err)
			}
			app := filepath.Join(dir, "app")
			write := func(path, body string, mode os.FileMode) {
				t.Helper()
				if err := os.WriteFile(path, []byte(body), mode); err != nil {
					t.Fatal(err)
				}
			}
			write(app, "", 0o600)
			write(filepath.Join(dir, "report.txt"), strings.Join([]string{
				"     50.00%|app|app|[.] 0x0000000000001004",
				"     20.00%|app|app|[.] 0x0000000000001010",
				"     10.00%|app|dup.so|[.] 0x0000000000000100",
				"      5.00%|app|libc.so.6|[.] memcpy",
				"      1.00%|app|[unknown]|[.] 0x0000000000000042",
				"",
			}, "\n"), 0o600)
			// perf report -v: full paths. dup.so resolves to two paths, so it must be skipped.
			write(filepath.Join(bin, "perf"), "#!/bin/sh\ncat <<'X'\n"+
				"    70.00%|"+app+"\n    5.00%|/a/dup.so\n    5.00%|/b/dup.so\nX\n", 0o700) // #nosec G306
			write(filepath.Join(bin, "readelf"), "#!/bin/sh\ncat <<'X'\n"+tc.readelf+"X\n", 0o700) // #nosec G306
			insn := func(off int, text string) string { return fmt.Sprintf("  %6x:\t%s\n", tc.base+off, text) }
			write(filepath.Join(bin, "objdump"), "#!/bin/sh\ncat <<'X'\n"+
				fmt.Sprintf("%016x <.text>:\n", tc.base)+
				insn(0x0, "push   %rbp")+
				insn(0x1, "mov    %rsp,%rbp")+
				insn(0x4, "mov    %rbx,-0x8(%rbp)")+
				insn(0x8, "pop    %rbp")+
				insn(0x9, "ret")+
				insn(0x10, "mov    %fs:0x28,%rax")+
				"X\n", 0o700) // #nosec G306

			script := "export PATH=\"$1/bin:$PATH\"\nWORKDIR=\"$1\"\nREPORT_OUT=\"$1/report.txt\"\n" +
				"PERF_CMD=perf\nPERF_DATA=x\nSYMFS_ARG=\"\"\nsymfs=\"\"\njobs=2\n" + rendered[a:b]
			out, err := exec.Command("bash", "-c", script, "stripped", dir).CombinedOutput() // #nosec G204
			if err != nil {
				t.Fatalf("stripped pass failed: %v\n%s", err, out)
			}
			want := "########## stripped_0 ##########\ndso=app\n" +
				"1004\t1\tmov    %rbx,-0x8(%rbp)\n" +
				"1010\t0\tmov    %fs:0x28,%rax\n"
			if string(out) != want {
				t.Errorf("output =\n%q\nwant\n%q", out, want)
			}
		})
	}
}

// TestHotCodeObjdumpProbe runs the objdump check with and without objdump on PATH. perf
// annotate fails silently without it, so the section is the only evidence left.
func TestHotCodeObjdumpProbe(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skipf("bash not available: %v", err)
	}
	rendered := GetParameterizedScriptByName(HotCodeAnnotateScriptName, map[string]string{
		"Duration": "1", "Frequency": "1", "PIDs": "", "TopSymbols": "1", "Jobs": "1",
		"IncludeKernel": "false", "JIT": "false", "Symfs": "",
	}).ScriptTemplate
	const start = `if ! command -v objdump`
	a := strings.Index(rendered, start)
	b := strings.Index(rendered[a+1:], "\nfi\n")
	if a < 0 || b < 0 {
		t.Fatal("objdump probe not found in rendered script")
	}
	probe := rendered[a : a+1+b+len("\nfi\n")]

	for _, tc := range []struct {
		name        string
		withObjdump bool
	}{{"objdump missing", false}, {"objdump present", true}} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if tc.withObjdump {
				if err := os.WriteFile(filepath.Join(dir, "objdump"), []byte("#!/bin/sh\n"), 0o700); err != nil { // #nosec G306
					t.Fatal(err)
				}
			}
			cmd := exec.Command(bash, "-c", probe) // #nosec G204
			cmd.Env = []string{"PATH=" + dir}
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("probe failed: %v\n%s", err, out)
			}
			if got := strings.Contains(string(out), "########## objdump_missing ##########"); got == tc.withObjdump {
				t.Errorf("section emitted = %v, want %v; output %q", got, !tc.withObjdump, out)
			}
		})
	}
}
