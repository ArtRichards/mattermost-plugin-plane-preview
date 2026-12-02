ID := $(shell python3 -c 'import json; print(json.load(open("plugin.json"))["id"])')
VERSION := $(shell python3 -c 'import json; print(json.load(open("plugin.json"))["version"])')
PKG := dist/$(ID)

.PHONY: test dist
test:
	go test -race ./...

dist:
	mkdir -p $(PKG)/server
	cp plugin.json LICENSE $(PKG)/
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o $(PKG)/server/plugin-linux-amd64 ./server
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o $(PKG)/server/plugin-linux-arm64 ./server
	tar -czf dist/$(ID)-$(VERSION).tar.gz -C dist $(ID)/plugin.json $(ID)/LICENSE $(ID)/server/plugin-linux-amd64 $(ID)/server/plugin-linux-arm64
