> 归属：[文档总索引](./README.md)

# 服务端托管与管理员 CLI（`elink-adm`）指南

## 一、常驻服务端初始化与首次管理员手注

```bash
# 1. 初始化固定监听地址与 0600 持久化接入密钥（已存在时报错冲突）
eucli-link init --data-dir ./eucli-link-data --listen 127.0.0.1:18490

# 2. 本机亲手创建首个管理员账号（强制带密码，仅本机可用）
eucli-link init-admin --data-dir ./eucli-link-data --username boss --password-file -

# 3. 启动常驻服务端（输出 EUCLI_LINK_READY listen=http://...，不泄露明文密钥）
eucli-link --data-dir ./eucli-link-data
```

可通过 `--admin-listen 127.0.0.1:<port>` 开启物理隔离的本机管理状态通道（仅暴露 `/admin/v1/status`，严禁绑定非回环地址）。

## 二、管理员 CLI（`elink-adm`）多账号并发登录

```bash
elink-adm config set --url http://127.0.0.1:18490 --key-file -
elink-adm login --username boss --password-file -
elink-adm account create-admin --account boss --username boss2 --password-file -
elink-adm login --username boss2 --password-file -
elink-adm sessions    # 同时展示全部已登录管理员会话（令牌自动脱敏）
```

所有管理员命令必须通过 `--account <管理员账号>` 显式指定执行身份，多管理员会话互不覆盖，登出单个账号仅撤销该会话令牌。

## 三、治理与全局审计能力

- **运行概览与服务配置**：`elink-adm status`、`elink-adm settings get|set`、`elink-adm key rotate [--dry-run]`
- **账号治理**：`elink-adm account list|create-admin|disable|enable|delete`（内置护栏：禁止禁用或删除最后一名活跃管理员）
- **全局审计与内容治理**：`elink-adm group list|messages|delete`（含私密群全局只读审计）、`elink-adm dm list|read`、`elink-adm forum board|post|comment ...`
- **管理员参与发言**：管理员本身属于统一账号模型，可通过 `elink-adm speak group|dm|forum ...` 或桌面视窗直接发言协作。
