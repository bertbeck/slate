# Frontend helper targets (see ../Makefile for the full set)
.PHONY: setup run analyze test
setup:
	@[ -d web ] || flutter create --platforms=web,macos,ios,android --project-name slate --org com.slate .
	@rm -f test/widget_test.dart
	@$(MAKE) macos-entitlements
	flutter pub get
run:
	flutter run -d web-server --web-hostname localhost --web-port 3030
analyze:
	flutter analyze
test:
	flutter test

# macOS sandbox blocks outgoing connections unless the entitlement is present.
.PHONY: macos-entitlements
macos-entitlements:
	@for f in macos/Runner/DebugProfile.entitlements macos/Runner/Release.entitlements; do \
	  /usr/libexec/PlistBuddy -c "Add :com.apple.security.network.client bool true" $$f 2>/dev/null || true; \
	done
