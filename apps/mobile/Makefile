.PHONY: lint test apk aab

lint:
	flutter analyze

test:
	flutter test

# Direct (sideload) release APK with in-app updater. Signed with android/key.properties when present.
apk:
	@test -n "$(API_URL)" || { echo "set API_URL, for example API_URL=https://simo.example.com"; exit 1; }
	flutter build apk --release --flavor direct --split-per-abi \
		--dart-define=SELF_UPDATE=true \
		--dart-define=API_URL=$(API_URL) --dart-define=GOOGLE_SERVER_CLIENT_ID=$(GOOGLE_SERVER_CLIENT_ID)

# Clean Google Play bundle without REQUEST_INSTALL_PACKAGES or self-updater.
aab:
	@test -n "$(API_URL)" || { echo "set API_URL, for example API_URL=https://simo.example.com"; exit 1; }
	flutter build appbundle --release --flavor play \
		--dart-define=SELF_UPDATE=false \
		--dart-define=API_URL=$(API_URL) --dart-define=GOOGLE_SERVER_CLIENT_ID=$(GOOGLE_SERVER_CLIENT_ID)
