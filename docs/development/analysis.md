# Static analysis and vulnerability checks

`task lint` runs Go vet and Staticcheck. `task security` runs govulncheck against the Go module and standard library. Both commands are mandatory in the Task OS matrix. CI installs Staticcheck v0.6.1 and govulncheck v1.1.4 as provisional exact version pins; compatibility with Go 1.27.5 and current stable versions must be verified before acceptance. Vulnerability database availability is required; failures are not suppressed. Secret scanning, workflow analysis, SBOM and dependency licence enforcement are separate outstanding gates.
