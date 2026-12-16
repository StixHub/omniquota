FROM golang:1.27.5 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY internal/ internal/
COPY examples/quickstart/main.go examples/quickstart/
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-X main.address=0.0.0.0:28417" -o /demo ./examples/quickstart

FROM scratch
COPY --from=build /demo /demo
COPY examples/demo.yaml /examples/demo.yaml
COPY LICENSE docs/licenses/ /licenses/
USER 65532:65532
ENTRYPOINT ["/demo"]
