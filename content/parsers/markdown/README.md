Not CommonMark compliant. Not even really a Markdown format. Reuses a lot of the ideas but with stricter rules for easier parsing

# Reasoning

One and only one way to express something. CommonMark allows for a wide variety of syntax which lead to both parsing pains and annoyance writing it.

# Block-level elements

All block has one and one marker only. Lazy continuation is disallowed.

Each block MUST be separated by a blank line. It is otherwise associated with the previous block.

## Container blocks

- Block quotes `>`
- Unordered lists `-`: Each item is declared by a newline followed by a matching indented `-`
- Ordered lists `1.`: Each item is declared by a newline followed by a matching indented and incremented `n.`

## Leaf blocks

- Separators (thematic breaks) `---`
- ATX headings `#`
- Fenced code blocks ` ``` `
- Paragraphs

# Inline elements

- Code spans ``code``
- Italic emphasis `*italic*`
- Strong emphasis `**strong**`
- Links `[text](url)`
- Images `![alt](src)`
- Raw text

# Divergences

For the needs of this project, I do not care about disallowing those features. Meaning the parser will happily continue parsing. If you need to import content from an external system (either one that is supported by `kit` or not), either use the `html` one with a tuned allowlist or write one targetting the content model.

- HTML blocks
- Setext headings
- Entities
- Indented code blocks
- Autolinks
- Hard line breaks
