# Registry manifest verified in Task validation 41.
FROM docker.io/library/golang:1.27.5@sha256:69a66737734b5ce5a8fd0d5f4a6f2cfa052d4c5771d9617947b0603680551deb AS build
WORKDIR /src
COPY go.mod ./
COPY . .
RUN go vet ./... && go test ./...
RUN CGO_ENABLED=0 go build -trimpath -o /out/gorobot ./cmd/gorobot
FROM scratch
COPY LICENSE /LICENSE
COPY --from=build /out/gorobot /gorobot
USER 65532:65532
ENTRYPOINT ["/gorobot"]
CMD ["--version"]
