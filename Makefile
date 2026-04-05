APP=groblin

build:
	@go build -o bin/$(APP).exe cmd/$(APP)/main.go

dev:
	@go run cmd/$(APP)/main.go $(ARGS)

run:
	@./bin/$(APP)

clean:
	@go clean -cache -modcache

benchmark:
	@cd cmd/$(APP) && go test -bench=. -benchmem -benchtime=10s ./...