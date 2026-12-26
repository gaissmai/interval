package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// The directories, seen from docs/, where genguide runs: src is the interval
// repository, docs the guide, images its pictures and steps the texts of the
// steps.
const (
	src    = ".."
	docs   = "."
	images = "images"
	steps  = "tools/steps"
)

// data is the temporary directory with the JSON files, set by export.
var data string //nolint:gochecknoglobals // set once in export

// main exports the JSON files and runs all generators. Each call names the
// function of interval, the Go file it lives in, and the page that shows it.
// The generators are independent of each other; the order only groups them by
// page.
func main() {
	export()

	// chapter 6: split and join step by step, the functions built on them
	algorithm("split", "write.go", "Split-and-Join.md")
	algorithm("join", "write.go", "Split-and-Join.md")
	for _, fn := range []string{"insert", "remove", "union"} {
		codeBlock(fn, "write.go", "Split-and-Join.md")
	}

	// chapter 5
	codeBlock("recalc", "node.go", "Augmentation.md")

	// chapter 8
	algorithm("build", "write.go", "Building-in-Linear-Time.md")
	codeBlock("New", "tree.go", "Building-in-Linear-Time.md")

	// chapter 9
	codeBlock("writable", "write.go", "Persistence-and-Transactions.md")

	// chapter 10: the output of dump, exported as one JSON string
	var dump string
	readJSON(filepath.Join(data, "dump.json"), &dump)
	replaceBlock("Testing-a-Treap.md", "dump output", "```text\n"+strings.TrimRight(dump, " \t\n\r")+"\n```")

	// chapter 7
	algorithm("lookup", "query.go", "Queries-Step-by-Step.md")
	for _, fn := range []string{"lookupOuter", "overlaps", "supersets"} {
		codeBlock(fn, "query.go", "Queries-Step-by-Step.md")
	}

	// the static pictures, drawn from the example treap and the persistent insert
	chapters1to4(filepath.Join(data, "example.json"))
	chapter5(filepath.Join(data, "example.json"))
	chapter9(filepath.Join(data, "persist.json"))

	if err := os.RemoveAll(data); err != nil {
		fatal(err)
	}
}

// export runs the tests in guide_test.go, which write the example treaps
// and the traces of the algorithms as JSON into a new temporary directory,
// data.
func export() {
	dir, err := os.MkdirTemp("", "genguide")
	if err != nil {
		fatal(err)
	}
	// absolute, as the tests run in another directory
	if data, err = filepath.Abs(dir); err != nil {
		fatal(err)
	}
	// -count=1: a cached test writes no files
	cmd := exec.Command("go", "test", "-count=1", "-run", "TestGuide", ".")
	cmd.Dir = src
	cmd.Env = append(os.Environ(), "GUIDE_OUT="+data)
	if out, err := cmd.CombinedOutput(); err != nil {
		fatal(string(out), err)
	}
}

// readFile returns the content of a file; it stops the program on error.
func readFile(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		fatal(err)
	}
	return string(b)
}

// replaceBlock replaces the generated part NAME of a guide page with
// content. Everything outside the markers stays as it is; the part
// always ends with exactly one newline before the END marker.
func replaceBlock(page, name, content string) {
	path := filepath.Join(docs, page)
	text := readFile(path)
	begin, end := "<!-- BEGIN generated: "+name+" -->", "<!-- END generated: "+name+" -->"
	a, b := strings.Index(text, begin), strings.Index(text, end)
	if a < 0 || b < 0 {
		fatal(page + ": markers for " + name + " not found")
	}
	text = text[:a+len(begin)] + "\n" + strings.TrimRight(content, " \t\n\r") + "\n" + text[b:]
	save(path, text)
}

// algorithm generates everything for one traced function fn of gofile:
//
//   - images/FN-step-NN.svg, one picture per frame;
//   - the part "FN steps" of page: the code for the code panel, and per
//     step a heading, the picture, the code excerpt that runs in this step,
//     and the text from steps/FN.md. docs/javascripts/steps.js makes one
//     figure of them, data-lines are the lines to highlight in the panel;
//   - the part "FN code" of page: the full source with its doc comment.
//
// The number of text blocks in steps/FN.md must match the number of
// frames, so a changed trace can't silently mismatch the texts.
func algorithm(fn, gofile, page string) {
	t := loadTrace(filepath.Join(data, fn+".json"))
	full := funcSource(filepath.Join(src, gofile), fn)
	code := panelCode(full)

	texts := strings.Split(readFile(filepath.Join(steps, fn+".md")), "\n%%\n")
	if len(texts) != len(t.Frames) {
		fatal(fmt.Sprintf("%s: %d steps in the trace, %d texts in docs/tools/steps/%s.md", fn, len(t.Frames), len(texts), fn))
	}

	md := []string{
		"<div class=\"steps\" markdown>\n",
		"<div class=\"panel\" markdown>\n",
		"```go\n" + strings.Join(code, "\n") + "\n```\n",
		"</div>\n",
	}
	for i, f := range t.Frames {
		name := fmt.Sprintf("%s-step-%02d.svg", fn, i+1)
		save(filepath.Join(images, name), stepPicture(t, i))
		// the first line of a block is the heading, the rest the text
		head, body, _ := strings.Cut(strings.TrimSpace(texts[i]), "\n")
		first, last := findLines(code, f.Lines[0])
		md = append(md, fmt.Sprintf("<div data-lines=\"%d-%d\" markdown>\n", first+1, last+1))
		md = append(md, fmt.Sprintf("### Step %d: %s\n", i+1, strings.TrimSpace(head)))
		md = append(md, fmt.Sprintf("![%s](images/%s)\n", f.Caption, name))
		if excerpt := stepCode(code, f); excerpt != "" {
			md = append(md, "```go\n"+excerpt+"\n```\n")
		}
		md = append(md, strings.TrimSpace(body)+"\n", "</div>\n")
	}
	md = append(md, "</div>")
	replaceBlock(page, fn+" steps", strings.Join(md, "\n"))
	replaceBlock(page, fn+" code", "```go\n"+strings.Join(full, "\n")+"\n```")
}

// codeBlock fills the part "FN code" of page with the full source of
// function fn from gofile, for functions shown without a trace.
func codeBlock(fn, gofile, page string) {
	full := funcSource(filepath.Join(src, gofile), fn)
	replaceBlock(page, fn+" code", "```go\n"+strings.Join(full, "\n")+"\n```")
}

// ---- file helpers ----
//
// genguide is a generator run by hand: any error stops it at once with a
// message, there is nothing to recover.

// save writes content to path.
func save(path, content string) {
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil { //nolint:gosec // the guide is public
		fatal(err)
	}
}

// fatal prints v to stderr, removes the JSON files and exits with status 1.
func fatal(v ...any) {
	fmt.Fprintln(os.Stderr, v...)
	_ = os.RemoveAll(data) // nothing to do if data is not set yet
	os.Exit(1)
}

// readJSON decodes the JSON file at path into v.
func readJSON(path string, v any) {
	b, err := os.ReadFile(path)
	if err != nil {
		fatal(err)
	}
	if err := json.Unmarshal(b, v); err != nil {
		fatal(path, err)
	}
}
