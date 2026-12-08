.PHONY: build docker frontend

build:
	@echo "Building fancyindex"
	@go build -trimpath -ldflags "-w -s" -o bin/fancyindex ./cmd

docker:
	@echo "Building Docker image"
	@docker build -t fancyindex:latest .

frontend:
	@npm ci --prefix frontend
	@npm run build --prefix frontend
