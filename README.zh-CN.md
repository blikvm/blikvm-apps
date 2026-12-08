# BliKVM 应用

[English](README.md)

这个仓库托管 BliKVM 应用中心的应用包，并提供本地应用的构建和签名工具。公开发布的应用包可以从 [Releases](https://github.com/blikvm/blikvm-apps/releases) 下载。

## 构建并安装本地应用

设备需要运行支持本地应用的固件。以下命令在开发电脑上使用 Go 和 POSIX Shell。示例安装包的最低 System 版本为 `3.1.1-dev.2026120405`。授予完整权限需要支持该功能的 System 和 App 版本。

```sh
mkdir -p build/local-hello/bin
cp examples/local-hello/app.json build/local-hello/
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 \
  go build -trimpath -o build/local-hello/bin/controller ./examples/local-hello/controller.go
go run ./tools/package-app.go \
  -payload build/local-hello -version 1.0.0 -min-os 3.1.1-dev.2026120405
```

工具在首次运行时生成本地 Ed25519 发布者密钥，签署安装包并输出公钥指纹。默认密钥保存在用户配置目录下的 `blikvm-apps/publisher.pem`。可以传入 `-key /path/to/publisher.pem` 使用独立的发布者身份。请妥善备份私钥，升级时复用同一把密钥。给别人试用时，可以分享签好的安装包和公钥指纹。

1. 在设备上打开 **应用中心 → 已安装 → 上传安装包**。
2. 上传 `blikvm-local-hello-1.0.0-arm64.tar.gz`，核对页面显示的公钥指纹是否与打包时的输出一致。在支持完整权限的设备上，点击 **授予完整权限并安装**。旧版固件可以点击 **信任并安装**，以受限权限安装应用。
3. 打开已安装的应用并启用。示例程序会在自己的持久目录里保存配置。

为之前以受限权限安装的应用授予完整权限时，上传原签名包并选择 **授予完整权限并安装**。应用中心会在授权前停止正在运行的实例。准备运行时，打开应用并启用。

要安装新版，修改代码、增加 `-version`，并用同一把密钥打包。应用中心会保留已授予该应用的完整权限。在应用中心撤销发布者信任后，相关应用会停用，后续安装需要重新确认信任。

## 本地包结构

- `app.json` 声明应用 ID、显示名称、支持的平台、最低 BliKVM App 版本和可选的配置字段。打包参数 `-min-os` 声明最低 System 版本。
- `bin/controller` 是静态链接的 Linux ARM64 程序。示例实现了 `serve`、`config`、`status`、`connect` 和 `disconnect` 生命周期操作。
- 控制程序通过 `BLIKVM_EXTENSION_STATE` 和 `BLIKVM_EXTENSION_RUN` 获取应用的持久数据和运行目录。获得完整权限后，应用启用时以 root 身份运行，可使用设备网络访问局域网和外网。请让 `serve` 控制程序在前台运行，并在退出时停止其子进程。受限模式提供只读包、应用专用的可写目录和隔离网络。
- 打包工具加入发布者公钥和签名清单。私钥和生成的安装包应保存在待打包目录之外。

## 贡献应用

欢迎提 PR，提交应用清单、源码或可复现的构建方法，以及安装或测试说明。如果构建依赖上游下载，请固定版本、URL 和 SHA-256，并保留许可证说明。请列出已测试的平台及需要额外权限的功能。

本地自签包通过手动上传安装。公共商店里的包和目录条目由 BliKVM 审核并签名发布。各应用使用自己的版本和发布标签。
