# Development image; release digest pinning remains an acceptance requirement.
FROM golang:1.27.5 AS build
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
