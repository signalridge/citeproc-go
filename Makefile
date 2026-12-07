.PHONY: check fmt-check locales-check vet staticcheck lint test test-race test-csl bench fetch-test-suite clean

CGO_ENABLED ?= 0
TEST_SUITE_DIR ?= .cache/test-suite
CSL_TEST_SUITE_REPO ?= https://github.com/citation-style-language/test-suite.git
CSL_TEST_SUITE_COMMIT ?= 6eefc5b07c6969ab8999e48542acbcc131cba864

fmt-check:
	@unformatted="$$(gofmt -l .)"; \
	if [ -n "$$unformatted" ]; then \
		echo "Unformatted Go files:"; \
		echo "$$unformatted"; \
		exit 1; \
	fi

locales-check:
	go run ./internal/genlocales -dir locales -check

vet:
	CGO_ENABLED=$(CGO_ENABLED) go vet ./...

staticcheck:
	@if command -v staticcheck >/dev/null 2>&1; then \
		staticcheck ./...; \
	else \
		go run honnef.co/go/tools/cmd/staticcheck@latest ./...; \
	fi

lint: fmt-check locales-check vet staticcheck

check: fmt-check locales-check vet test

test:
	CGO_ENABLED=$(CGO_ENABLED) go test ./...

test-race:
	go test -race ./...

fetch-test-suite:
	@if [ ! -d "$(TEST_SUITE_DIR)/processor-tests/humans" ] || [ "$$(git -C "$(TEST_SUITE_DIR)" rev-parse HEAD 2>/dev/null)" != "$(CSL_TEST_SUITE_COMMIT)" ]; then \
		rm -rf "$(TEST_SUITE_DIR)"; \
		mkdir -p "$(TEST_SUITE_DIR)"; \
		git -C "$(TEST_SUITE_DIR)" init -q; \
		git -C "$(TEST_SUITE_DIR)" remote add origin "$(CSL_TEST_SUITE_REPO)"; \
		git -C "$(TEST_SUITE_DIR)" fetch --depth 1 origin "$(CSL_TEST_SUITE_COMMIT)"; \
		git -C "$(TEST_SUITE_DIR)" checkout -q --detach FETCH_HEAD; \
	fi

test-csl: fetch-test-suite
	CGO_ENABLED=$(CGO_ENABLED) CSL_TEST_SUITE_DIR="$(CURDIR)/$(TEST_SUITE_DIR)" go test -v -run TestOfficialCSLTestSuite .

bench:
	CGO_ENABLED=$(CGO_ENABLED) go test -bench=. -benchmem -run='^$$' ./...

clean:
	rm -rf .cache coverage.txt *.test *.out
