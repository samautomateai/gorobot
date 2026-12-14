# Docker base image provenance

`task docker:resolve` queries the Docker registry through Buildx for the manifest of docker.io/library/golang:1.27.5. The Docker CI job records the output, checks that a SHA-256 digest is present, and uploads the manifest evidence. This is a resolution step only: the Dockerfile remains tag-based until the returned digest is reviewed and committed. A subsequent build must verify the pinned image. Do not substitute a guessed digest. Registry digest identity is not a signature or vulnerability attestation.
