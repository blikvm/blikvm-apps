# BliKVM Apps

[简体中文](README.zh-CN.md)

This repository hosts BliKVM App Center packages and the tools for building and signing local apps. Download published packages from [Releases](https://github.com/blikvm/blikvm-apps/releases).

## Build and install a local app

This workflow requires BliKVM firmware with local app support. The commands below use Go and a POSIX shell on your development computer. The example targets the V4 preview System and App version `3.1.1-dev.2026120405`.

```sh
mkdir -p build/local-hello/bin
cp examples/local-hello/app.json build/local-hello/
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 \
  go build -trimpath -o build/local-hello/bin/controller ./examples/local-hello/controller.go
go run ./tools/package-app.go \
  -payload build/local-hello -version 1.0.0 -min-os 3.1.1-dev.2026120405
```

The tool creates a reusable local Ed25519 publisher key on the first run, signs the package, and prints the public key fingerprint. The default key is `blikvm-apps/publisher.pem` under your user configuration directory. Use `-key /path/to/publisher.pem` for a separate publisher identity. Keep a secure backup of the private key. App updates reuse the same key. Share the package and fingerprint with testers.

1. On the device, open **App Center → Installed → Upload application package**.
2. Upload `blikvm-local-hello-1.0.0-arm64.tar.gz`. Compare the publisher fingerprint shown on the device with the one the tool printed. Choose **Trust and install** to authorize that publisher on this device.
3. Open the installed app and enable it. The example saves its message in its persistent app data directory.

For an update, change the code, increase `-version`, and package it with the same publisher key. App Center uses the existing trust record. Remove a trusted publisher in App Center to disable its apps and revoke future installs. Installers can confirm a publisher again if they choose to trust it later.

## Local package layout

- `app.json` declares the app ID, display name, supported targets, minimum BliKVM App version, and optional settings fields. The packaging option `-min-os` declares the minimum System version.
- `bin/controller` is a statically linked Linux ARM64 program. The example implements the `serve`, `config`, `status`, `connect` and `disconnect` lifecycle actions.
- The local runtime exposes a read-only package and writable per-app state and runtime directories through `BLIKVM_EXTENSION_STATE` and `BLIKVM_EXTENSION_RUN`. The preview runs controllers without root privileges or external network access.
- The packaging tool adds the publisher public key and signed manifest. The package contains the files needed for installation. Keep the private key and generated archive outside the payload directory.

## Contribute an app

Open a pull request with the app metadata, source or reproducible build recipe, and installation or testing instructions. For an upstream download, include its fixed version, URL, SHA-256 and license notices. State which BliKVM targets you tested and which features require extra privileges.

Local self-signed packages are installed through the manual upload flow. Public App Center packages and catalog entries follow BliKVM's review and release-signing workflow. Each app uses its own version and release tag.
