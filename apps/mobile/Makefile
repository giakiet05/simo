.PHONY: lint test apk

lint:
	flutter analyze

test:
	flutter test

# Release build. It is signed with android/key.properties when that file exists.
apk:
	@test -n "$(API_URL)" || { echo "set API_URL, for example API_URL=https://simo.example.com"; exit 1; }
	flutter build apk --release --split-per-abi \
		--dart-define=API_URL=$(API_URL) --dart-define=GOOGLE_SERVER_CLIENT_ID=$(GOOGLE_SERVER_CLIENT_ID)
