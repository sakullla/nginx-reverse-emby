# 开发与构建

面向想修改源码或从源码构建的开发者。如果只是部署使用，不需要这一页。

## 前置要求

| 工具 | 最低版本 |
|------|----------|
| Go | 1.27.4+ |
| Node.js | 26 LTS |
| Docker | 近期版本 |

## 控制面（后端）

```bash
cd panel/backend-go
go run ./cmd/nre-control-plane   # 本地运行
go test ./...                     # 运行测试
```

## 前端

```bash
cd panel/frontend
npm ci          # 安装依赖
npm run dev     # 开发服务器，热重载
npm run build   # 生产构建
```

开发模式可用模拟数据预览页面。另开终端，在 `panel/frontend` 运行 `npm run capture:ui`，检查不同宽度和明暗主题。公开截图请标注示例数据，隐藏真实凭据。用 `npm test` 验证行为。真实后端验收需要连接控制面和节点单独执行。

## 文档站

在仓库根目录运行以下命令，每条命令均从仓库根目录执行。开发服务器运行期间可另开终端执行构建。

```sh
npm --prefix docs-site ci
npm --prefix docs-site run dev
npm --prefix docs-site run build
```

## Go Agent

```bash
cd go-agent
go run ./cmd/nre-agent      # 本地运行
go test ./...                # 运行测试
make build                   # 构建发布二进制
```

调试构建（带 pprof）：

```bash
go run -tags debug ./cmd/nre-agent
go build -tags debug ./cmd/nre-agent
```

## Docker 构建

```bash
docker build -t nginx-reverse-emby .
docker compose up -d
```

Dockerfile 用多阶段构建，在 AMD64 和 ARM64 上为 Linux、macOS 与 Windows 交叉编译 Go Agent 并内置到公共资产目录。

## 版本更新

控制面通过 `desired_version` 远程推送 Agent 更新：

1. 在 **版本策略** 页面创建策略，设置频道、目标版本和平台包
2. 提供各平台安装包的 URL 和 SHA256
3. Agent 在心跳时收到版本信息
4. Agent 下载包、校验 SHA256、原子替换二进制后重启

local Agent 不参与自更新。

## 性能测试

Go Agent 后端选择和 DNS 缓存的基准、对照结果及验证限制见[后端选择与 DNS 缓存性能](./backend-selection-performance.md)。

Windows PowerShell：

```powershell
./scripts/http-relay-perf/run.ps1
```

该工具用 Docker Compose 运行真实 `nre-agent` 实例，对比 HTTP 直连和中继吞吐量。可用环境变量覆盖延迟参数。

## 控制面验证

```bash
cd panel/backend-go && go test ./...
cd ../../go-agent && go test ./...
docker build -t nginx-reverse-emby:pure-go --target control-plane-runtime .
```

启动镜像后逐项核对以下控制面接口（可用 `curl -H "X-Panel-Token: <token>"` 访问）：

| 检查项 | 预期 |
|--------|------|
| `/panel-api/health` | 2xx |
| `/panel-api/info` | 2xx |
| `/panel-api/agents` | 2xx，包含 `local` 且 `is_local=true`，含 `services_count` |
| `/panel-api/services` | 2xx，返回 `services` 数组与 `counts` |
| `join-agent.sh` | 可从公共资源路由下载 |
