# 长程转发与真实播放验收

在 NRE 仓库根执行 `scripts/http-relay-perf/verify-acceleration.sh`。默认比较本 checkout 与相邻 Rillight checkout 的 HEAD，对应基线为 NRE `eeed4672d32fb7660efe6f85e326ec753580fb1a` 和 Rillight `4044caa73b1574d91d72e5790e88468b4df481a0`。所有性能样本都只用一条业务流。指定的 Debian 13 amd64 是完整 Linux 验收环境；macOS/Colima 可本地运行传输测试，其渲染数据单列。

## Debian 13 amd64

需要 Go 项目指定的工具链、Dart/Flutter、clang、cmake、ninja、ffmpeg、openssl、iproute2（含 netem、ss）、ethtool、curl、Python 3 与 Pillow。真实播放器额外使用经过 Rillight 验证的 Linux FFmpeg SDK、Xvfb、xauth、xdotool、xwd、dbus-run-session、PulseAudio 和 pactl。网络隔离以 root 或免密码 sudo 建立。无需 PowerShell。

指定主机的工作目录、SDK 和比较用长视频如下；请使用部署者实际登记的候选 Git OID。以下命令在 Debian 内执行。全套默认多轮、串行，耗时随弱网失败数而增加。

```sh
WORK=/var/tmp/nre-longhaul-Sim3fndj
cd "$WORK/src/nginx-reverse-emby"
export NRE_MATRIX_RILLIGHT_ROOT="$WORK/src/Rillight"
export PATH="$WORK/sdk/flutter/bin:$PATH"
export RILLIGHT_CORE_PREFIX="$WORK/sdk/native"
export NRE_MATRIX_CACHE="$WORK/matrix-builds"
export NRE_MATRIX_LONG_MEDIA="$WORK/media/ultra-120s-1mbps.mp4"
export NRE_MATRIX_LONG_MEDIA_SHA256=7a3107c18a795be0b4b3cb97c11f62d6c88586d941b27ffe230c83071ac0151a
scripts/http-relay-perf/verify-acceleration.sh --list
scripts/http-relay-perf/verify-acceleration.sh --suite prepare --out "$WORK/prepare-01"
# 若已从同一源码版本用 prepare_native.py 构建，直接复用两个 release bundle。
export NRE_MATRIX_NATIVE_BASE_APP="$WORK/native-app/baseline/build/linux/x64/release/bundle"
export NRE_MATRIX_NATIVE_CANDIDATE_APP="$WORK/native-app/candidate/build/linux/x64/release/bundle"
scripts/http-relay-perf/verify-acceleration.sh --out "$WORK/complete-01"
```

已有目录不会被覆盖。也可以用 `--candidate-nre OID --candidate-rillight OID --rillight-root PATH` 显式固定版本。针对某一条数据路径或一个真实播放器样本，可指定范围并单独管理证据目录。

```sh
scripts/http-relay-perf/verify-acceleration.sh --suite smoke --out "$WORK/smoke-01"
scripts/http-relay-perf/verify-acceleration.sh --suite ultra --case player-1500ms --out "$WORK/bulk-1500-01"
scripts/http-relay-perf/verify-acceleration.sh --suite linux-native --native-profile ultra1500 \
  --native-trials 1 --measurement-only --out "$WORK/view-1500-01"
```

`--suite core` 运行播放器段 1% 丢包和节点段 3% 丢包的 2 MiB 主要对照。`aux` 包括普通 HTTP、单/双跳、TCP 半关闭、QUIC、同时开启、实际断开子连接、拖动和混合版本回退。`ultra` 涵盖额外的超高 RTT 传输和实际播放；`linux-native` 只运行真实 Linux 播放器场景。默认每个主要传输场景做三轮，轮换 baseline/off/on 顺序。正式原生播放默认每组三轮。

## 输入与证据

- 驱动在私有构建目录分别导出两个 Git 版本，仅把相同的 integration-only `go-agent/testing/proxyperf` 测试命令覆盖到两个副本。生产包全部取各自版本。每轮中继数据面都使用临时 CA、节点和监听器独立密钥、不同用途的证书及经过生产 `pki.Store` 激活的签名安全快照；生成目录随本轮退出清理。真实 TLS 校验和 TCP/QUIC 运行路径沿用生产模块。
- `--reuse-build DIR` 要求输入与 `build.json` 的源版本、工具文件和执行文件哈希一致。`--base-bundle`、`--candidate-bundle` 可传入 Rillight `build_segmented.py` 的输出根目录（含 manifest.json 与 native/bundle）。会比对生产源闭包、夹具代码、所有 bundle 文件 SHA-256 和 ELF 架构。若自建源码，在 macOS 可用 `--builder-image`、`--dart-sdk` 和 `--pub-cache` 指定已有的 Linux clang 镜像、Linux Dart SDK 和离线依赖缓存。
- 实际 Linux 渲染在受损客户端的命名空间内启动。独立的 Xvfb、D-Bus、Pulse null sink 与 XDG 路径只用于本轮。播放器走常规 `RillightVideoBackend.open`、真实传输 isolate、缓存、FFmpeg 和 Linux presenter。窗口只按本次进程 PID 查找并抓取，记录解码器、实际帧数、视图像素、首帧、拖动及播放停顿。虚拟显示与音频环境不能证明物理显示器、扬声器或硬件解码表现。
- 可复用 `--native-receipt FILE` 保存的原始样本。相同平台的受测样本须通过程序和生产源、媒体、原始内容哈希与真实播放器字段检查。需要绑定历史原生样本的独立 harness 编译件时指定 `--native-receipt-harness FILE`。将 macOS receipt 传入 Debian 时，证据归档为 `auxiliary-native.json`，必需的 Linux 播放仍执行。短视频与长视频分别用 `--media FILE`、`--long-media FILE`；可显式约束 SHA-256。
- `ultra800-clean/ultra800` 每方向 400±15 ms、共享 24 Mbit/s、0%/1% 丢包。`ultra1500-clean/ultra1500` 每方向 750±20 ms、20 Mbit/s、0%/1% 丢包。Debian 13 默认必须成功安装 netem seed，首轮两方向 731/732、后续轮递增 98317，组间共用种子；包序列仍会随传输策略变化。旧 iproute2 可记录 seed 不受支持的诊断。比较报告使用实际 ICMP RTT 和内核计数。
- 超高 RTT 原生场景持续采样约 25 秒，seek 到第 55 秒后再采样约 25 秒。ultra1500 的受损段在真实播放器已呈现后双向断路 2500 ms；恢复原始 netem 后，必须看到新网络字节及播放时钟/原生帧推进，恢复检测默认 45 秒有界。单条 lane 故障和整段暂时中断分别记录。观察器丢帧、没有实际切中数据、错误内容或未恢复均不能通过。
- 每个 `trial-1/result.json` 保存源端读取/accept、内核计数、实际连接、CPU/RSS、字节与完整性。`transfers.jsonl`、`native-receipt.json`、`summary.json` 与 `REPORT.md` 保留成功、失败和各版本方向。只有成功且完整验证的试次进入成功吞吐中位数。全零停顿作为稳定性持平；保留各组范围是否重叠，逐轮方向与冷起播/seek 成本。明确回退和证据不足会使严格验收非零，`--measurement-only` 只放宽性能方向的退出条件，候选行为失败、缺失样本或工具故障仍返回非零。

## 可见起播、实播断线与回执复用

Linux 以同一可复现的播放动作起算。应用准备就绪后，观察器记录单调时钟并写入 play-action，应用随后调用生产后端 open。观察器立即轮询该 PID 自己的 X11 窗口，采集中心视频区首次满足非均匀彩色条件的时刻。记录含空帧采样下界、首个有效采样上界、探针数和首个窗口 PNG。Linux 播放验收采用 `visibleFirstFrameMs`；`backendFirstFrameMs` 独立保留后端事件时刻。拖动后从 core 的 `outputStatus` 取得独立时间线与 native session，要求与同一播放器 renderer 的新时间线、会话、帧数和当前位置吻合。

`--suite linux-native --native-profile ultra800-lane` 是真实在线播放器的补充故障场景，仅运行开启组。待真实窗口已呈现视频并出现播放进展后，观察器只统计此后在两条连接上新传送的数据。选一条已承载至少 64 KiB 的 TCP 连接精确复位；另一条已存在的连接须在切断后继续提供至少 16 KiB 的新 TCP 序列字节。记录被断连接、存活元组、恢复时限内首个后续真实呈现、源读取/accept 计数、当前播放会话和时间线、故障所在播放窗口的间隙与 buffering。新源读取或替换新连接均不能计为原流恢复。该样本与整个网络段断通 2500 ms 的 `ultra1500` 分开。

由 T7matrix 新建或作为外部输入传入的 Linux/macOS 原生程序都需要 `native-build.json`。先在独立 checkout 中安装验证目标和解析依赖，再由以下包装器执行真正的 Flutter 构建。所有待编译的跟踪源文件都对照对应 Git blob；允许的临时 CA 注入和测试目标独立检查。成功后再次检查输入，记录构建命令、构建日志 SHA、SDK 清单、AOT、core 和完整 bundle 树哈希。仅有现成二进制及事后算出的文件摘要，不能作为正式复用输入。

```sh
NRE="$WORK/src/nginx-reverse-emby"
RILL="$WORK/src/Rillight"
python3 "$NRE/scripts/http-relay-perf/build_native_fixture.py" \
  --rillight-root "$RILL" --source "$WORK/native-app/candidate" --ref "$RILLIGHT_CANDIDATE_REF" --platform linux
```

同平台原生回执使用 `nre-native-samples/2`。逐 profile 验证媒体长度和 SHA、轮次的双向种子、实际注入方向尺度、故障类型与设定、seek 位置、观察窗口、播放器/节点/夹具构建身份、逐次原始数据和可见帧。历史 macOS 展示记录仅作为 Debian 验收的补充材料。

配对方向使用逐轮开启减关闭的变化。每项还分别报告关闭、开启、配对差值三组的中位绝对偏差（MAD）。只有有利配对差值的中位数超过三组 MAD 的最大值，且多数配对同向，才记为超过本轮观测波动；没有超过时记为未证实，保留方向、全部样本和各组范围重叠信息。这是本样本的经验性区分，不能替代大样本置信区间。两组都没有停顿时明确记为持平；吞吐若独立达标，可报告“吞吐改善且两组无停顿”，不会将零对零表述为停顿减少。

在指定 Debian 已准备完整 PUB_CACHE 时，设置 `NRE_MATRIX_OFFLINE=1`。正式 Flutter 构建使用锁文件校验与离线依赖解析，精简的 Dart AOT 测量包使用同一缓存离线解析其元数据闭包。
