#!/usr/bin/env bash
# Run from the rikki root with Go, Make and ast-grep installed.
set -euo pipefail
workspace=$(mktemp -d)
trap 'find "$workspace" -depth -delete' EXIT
go build -o "$workspace/rikki" ./cmd/rikki
cd "$workspace"
./rikki new demo --module example.com/demo --db sqlite
cd demo
../rikki add users
../rikki check
make check-layers

expect_failure() {
    if make "$1" > "$workspace/result" 2>&1; then
        echo "expected $1 to reject $2" >&2
        exit 1
    fi
    grep -Fq "$2" "$workspace/result" || { cat "$workspace/result" >&2; exit 1; }
}

feature=internal/features/users
for layer in handler core infra; do
    cp "$feature/$layer.go" "$workspace/$layer.go"
done
echo 'func arbitraryStorageHelper() {}' >> "$feature/infra.go"
echo 'var _ = arbitraryStorageHelper' >> "$feature/handler.go"
echo 'var _ = repository{}' >> "$feature/core.go"
echo 'var _ = Handle' >> "$feature/infra.go"
expect_failure check-types 'handler -> infra: arbitraryStorageHelper'
grep -Fq 'core -> infra: repository' "$workspace/result"
grep -Fq 'infra -> handler: Handle' "$workspace/result"
cp "$workspace"/*.go "$feature/"

echo 'var _ = NewRepository(nil)' >> "$feature/handler.go"
expect_failure check-layers 'handler -> infra: NewRepository'
printf 'from: handler\nallow: [core, infra]\n' > rules/architecture/handler.rule.yml
make check-types
cp "$workspace/handler.go" "$feature/"
sed -n '/^```go$/,/^```$/p' rules/README.md | sed '1d;$d' > rules/architecture/custom_test.go
echo 'var _ = Execute' >> "$feature/handler.go"
expect_failure check-types '注入した UseCase'
mkdir handler
printf 'package handler\nimport (\n r "example.com/repository"\n)\n' > handler/example.go
expect_failure check-ast 'no-repo-in-handler'
