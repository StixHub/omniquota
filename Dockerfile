FROM golang:1.27.5 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/omniquota/ cmd/omniquota/
COPY internal/ internal/
RUN CGO_ENABLED=0 go build -trimpath -o /omniquota ./cmd/omniquota

FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /omniquota /omniquota
COPY LICENSE docs/licenses/ /licenses/
USER 65532:65532
EXPOSE 28417
ENTRYPOINT ["/omniquota"]
CMD ["-config", "/config.yaml"]
