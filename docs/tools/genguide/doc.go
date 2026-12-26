// Command genguide generates the pictures of the interval guide in docs/
// and the generated parts of its pages.
//
// # Usage
//
// From docs/, which has its own go.mod:
//
//	go run ./tools/genguide JSONDIR REPODIR
//
// JSONDIR holds the JSON files written by guide_test.go, REPODIR is the
// interval repository, so .. from docs/. See docs/tools/README.md for the
// whole workflow.
//
// # Input and output
//
// genguide reads three kinds of input:
//
//   - the JSON files of guide_test.go: the example treap (example.json),
//     one trace per algorithm (split.json, join.json, lookup.json,
//     build.json), the old and new version of a persistent insert
//     (persist.json) and the output of dump (dump.json);
//   - the Go files of interval, for the source code of the functions;
//   - the texts of the steps in docs/tools/steps/FN.md.
//
// It writes the SVG pictures into docs/images, and the generated
// parts of the pages. A generated part lies between the lines
//
//	<!-- BEGIN generated: NAME -->
//	<!-- END generated: NAME -->
//
// and is replaced on every run; the rest of a page is written by hand
// and never touched.
//
// # How the files work together
//
//	main.go      the order of work: which picture and which generated
//	             part goes to which page (main, algorithm, codeBlock),
//	             and the file helpers
//	stepper.go   an algorithm drawn from its trace: the layout of the
//	             nodes per frame, the timeline of the animation, and the
//	             picture type that draws edges, nodes, call stack,
//	             results and legend, animated or for one frame
//	chapters.go  the static pictures of chapters 1 to 5 and 9, drawn
//	             from example.json and persist.json
//	svg.go       the shared base: the CSS style, number formatting,
//	             the SVG elements, a treap drawn by depth, number lines
//
// The flow for an algorithm, e.g. split:
//
//	split.json ──loadTrace──▶ trace ──animation───▶ images/split.svg
//	                            │    └─stepPicture─▶ images/split-step-NN.svg
//	write.go ──funcSource──▶ full source ──panelCode──▶ code panel lines
//	                            │                  └─stepCode─▶ excerpt per step
//	steps/split.md ─────────────┴──▶ "split steps" and "split code" parts
//
// # Animations
//
// A trace is a list of frames. Every frame holds the full state of the
// treap: the two child pointers, maxHi and color of every node, plus the
// current nodes, the call stack, the code lines that run and a caption.
// The layout turns every frame into node positions. The animation then
// uses SMIL: every attribute that changes over the frames gets an
// <animate> element whose keyTimes come from the timeline, so the
// browser moves the nodes smoothly from frame to frame. A step picture
// is the same drawing with the values of one frame and no animation.
//
// # Output stability
//
// The output must not change unless the input changes, so the diffs in
// the guide stay small. Therefore every map is iterated in a fixed order
// (the sort order of the nodes, or sorted keys), and numbers are always
// formatted the same way (see num, f0 and f1).
package main
