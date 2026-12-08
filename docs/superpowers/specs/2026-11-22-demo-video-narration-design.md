# 教学演示成片与字幕设计（第一版）

**状态：待 Review**
**日期：2026-11-22**

## 1. 背景

`clablings demo` 已能按线性场景驱动 `clab-tui`：部署实验、恢复初始故障、选择节点/接口、打开菜单、切换 Tab，并把实验保留给学习者。

但它目前产出的是“工具录屏”，不是“给学习者看的视频”：

- 片头暴露 `clear; /tmp/... demo ...` 命令；
- 没有字幕，操作和讲解脱节；
- 视频平铺在 `vhs-video/` 根目录，没有按章节归档；
- 演示脚本只描述动作，不承载讲解文字。

本设计把第一版范围收敛到一条完整的排错实录：`01-vlan-trunk/01_access`，从题目、失败、诊断、修复到验证。

## 2. 目标与非目标

### 2.1 目标

1. 成片只出现 `clab-tui` 和学习者会看到的界面，不出现 demo/record 命令。
2. 讲解文字写进 `demo.yaml` 的每个场景，生成中文字幕（SRT）和烧字幕成片。
3. 字幕按真实场景时间生成，不靠手工对时间码。
4. 产物按 `<chapter>/<exercise>/` 归档，源脚本仍在 exercise 目录。
5. 录制结束按 `--destroy` 清理实验；默认保留。

### 2.2 非目标（第一版）

- 旁白音频/TTS；
- 路径追踪（`t`）、抓包（Packet Capture）、过滤器；
- 拓扑图动画或独立片头；
- 多语言字幕；
- 自动剪辑、转场、背景音乐。

## 3. 方案选择

- **A. 语义 demo + 真实时间线（采用）**：demo 记录场景墙钟时间，VHS 只录屏，后期按时间线裁片、生成 SRT、烧字幕。
- B. 手工 VHS tape + 手写 SRT：`vhs-video/01_access/` 的旧做法，快但脆，不复用。
- C. 语义 demo + 固定场景时长推算 SRT：少一套时间线，但启动或命令变慢就整体漂移。

选 A，因为后续 trunk、native 等实验都要复用同一套流程。

## 4. 场景与字幕

### 4.1 schema

```yaml
version: 1
scenes:
  - id: brief
    title: Access 端口承载无标签帧
    caption: |
      同一个网段，h1 和 h2 却 ping 不通。
      中间只隔了一台交换机。
    hold: 6s
    steps:
      - command: select
        node: sw1
      - command: open
        target: node-actions
```

- `caption` 是屏幕字幕，不是口播稿：数字、命令、VLAN 号完整写出。
- `title` 仅用于日志和未来章节页，不直接上屏。
- 第一版只支持 `caption`；`narration` 字段留给后续 TTS，不实现。
- 每个场景的 `hold` 必须覆盖字幕阅读时间；lint 检查 `字数 / hold <= 5`。

### 4.2 视频策略

每个 exercise 在 `demo.yaml` 顶部声明自己的成片策略，Go 只解释固定 schema：

```yaml
video:
  intro:
    duration: 7s
    description: |
      最简单的二层网络：5 台主机连接 2 台交换机。
      h1 和 h2 在同一网段，却 ping 不通。
    title: Access 端口承载无标签帧   # 可省略，默认 exercise title
  minimap:
    width: 420
    opacity: 0.88
    border: true
    hide_during: [capture]
```

- `intro`：全屏拓扑 + 标题，竖向 Graphviz；拓扑用透明背景，与采样到的
  终端背景融合。`description` 不画在画面上，而是生成 0 到片头结束的 SRT
  字幕，方便后续按字幕配音。
- `minimap`：右下角小地图；`hide_during` 引用语义状态，目前支持 `capture`。
- `topology.style`：拓扑配色，支持 `clab`（默认）、`light`、`teal`、`classic`。
- 场景可用 `topology.focus` 覆盖高亮节点；未写时从 `select`/`session`
  推导，选中接口时自动带上链路对端。

### 4.3 场景规划（01_access）

| id | 画面 | 字幕要点 |
|----|------|----------|
| brief | 拓扑页，选中 sw1 | 题目：同网段、两个 access 口、ping 不通 |
| ping-fail | h1 会话 | 地址正常，第一次 ping 没有回应 |
| inspect | sw1 会话 | eth1 在 VLAN 10，eth2 在 VLAN 20 |
| fix | sw1 会话 | 删掉 eth2 的 VLAN 20，加回 VLAN 10 |
| verify | sw1 会话 | 两个端口现在都是 VLAN 10 |
| ping-ok | h1 会话 | 三个包全部成功 |
| end | 拓扑页 | PVID 决定无标签帧进哪个 VLAN |

抓包和路径追踪留到第二版。

## 5. clab-tui 控制扩展

在现有 JSONL 协议上增加三个命令：

```json
{"version":1,"id":"7","command":"session","node":"h1"}
{"version":1,"id":"8","command":"input","text":"ping -c 2 -W 1 10.0.10.2\n"}
{"version":1,"id":"9","command":"screen"}
{"version":1,"id":"10","command":"clear_screen"}
{"version":1,"id":"11","command":"capture","action":"start","node":"sw1","interface":"eth2","text":"icmp"}
{"version":1,"id":"12","command":"capture","action":"pause"}
{"version":1,"id":"13","command":"trace","action":"start","text":"icmp"}
```

- `session` 只聚焦已存在的会话，不隐式创建；会话由 `demo.yaml` 通过
  `open node-actions` + `choose action: ssh` 显式打开，画面里保留学习者真实
  的菜单操作。目标会话不存在时返回 `not_found`。
- `input`：直接写当前会话的 stdin，不依赖 TUI 的 insert/normal 模式；`\n` 原样发送。
- `screen`：返回当前会话可见文本，供 clablings 轮询等待命令结果。
- `clear_screen`：同步清空当前会话的终端缓冲，不发 shell 命令；demo 在等待
  新输出前先清屏，避免匹配到上一条命令的旧文字。
- `capture`：`start`/`pause`/`close`，按节点和接口唤起抓包面板。
- `trace`：`start`/`stop`，按过滤器在拓扑上标记路径计数。
- 事件：`session.opened`、`session.selected`、`session.input`。
- TUI 退出时显式关闭所有会话，避免遗留 `docker exec` 进程。

`sleep` 是 clablings 侧的定时步骤，不发协议命令；它让动作落在旁白的对应时刻，
避免所有按键挤在录屏开头：

```yaml
- command: sleep
  duration: 6s
```

clablings 侧的 `wait` 步骤不发协议命令，而是轮询 `screen`：

```yaml
- command: wait
  text: "2 packets transmitted"
  timeout: 5s
```

## 6. 时间线与字幕生成

### 6.1 时间线

`demo.Runner` 在环境变量 `CLABLINGS_DEMO_TIMELINE` 指向的文件中写 JSONL：

```json
{"event":"ready","at":"2026-11-22T20:00:00.123Z"}
{"event":"scene","id":"brief","caption":"...","start":"...","end":"..."}
```

- `ready` 在收到 `topology.ready` 时写入；
- 每个场景在第一个步骤前写 `start`，`hold` 结束写 `end`；
- 时间使用墙钟，精度毫秒。

### 6.2 record 流程

```text
prepare（VHS 外）: Deploy + Reset（隔离实例）
t0 = now
计算 tape 最坏时长
启动 VHS，tape 内执行 clablings --sudo demo --no-prepare
VHS 结束
读取 timeline
crop = ready - t0 + 300ms
裁剪视频 [crop, end+1s]
SRT 以 crop 为 0 点重新计时
ffmpeg 生成无字幕 MP4
保存 timeline.json
--destroy 在 VHS 结束后由 record 执行
```

- **字幕与视频分离**：默认不烧字幕。改文字时只重新生成 SRT，画面文件完全不动；
  需要烧录时用 `render --burn`，从原始 MP4 重压，不重新录制。
- **时间原点**：裁剪点 `crop = ready - t0 + 300ms`。SRT 的 0 点必须是
  `crop`，而不是 `ready`，否则字幕会晚 300ms 以上，并且切掉第一帧。
- **tape 时长**：`wait` 让真实时长不确定，tape 用“最坏时长”：
  `typing + 启动预算 + Σ(hold + 各 wait 超时 + 步骤预算) + 2s`。提前结束的
  部分由 `end` 事件裁掉；不会出现录制中途被 VHS 截断。
- **片尾**：`end` 事件后 1 秒裁掉，避免录到 shell 提示符。
- **--destroy**：由外层 `record` 在 VHS 停止后执行。内层 demo 不加
  `--destroy`，否则销毁输出会进入成片。
- VHS 启动本身有约 0.3–0.5 秒延迟，`crop` 里的 300ms 是固定校准值；字幕按
  场景边界，少量偏差可接受。
- tape 使用 `Hide` 隐藏启动过程，等 TUI 出现 `HOST` 后再 `Show`；VHS 因此
  不录制命令行，成片第一帧就是加载完成的拓扑页。
- 片尾按最后场景 `end` 加 1 秒裁掉，不录 shell 提示符。
- SRT 保留为独立文件，方便后续改字或重新压制。

### 6.3 隔离与输出位置

- `record` 强制使用独立实例（`CLABLINGS_INSTANCE=video`），忽略调用者环境里
  的值；Deploy/Reset/Destroy 只作用于这套实例，不会重置或销毁学习者正在使用
  的实验。
- 录制时的 reset 使用 `--no-git-reset`，不做 `git checkout`，避免改写
  `.git/index` 或丢弃学习者的未提交修改。
- 输出目录优先级：`--output-dir` > `$CLAB_VIDEO_ROOT` > 与 exercise 仓库同级的
  `vhs-video/<chapter>/<exercise>/`。目录自动创建。
- `record` 默认产出：`<exercise>.mp4`（无字幕原始视频）、`<exercise>.zh.srt`、
  `<exercise>.timeline.json`（场景时间线）。
- 新增 `clablings render <exercise-id>`：
  - 默认用现有 `demo.yaml` 的 caption + `timeline.json` 重新生成 SRT；
  - `--burn` 时再从原始 MP4 压制 `<exercise>-zh.mp4`；
  - 两种情况都不重新录制。`record` 成功后打印这条命令。

### 6.4 成片规格

- 1440x900，字体 16，Framerate 25，与旧版一致；
- 底部加 80px 字幕条，颜色默认从正片采样（`bar_color: auto`），与终端背景一致；仅描边，不画文字底框，不遮挡 TUI 状态栏；
- 右下角叠加 Graphviz 生成的拓扑小地图（420px 宽、88% 不透明度、细边框），
  抓包面板打开期间自动隐藏；`--no-minimap` 可关闭；
- 命名：`01_access.mp4`（无字幕）、`01_access.zh.srt`（字幕源）、
  `01_access-zh.mp4`（按需烧录）、`01_access.timeline.json`（重压依据）。

## 7. 目录结构

```text
vhs-video/
  01-vlan-trunk/
    vlan-overview.gif / .mp4 / .zh.srt / -zh.mp4
    run-demo.sh
    render-subtitled.sh
    01_access/
      01_access.mp4
      01_access-zh.mp4
      01_access.zh.srt
      manual/            # 旧手工素材，保留对照
  02-stp/
  ...
  README.md
```

- 现有 `vlan-overview.*` 移到 `01-vlan-trunk/`；
- 现有顶层 `01_access/` 手工素材移到 `01-vlan-trunk/01_access/manual/`；
- `vlan-linear-demo.*` 是 03_native 的旧试验品，移到 `01-vlan-trunk/03_native/` 或删除，由实现时决定；
- 顶层 README 改成“按章节索引”。

## 8. 第一版实施顺序

1. clab-tui：`session` / `input` / `screen`，退出清理会话，单测 + 手工验证。
2. clablings：runner 支持 `wait`、写时间线；record 计算 tape 最坏时长、裁片、
   生成 SRT、压制；新增 `render`；录制使用隔离实例和章节输出目录。
3. clab-exercises：重写 `01_access/demo.yaml`，带 caption；`lint` 校验 caption 长度和命令合法性。
4. vhs-video：目录迁移，录制 `01_access` 第一版。
5. 验收：无命令行片头、字幕对齐、ping 失败/成功可见、`--destroy` 清理干净。

## 9. 风险

- **会话就绪时序**：用 `wait` 轮询 `screen`，不用固定 sleep。
- **字幕漂移**：`crop` 同时是裁剪点和 SRT 零点；校准值固定 300ms，超过 1 秒偏差再调。
- **VHS 帧时间**：GIF 帧延迟与墙钟可能有小误差，按秒级场景可接受。
- **tape 截断**：按最坏时长录制，提前结束靠 `end` 事件裁尾。
- **权限与隔离**：`record` 的 prepare/demo 走 `--sudo`，使用 `CLABLINGS_INSTANCE=video`；
  非交互 sudo 不可用时显式报错，不静默降级。
- **依赖**：ffmpeg、VHS 0.12、Noto Sans CJK SC。
- **会话残留**：退出时显式 Close，录制后用 `docker ps` 验证。
- **字幕可读性**：lint 限制 5 字/秒，超长场景必须加 hold 或拆场景。
- **跨仓库写入**：默认写同级 `vhs-video`；找不到时要求显式 `--output-dir`，不写到 exercise 目录。

## 10. 验收标准

- 在 `01_access` 目录执行 `clablings record`，默认产出无字幕 MP4 + SRT + timeline，无需手工对时间码。
- 成片第一帧无 shell 命令，直接是 TUI。
- 字幕与场景一致：题目、失败、PVID 差异、修复、验证、成功。
- 只改字幕文字：`clablings render` 重新生成 SRT 即可，画面文件不变；
  `render --burn` 从原始 MP4 重压，不重新录制。
- `clablings --sudo demo --destroy` 后无残留容器和 `docker exec` 进程。
