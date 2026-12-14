# Native parser

M2 starts with a pure Go lexer for space-separated Robot Framework source. It retains row numbers and one-based byte columns, handles UTF-8 BOM, CRLF, tabs and runs of spaces, and preserves escaped characters for later interpretation. Pipe syntax is explicitly rejected. Blank rows, comments, continuation lines, localisation, Markdown, exact whitespace semantics and AST construction require further implementation and differential tests against RF 7.5.1. This lexer is not a compatibility-certified parser.
