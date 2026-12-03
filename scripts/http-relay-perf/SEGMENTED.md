# 单业务流分段弱网夹具

在可创建 network namespace 的独立 Linux 主机或 VM 运行。需要 root、Python 3、iproute2（ip、tc、ss）、ethtool、curl；HTTPS 另需 openssl。一个二层网桥连接客户端、入口、两个中继及源站。每个进程使用独立的临时数据目录和命名空间。测试结束释放进程、虚拟接口及本次生成的私钥。

为每个待测版本编译其 `go-agent/testing/proxyperf`；所有版本使用同一个测量工具及相同媒体。以下命令在 NRE 仓库根目录执行，二进制目标架构应与 Linux 验证机匹配。

```sh
(cd scripts/http-relay-perf && CGO_ENABLED=0 go build -o /tmp/nre-perf .)
(cd go-agent && CGO_ENABLED=0 go build -tags=integration -o /tmp/nre-proxyperf ./testing/proxyperf)
sudo python3 scripts/http-relay-perf/segmented.py \
  --harness /tmp/nre-perf --node /tmp/nre-proxyperf \
  --segment relay --topology single --protocol http --profile loss1 \
  --bytes 2097152 --trials 3 --output /tmp/nre-relay-loss1
```

`--output` 必须指向新的目录。对照版本以 `--trials 1` 和不同目录交替重复。每轮重建进程和连接池，控制端收到三个模块就绪通知后直接从冷连接读取。HTTP 校验完整长度与 SHA-256。TCP 发送请求后半关闭写端，目标收到 EOF 才返回同一有限文件。每轮只有一个业务消费者。

| 参数 | 观测范围 |
| --- | --- |
| `--topology direct/single/double` | 直连、A→B、A→B→C；HTTP 和原始双向 TCP 均走实际转发模块 |
| `--segment client/relay/relay2` | 客户端↔A、A↔B 或 B↔C，仅在选定的双向段注入损伤 |
| `--profile healthy/latency/loss1/loss3` | 每方向限速分别为 30/30/30/20 Mbit/s。单向延迟分别为 0、100±10、100±10、150±25 ms，独立随机丢包分别为 0/0/1/3% |
| `--acceleration none/client/relay/both` | 设置 HTTP 规则协商开关与所选 relay listener 开关，默认均关闭 |
| `--relay-hop first/second/both`、`--transport tls_tcp/quic` | 选择实际启用多连接的中继跳、对应传输。已启用段需观测到至少两条下行传输在时间上有重叠、各自承载 ≥16 KiB 才能通过 |
| `--drop-lane client/relay/relay2` | 在两条已承载数据的子连接中选一条，待其收到 ≥64 KiB 后按精确私有端口断 TCP 或双向丢弃该 QUIC 元组；记录被断元组、时间及最终结果 |
| `--node-pki-dir DIR` | 向模块进程传入 `NRE_PERF_PKI_DIR`。快照采用 `pki_mtls`，监听身份为 `relay-b-listener-1`、`relay-c-listener-2`；由支持该测试入口的候选模块进程装载身份材料 |
| `--https --media FILE --media-type video/mp4` | 从支持 Range/If-Range 和强 ETag 的单流源站播放指定文件。测试生成独立 CA、入口证书与命名空间内的域名映射 |
| `--client-command EXEC ARG...` | 作为最后一个选项，用真实客户端替换内置有限文件读取器；命令在私有客户端命名空间执行，可访问所需的本地可执行文件与媒体夹具 |

外部客户端通过 `SAMPLE_URL`、`SAMPLE_HTTP_URL`、`SAMPLE_CA_CERT`（HTTPS）、`SAMPLE_BYTES`、`SAMPLE_SHA256` 和 `SAMPLE_TIMEOUT` 接收请求信息。把原始观测写入 `SAMPLE_RESULT` 指定的 JSON 路径，成功须返回退出码 0 并记录布尔值 `complete: true`。播放器应同时记录实际首帧、拖动恢复及卡顿；按偏移核对有用字节的证据由客户端及会话端提供。网络工具在命名空间内只解析包头，双向 5 元组字节含传输协议开销，TCP 的 distinctTCPSequenceBytes 会去掉重传重叠。实际媒体内容另在读取端核验。

每轮 `result.json` 保留完成或失败原因、实际 ICMP RTT 样本、源站 accept、读取峰值、拒绝、源写入字节、单调时钟事件、每段连接计数、进程 CPU 时间和峰值 RSS。内置客户端记录首正文、全程吞吐、从前 25% 完成后至最后一次正文到达的吞吐、相邻读取超过 500 ms 的次数、累计和最长间隔。数据包经 MTU 1500 的 veth 传输，夹具检查两端 TSO/GSO/GRO；网桥发往接收端方向的 netem 统一限速。qdisc 快照的差值排除准备与 RTT 探测。观察器单独记录实际接收队列大小，发现本地观测丢帧时让本轮失败。失败的分组保留全部原始试次并省略中位数。

固化版本的单流实测见[分段弱网基线记录](SEGMENTED_PERFORMANCE.md)。
