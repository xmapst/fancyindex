#docker build --network host --rm -t xmapst/fancyindex:latest -f Dockerfile .
FROM golang:latest as builder

WORKDIR /go/src/fancyindex
COPY . /go/src/fancyindex

RUN go mod tidy && CGO_ENABLED=0 go build -ldflags "-w -s" -o fancyindex cmd/main.go


FROM alpine:latest
COPY --from=builder --chmod=0777 /go/src/fancyindex/fancyindex /usr/local/bin/fancyindex
RUN apk add --no-cache ca-certificates mailcap

EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/fancyindex"]
