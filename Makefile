.PHONY: all build run test vet clean

# go-sdl2's sdl and mix packages both link SDL2; newer macOS linkers warn
# about the duplicate library. The warning is harmless, silence it.
ifeq ($(shell uname),Darwin)
LDFLAGS := -ldflags=-extldflags=-Wl,-no_warn_duplicate_libraries
endif

all: vet test build

build:
	go build $(LDFLAGS) -o goom .

run:
	go run $(LDFLAGS) . $(ARGS)

test:
	go test $(LDFLAGS) ./...

vet:
	go vet ./...

clean:
	rm -f goom
