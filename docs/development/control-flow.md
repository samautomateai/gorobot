# Control-flow tree

The semantic model retains flat body instructions and adds a nested tree. IF, FOR, WHILE, TRY and GROUP open blocks; ELSE IF, ELSE, EXCEPT and FINALLY create branches; END closes blocks. Diagnostics reject unmatched blocks, invalid branch ordering and loop control outside loops. This is structural parsing only: inline IF, argument grammar, RETURN context, exception matching, loop semantics and RF differential certification remain outstanding. Existing parse output now includes a tree field.
