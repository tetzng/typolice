.PHONY: docs check fmt check-fmt lint lint-actions verify vet build test test-race smoke security licenses fuzz bench bench-smoke

check: check-fmt verify vet lint build test test-race smoke docs security licenses fuzz bench-smoke

fmt:
	gofmt -w .

check-fmt:
	@files=$$(gofmt -l .) && \
	if [ -n "$$files" ]; then \
		printf 'Run make fmt to format:\n%s\n' "$$files" >&2; \
		exit 1; \
	fi

lint: lint-actions
	golangci-lint config verify
	golangci-lint run ./...

lint-actions:
	arbitre --strict-exit

verify:
	go mod tidy -diff
	go mod verify

vet:
	go vet ./...

build:
	go build ./...

test:
	go test -cover ./...

test-race:
	go test -race ./...

smoke:
	@output=$$(go run ./cmd/typolice --text 'AWS S3') && \
	printf '%s\n' "$$output" | grep -Fx 'Typo: AWS S3, Preferred: Amazon S3'

docs:
	python3 scripts/check-docs.py
	python3 -B scripts/test-release.py ArchiveDocumentsTest

security:
	govulncheck ./...

licenses:
	@notices=$$(sh scripts/license-notices.sh) && \
	printf '%s\n' "$$notices" | diff -u THIRD_PARTY_NOTICES.txt -

fuzz:
	go test -run='^$$' -fuzz='^FuzzLiteralFindings$$' -fuzztime=3s -parallel=2 .
	go test -run='^$$' -fuzz='^FuzzMathSpans$$' -fuzztime=3s -parallel=2 .
	go test -run='^$$' -fuzz='^FuzzProseDocument$$' -fuzztime=3s -parallel=2 .
	go test -run='^$$' -fuzz='^FuzzScan$$' -fuzztime=3s -parallel=2 ./internal/prose

bench:
	go test -run='^$$' -bench=. -benchmem ./...

bench-smoke:
	go test -run='^$$' -bench=. -benchmem -benchtime=1x ./...
