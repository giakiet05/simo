.PHONY: run lint test eval

# Runs the API with the variables of .env.
run:
	set -a; . ./.env; set +a; go run ./cmd/server

lint:
	@unformatted=$$(gofmt -l .); if [ -n "$$unformatted" ]; then echo "run gofmt on:" $$unformatted; exit 1; fi
	go vet ./...

# Needs Docker for a throwaway PostgreSQL. This also checks that nothing imports the ai module.
test:
	./scripts/test.sh ./...

# Runs the manual live-model eval suite. Skips cleanly if AI_API_KEY or AI_MODEL is unset.
eval:
	@if [ -z "$$AI_API_KEY" ] || [ -z "$$AI_MODEL" ]; then \
		echo "Skipping eval: set AI_API_KEY and AI_MODEL in the environment to run."; \
	else \
		./scripts/test.sh -tags=eval -v -run TestEval ./internal/app; \
	fi
