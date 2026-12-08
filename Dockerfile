FROM golang:latest AS builder

WORKDIR /go/src/fancyindex
COPY . /go/src/fancyindex

RUN CGO_ENABLED=0 go build -trimpath -ldflags "-w -s" -o fancyindex ./cmd

FROM alpine:latest
COPY --from=builder --chmod=0755 /go/src/fancyindex/fancyindex /usr/local/bin/fancyindex

EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/fancyindex"]
CMD ["--config", "/etc/fancyindex.yaml"]
