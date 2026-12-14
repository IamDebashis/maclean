.PHONY: build web dev test lint clean

build: web
	go build -trimpath -ldflags "-s -w" -o bin/maclean .

web: web/node_modules
	cd web && npm run build

web/node_modules: web/package.json web/package-lock.json
	cd web && npm ci
	touch web/node_modules

# Go API on :7878 and Vite with hot reload on :5173. Both stop with Ctrl+C.
dev: web/node_modules
	@echo "Open http://127.0.0.1:5173/#token=dev"
	@trap 'kill 0' EXIT INT TERM; \
	MACLEAN_TOKEN=dev go run . -port 7878 -no-open & \
	(cd web && npm run dev)

test: web/node_modules
	go test -race ./...
	cd web && npm test

lint: web/node_modules
	test -z "$$(gofmt -l .)"
	go vet ./...
	cd web && npm run lint && npx tsc -b

clean:
	rm -rf bin web/dist/assets web/dist/index.html web/dist/favicon.svg
