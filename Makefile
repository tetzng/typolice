.PHONY: check fmt check-fmt lint lint-actions verify vet build test test-race smoke security licenses

check: check-fmt verify vet lint build test test-race smoke security licenses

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

security:
	govulncheck ./...

licenses:
	@notices=$$(sh scripts/license-notices.sh) && \
	printf '%s\n' "$$notices" | diff -u THIRD_PARTY_NOTICES.txt -
