.PHONY: ci-setup lint test

ci-setup:
	npm ci --no-audit --no-fund

lint:
	npm run lint
	npx tsc -b

test:
	npm test
