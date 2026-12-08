.PHONY: build docker
build:
	@echo "Building fancyindex"
	@go build -trimpath -ldflags "-w -s" -o bin/fancyindex cmd/main.go

docker:
	@echo "Building docker image"
	@docker build -t fancyindex:latest .