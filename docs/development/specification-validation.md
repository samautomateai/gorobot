# Specification validation

Run `task spec:validate` with OpenSpec installed. CI installs the provisionally pinned @fission-ai/openspec version 1.1.1 and runs strict validation of all specifications. Installation, CLI compatibility and the existing specification must pass before acceptance. The pin is not yet verified as current or accompanied by a dependency lock. This checks specification structure, not implementation conformance; differential tests remain mandatory.
