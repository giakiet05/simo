.PHONY: help up down logs lint test apk

COMPOSE = docker compose -f deploy/compose.yaml -f deploy/compose.build.yaml -f deploy/compose.local.yaml

help:
	@echo "make up     build and start everything, web at http://localhost:3100"
	@echo "make down   stop it, the data stays"
	@echo "make logs   follow the logs"
	@echo "make lint   check every app"
	@echo "make test   test every app, needs Docker"
	@echo "make apk    build the Android app: API_URL=https://... [GOOGLE_SERVER_CLIENT_ID=...]"

deploy/.env:
	cp deploy/.env.example deploy/.env

up: deploy/.env
	$(COMPOSE) up --build --detach --wait

down:
	$(COMPOSE) down

logs:
	$(COMPOSE) logs --follow

lint:
	$(MAKE) -C apps/server lint
	$(MAKE) -C apps/web lint
	$(MAKE) -C apps/mobile lint

test:
	$(MAKE) -C apps/server test
	$(MAKE) -C apps/web test
	$(MAKE) -C apps/mobile test

apk:
	$(MAKE) -C apps/mobile apk
