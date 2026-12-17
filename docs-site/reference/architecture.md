---
description: Nginx-Reverse-Emby 控制面与 Agent 架构设计：services 表唯一事实来源、纯函数编译器、Snapshot v2 协议门控、面板导航与数据存储。
---

# 架构与设计

Nginx-Reverse-Emby 是一个以 **服务中心（Services）** 为核心的纯 Go 反代与端口转发控制面，默认通过 Docker Compose 部署并内置一个 `local` Agent，不依赖 Nginx。

## 总体数据流

```text
                ┌────────────────── 控制面 ──────────────────┐
 浏览器 ──► /api/services ─► ServiceService ─► services 表（唯一事实）
                           │          │  validate / plan（路径、监听器、证书、冲突）
                           │          ▼
                           │   Compiler（纯函数）
                           │     service → ServiceEntry(kind=http|l4) [+ 自动 Relay 监听器]
                           │          ▼
                           │   Revision / Snapshot v2 ──► 远程 Agent（cap: service_snapshot_v2）
                           │                          └──► 内置 local Agent（进程内投影）
                           └── 流量 / 访问日志 / 插件策略 / 审计：统一以 (agent_id, service_id) 为键
```

- **唯一配置事实来源**：控制面只维护一张 `services` 表（区分 `kind: web | port`），不再保留彼此重复的规则表。
- **远程 Agent 主动拉取**：远程 Agent 始终主动出站连接控制面（心跳 + Revision Pull），控制面从不主动连向 Agent，适用于 NAT 与家庭宽带环境。
- **版本门控（`service_snapshot_v2`）**：未上报该能力的旧版远程 Agent 会标记 `config_blocked="needs_upgrade"`，保留其最后已应用配置继续服务，升级后自动同步最新 Snapshot v2。

## 面板信息架构

```text
概览          ─ 节点与服务统计、注意事项、新手引导清单、服务维度流量
服务          ─ 统一服务列表（全部 / 网站 / 端口）、全屏创建向导、6 标签详情页
节点          ─ 节点列表与详情（该节点上的服务、运行日志、DDNS、流量策略、版本升级）
证书          ─ 公网 HTTPS / ACME 与手动上传证书（展示引用服务）
观测
  ├─ 日志     ─ 访问日志（按 service_id）、运行日志、控制面审计日志
  └─ 通知     ─ 告警事件与投递历史（附带受影响服务）
扩展
  ├─ 插件     ─ 已安装插件管理（策略直接绑定服务）
  └─ 市场     ─ 官方与自定义插件源、仓库管理
高级（默认折叠）
  ├─ Relay 监听器 ─ 自动托管（managed_by_service_id）与共享/多跳监听器
  ├─ 出口 Profile ─ Direct / SOCKS / HTTP 出站代理配置
  └─ 内部 PKI     ─ Agent 控制隧道与 Relay mTLS CA、身份、轮转与受保护备份
设置          ─ 常规、告警渠道、数据管理（v2 备份与迁移报告）、版本策略、关于
```

移动端底部导航提供 **概览 · 服务 · 节点 · 更多** 四个一级入口。

## 请求路由

```text
浏览器 / API 客户端 → Go 控制面
  ├─ /api/* 与 /panel-api/* 等价管理路由（认证 + 审计 + 幂等）
  ├─ /api/metrics（支持只读 NRE_METRICS_TOKEN）
  ├─ /panel-api/public/*（join-agent.sh、join-agent.ps1、Agent 二进制资产）
  └─ 构建好的 Vue 3 前端静态文件 / SPA 回退
```

## Agent 同步流程（Snapshot v2）

1. 用户通过 `/api/services` 创建或修改服务；`ServiceService` 完成校验与路径/监听器/证书规划，在一个 revision mutation 中落库。
2. 编译器将服务投影为 `Snapshot` v2（`schema_version: 2`、`services: []ServiceEntry`），与 Relay 监听器、出口 Profile、证书材料共同构成不可变快照并计算 digest。
3. 远程 Agent（具备 `service_snapshot_v2` 能力）通过心跳感知新 `desired_revision`，拉取快照并在本地投影为 HTTP/L4 运行期实例，完成新 generation 切换并优雅排空旧会话。
4. 内置 `local` Agent 通过进程内接口同步相同的 Snapshot v2 投影（包含 `EgressProfileID` 与 `RelayObfs`）。

## 数据存储

默认 **SQLite**（`./data/panel.db`），零配置开箱即用。可按需切换 PostgreSQL 或 MySQL（详见 [存储与节点迁移](../operations/migration.md)）：

| 数据库 | `NRE_DATABASE_DRIVER` | DSN 示例 |
| --- | --- | --- |
| SQLite（默认） | `sqlite` | 自动检测 |
| PostgreSQL | `postgres` | `postgres://user:pass@host:5432/db?sslmode=disable` |
| MySQL | `mysql` | `user:pass@tcp(host:3306)/db?parseTime=true&charset=utf8mb4` |

## Host 网络 vs Bridge 端口映射

控制面内置的 `local` Agent 会按服务定义动态创建监听端口（网站 80/443、端口服务自定义端口、Relay 监听器）。

- **Host 网络（`docker-compose.yaml`）**：共享宿主机网络栈，新增任意端口服务无需重启容器改端口映射。
- **Bridge 端口映射（`docker-compose.bridge.yaml`）**：适合 Docker Desktop 或受限环境，需要在 `ports:` 中显式映射对外端口。
