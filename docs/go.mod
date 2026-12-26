// This file keeps docs/ out of the module zip of github.com/gaissmai/interval:
// a directory with its own go.mod is not part of the module above it. It is
// also the module of the picture generator in docs/tools/genguide.
module github.com/gaissmai/interval/docs

go 1.24.0
