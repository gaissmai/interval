# Language

- ALWAYS respond in English, regardless of the language used in questions or comments.

# AI Assistant Rules

When generating or modifying code:

- Do not use emojis or typographic quotes
- NEVER use Unicode characters, ALWAYS use plain ASCII. Exception: generated
  files, see "Generated code" below; they may contain Unicode characters.
- Do not flag issues in PR reviews that are already covered by linters.
- Only comment on logic, correctness, architecture, security, and issues that linters would not catch.
- Whenever you conduct a PR review, ALWAYS post a message at the end, even if you didn't find anything.

# Module Overview Files
When reviewing any PR in this repository, ALWAYS consult the following files for context:
- `README.md` - public API and usage documentation
- `doc.go` - package overview: items, domains, queries, updates
- `tree.go` - Tree: persistence, copies, complexity, the update methods
- `write.go` - the writer and the treap algorithms

These files describe the module's architecture and design intent.
