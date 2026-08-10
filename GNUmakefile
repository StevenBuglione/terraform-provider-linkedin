default: build

BINARY=terraform-provider-linkedin
HOSTNAME=registry.terraform.io
NAMESPACE=StevenBuglione
NAME=linkedin
VERSION=0.1.0
OS_ARCH=$(shell go env GOOS)_$(shell go env GOARCH)

build:
	go build -o $(BINARY)

install: build
	mkdir -p ~/.terraform.d/plugins/$(HOSTNAME)/$(NAMESPACE)/$(NAME)/$(VERSION)/$(OS_ARCH)
	cp $(BINARY) ~/.terraform.d/plugins/$(HOSTNAME)/$(NAMESPACE)/$(NAME)/$(VERSION)/$(OS_ARCH)/

test:
	go test ./... -race -v $(TESTARGS) -timeout 120s

testacc:
	TF_ACC=1 go test ./... -v $(TESTARGS) -timeout 120m

fmt:
	gofmt -s -w .
	terraform fmt -recursive examples

fmt-check:
	@test -z "$$(gofmt -l .)" || (echo "Go files need formatting:"; gofmt -l .; exit 1)
	terraform fmt -check -recursive examples

tidy:
	go mod tidy

tidy-check:
	cp go.mod go.mod.before
	cp go.sum go.sum.before
	go mod tidy
	diff -u go.mod.before go.mod
	diff -u go.sum.before go.sum
	rm go.mod.before go.sum.before

vet:
	go vet ./...

vulncheck:
	go run golang.org/x/vuln/cmd/govulncheck@v1.6.0 ./...

docs:
	go generate ./...

docs-validate:
	go run github.com/hashicorp/terraform-plugin-docs/cmd/tfplugindocs@v0.25.0 validate --provider-name linkedin

docs-check: docs docs-validate
	@git diff --compact-summary --exit-code -- docs || (echo "Documentation is out of date. Run make docs and commit docs/."; exit 1)
	@test -z "$$(git ls-files --others --exclude-standard -- docs)" || (echo "Generated docs are untracked."; git ls-files --others --exclude-standard -- docs; exit 1)

verify: fmt-check tidy-check docs-check vet vulncheck test build

release-preflight:
	@test "$(VERSION)" != "0.1.0" || (echo "Pass a release tag: make release-preflight VERSION=v0.1.0"; exit 1)
	@echo "$(VERSION)" | grep -Eq '^v[0-9]+\.[0-9]+\.[0-9]+([.-][0-9A-Za-z.-]+)?$$' || (echo "VERSION must be a semantic version tag beginning with v"; exit 1)
	@test -z "$$(git status --porcelain)" || (echo "release-preflight requires a clean worktree"; exit 1)
	$(MAKE) verify

clean:
	rm -f $(BINARY) $(BINARY).exe

.PHONY: build install test testacc fmt fmt-check tidy tidy-check vet vulncheck docs docs-validate docs-check verify release-preflight clean
