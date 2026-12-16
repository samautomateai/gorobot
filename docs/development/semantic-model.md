# Semantic model

`gorobot parse FILE` emits JSON declarations from the native structural parser. Settings and variables retain their names and raw arguments. Tests, tasks and user keywords group body rows; instructions distinguish calls, assignments, bracketed settings and control markers. No keyword resolution, expression evaluation, control-flow nesting, template semantics or validation of individual settings is performed. Source line numbers are retained. The command is experimental and does not certify Robot Framework compatibility.
