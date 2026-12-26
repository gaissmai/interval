# Tools for the pictures of the guide

The pictures of the treaps and of the algorithms in the guide, `docs/`,
are generated from the code of interval, so they can be renewed when the
code changes. All tools are written in Go and need nothing beyond the
standard library.

- `guide_test.go`, in the top directory with the other tests, builds the
  example treap with the real `insert`, and records traces of the
  algorithms with copies that take a snapshot at every step. Every test
  checks that its copy gives the same result as the real algorithm. The
  steps in between are not compared: after a change in `split`, `join`,
  `lookup` or `build` compare the copy with it, and run the generator.
  The checks run with every `go test`. For `genguide` the tests also write
  the treaps and traces as JSON.
  It is the one part outside `docs/`: as `package interval` it needs the
  unexported parts of the package, and Go shows them only to files in the
  same directory.
- `genguide` renders the pictures from the JSON into `docs/images`, and
  writes the generated parts of the pages: the code of the functions,
  read from the Go files, and the step by step sections. The generated
  parts are between `<!-- BEGIN generated: NAME -->` and
  `<!-- END generated: NAME -->`; everything else in the pages is written
  by hand.
- `steps/FN.md` holds the texts of the steps of the function FN, one block
  per step, separated by lines with `%%`; the first line of a block is the
  heading. `genguide` stops if the number of blocks doesn't match the
  number of steps in the trace. Links to other chapters are written with
  `.md`, as in the pages: `[chapter 4](Treaps.md)`.

`docs/javascripts/steps.js` makes one figure of the steps in the browser,
with the buttons Back and Next. It needs nothing but the page: without
JavaScript the steps are a list.

The files of `genguide` (`doc.go` describes in detail how they work
together, also readable with `go doc -all ./tools/genguide` in `docs/`):

- `main.go`: the order of work, the generated parts of the pages, the
  file helpers.
- `stepper.go`: an algorithm drawn from a trace, one picture per step.
- `svg.go`: the style and small drawing helpers.
- `chapters.go`: the static pictures of chapters 1 to 5 and 9.

To generate all of it anew, in the top directory of interval:

```sh
go generate
git diff docs
```

If `git diff` shows nothing, the guide fits the code. This is needed after
a change in a function that the guide shows, also in its comments, in the
texts of the steps, in `guide_test.go` or in `genguide`.

Everything for the guide lives in `docs/`, the generator included.
`docs/go.mod` keeps it out of the module zip of interval. `exclude_docs` in `zensical.toml` keeps `docs/tools/`
off the published site.

In the chapters about the order of the tree (3, 4, 6 and 8, with
`steps/split.md`, `steps/join.md` and `steps/build.md`) an interval is
written with its lower bound bold, as the pictures show it:

```html
<code>[<b>45</b>, 95]</code>
```

Markdown doesn't render bold inside backticks, hence the HTML. Where
both bounds count, in chapters 1, 2, 5, 7 and 9, an interval stays
`` `[45, 95]` ``.

A code line that a step highlights is found by a unique substring. If it
can't be found any more, or matches twice, `genguide` stops with the
pattern that failed.
