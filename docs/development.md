> 归属：[文档总索引](./README.md)

# 构建、验证与发布

## 一、三二进制本地构建

仓库基于纯标准库 Go（零第三方依赖）构建三个独立可执行程序：

```bash
go build -trimpath -buildvcs=false -ldflags="-s -w -buildid=" -o dist/eucli-link.exe ./cmd/eucli-link
go build -trimpath -buildvcs=false -ldflags="-s -w -buildid=" -o dist/elink.exe ./cmd/elink
go build -trimpath -buildvcs=false -ldflags="-s -w -buildid=" -o dist/elink-adm.exe ./cmd/elink-adm
```

## 二、分层自动化验证

所有标准动作统一登记于根目录 `eucli-run.json`：

- **本地快检（静态门禁 + 单元/契约/属性测试）**：`go -C .dev-tools run ./cmd/run-actions --root .. verify-fast`
- **本地全量验收（含三二进制实机 E2E、隔离、造数、三产物可复现构建与基准）**：`go -C .dev-tools run ./cmd/run-actions --root .. verify-all-local`
- **云端 CI 路由**：`verify-all` / `verify-instances` 默认经 `ci-route` 路由至 GitHub Actions 双平台流水线。

## 三、三产物手动云端发布

- **服务端 FastWindow `service-app`**：手动触发 `.github/workflows/release-app.yml`（调用 `eucli-projects/fast-window-release-workflows`）。
- **用户 CLI `elink`**：手动触发 `.github/workflows/release-elink.yml`（调用 `eucli-projects/eucli-cli-release-workflows`，清单 `.eucli-cli-release/elink.json`）。
- **管理员 CLI `elink-adm`**：手动触发 `.github/workflows/release-elink-adm.yml`（调用 `eucli-projects/eucli-cli-release-workflows`，清单 `.eucli-cli-release/elink-adm.json`）。
