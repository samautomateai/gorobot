# Native parser

The pure Go lexer retains row numbers and one-based byte columns, handles UTF-8 BOM, CRLF, tabs and runs of spaces. Initial pipe syntax is supported. Parse produces a structural document with sections, statements and original rows; it groups continuation rows and skips standalone comments outside comment sections. It does not yet construct semantic test/keyword bodies, resolve inline comments, localise headers, parse Markdown or certify exact RF 7.5.1 behaviour. Differential tests are required before certification.
