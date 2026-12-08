# BliKVM Apps

[简体中文](README.zh-CN.md)

This repository hosts BliKVM App Center packages and the tools for building and signing local apps. Download published packages from [Releases](https://github.com/blikvm/blikvm-apps/releases).

## Build and install a local app

This workflow requires BliKVM firmware with local app support. The commands below use Go and a POSIX shell on your development computer. The example package sets its minimum System version to `3.1.1-dev.2026120405`. Full access requires a System and App version that supports this permission.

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
2. Upload `blikvm-local-hello-1.0.0-arm64.tar.gz` and compare the publisher fingerprint with the one the tool printed. On a device that supports full access, choose **Grant full access and install**. On older firmware, choose **Trust and install** to install the app with restricted permissions.
3. Open the installed app and enable it. The example saves its message in its persistent app data directory.

To grant full access to an app you previously installed with restricted permissions, upload the same signed package again and choose **Grant full access and install**. App Center stops the existing instance before granting access. Open the app and enable it when you are ready to run it.

For an update, change the code, increase `-version`, and package it with the same publisher key. App Center retains existing full-access permission for that app. Removing a trusted publisher disables its apps and revokes trust for future installs.

## Local package layout

- `app.json` declares the app ID, display name, supported targets, minimum BliKVM App version, and optional settings fields. The packaging option `-min-os` declares the minimum System version.
- `bin/controller` is a statically linked Linux ARM64 program. The example implements the `serve`, `config`, `status`, `connect` and `disconnect` lifecycle actions.
- Use `BLIKVM_EXTENSION_STATE` and `BLIKVM_EXTENSION_RUN` for the app's persistent data and runtime files. Apps granted full access run as root and use the device's network, including access to the LAN and internet when the device can reach them. Keep the `serve` controller in the foreground and have it stop its subprocesses when it exits. The restricted runtime uses a read-only package, writable per-app directories, and an isolated network.
- The packaging tool adds the publisher public key and signed manifest. The package contains the files needed for installation. Keep the private key and generated archive outside the payload directory.

## Contribute an app

Open a pull request with the app metadata, source or reproducible build recipe, and installation or testing instructions. For an upstream download, include its fixed version, URL, SHA-256 and license notices. State which BliKVM targets you tested and which features require extra privileges.

Local self-signed packages are installed through the manual upload flow. Public App Center packages and catalog entries follow BliKVM's review and release-signing workflow. Each app uses its own version and release tag.
