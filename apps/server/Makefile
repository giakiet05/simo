.PHONY: run lint test

# Runs the API with the variables of .env.
run:
	set -a; . ./.env; set +a; go run ./cmd/server

lint:
	@unformatted=$$(gofmt -l .); if [ -n "$$unformatted" ]; then echo "run gofmt on:" $$unformatted; exit 1; fi
	go vet ./...

# Needs Docker for a throwaway PostgreSQL. This also checks that nothing imports the ai module.
test:
	./scripts/test.sh ./...
