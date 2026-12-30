# Todo se ejecuta en Docker: no hace falta tener Go instalado.
IMAGE  := golang:1.25-bookworm
CACHE  := educarex-go-cache
WINRES := github.com/tc-hib/go-winres@v0.3.3
RUN    := docker run --rm -v $(CURDIR):/src -v $(CACHE):/go -e GOCACHE=/go/build -w /src $(IMAGE)
OWN    := chown $(shell id -u):$(shell id -g)

.PHONY: build test tidy clean
build: test
	$(RUN) sh -ec 'go run $(WINRES) make --arch amd64; \
	  GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -buildvcs=false -trimpath -ldflags "-H windowsgui -s -w" -o dist/educarex-wifi.exe .; \
	  $(OWN) -R dist rsrc_windows_amd64.syso'
	sha256sum dist/educarex-wifi.exe

test:
	$(RUN) sh -ec 'test -z "$$(gofmt -l .)"; go test ./assets ./internal/gtc ./internal/reason; \
	  GOOS=windows GOARCH=amd64 go vet -unsafeptr=false ./...'

tidy:
	$(RUN) sh -ec 'GOOS=windows go mod tidy; gofmt -w .; $(OWN) go.mod go.sum; find . -name "*.go" -exec $(OWN) {} +'

clean:
	rm -rf dist rsrc_windows_*.syso
