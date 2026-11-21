# clab-exercises 正式教学演示系统设计

**状态：待 Review**

## Review 修订（2026-11-21）

第一阶段采用以下收敛决策：

1. 正式入口使用 `clablings --sudo demo/record`；clablings 和 clab-tui
   默认使用相同的有效用户身份。
2. clab-tui 监听 Unix socket，clablings 作为 controller/client。clablings
   启动 TUI 子进程并连接它，不要求用户打开第二个终端。
3. `demo` 面向学习者展示线性 Scene；`record` 复用同一流程并挂载 VHS。
4. 第一阶段不实现 PTY backend、TTS、运行时事件分支或复杂恢复。
5. 默认保留实验，只有命令行 `--destroy` 显式销毁；失败时保留现场。

## 1. 背景与目标

`clab-exercises` 面向学习者提供真实的 containerlab 网络实验。当前：

- `clablings` 已经负责 exercise/chapter 解析、拓扑部署、状态持久化、题目初始化、验证和清理；
- `clab-tui` 已经能够浏览拓扑、操作节点、打开 Session、抓包、Trace 和查看日志；
- VHS 可以录制 TUI，但当前录制主要依赖固定按键、固定等待时间和外部 shell wrapper；
- 复杂实验的自动录制容易出现页面跳转过快、目标选择错误、字幕错位和环境清理不完整等问题。

本设计的目标是增加一套面向学习者的**正式教学演示能力**，让一个 exercise 可以声明一段可重复、可讲解、可录制的演示流程。

目标不是把 VHS 集成进 `clab-tui`，也不是重新实现 containerlab 生命周期管理，而是建立以下职责链：

```text
clab-exercises：描述教什么、怎么讲
clablings：准备实验、编排演示、管理生命周期
clab-tui：展示界面、执行交互、报告状态
VHS/PTy recorder：录制终端
FFmpeg/SRT/TTS：生成最终媒体
```

## 2. 目标

### 2.1 功能目标

1. 学习者可以从 exercise 直接启动一个正式演示：

   ```bash
   clablings demo 01-vlan-trunk/03_native
   ```

2. 演示可以按 Scene 展示：

   - 当前页面是什么；
   - 当前选择了哪个节点或接口；
   - 执行了什么操作；
   - 输入了什么命令或过滤表达式；
   - 结果出现在哪里；
   - 为什么这一步与当前网络概念有关。

3. 演示流程使用语义操作，而不是依赖视觉位置或固定次数的方向键。

4. 演示可以等待真实条件，例如：

   - topology ready；
   - session ready；
   - capture started；
   - packet count reached；
   - trace path visible；
   - ops log contains text。

5. 字幕、旁白和视频使用同一条事件时间线生成，避免字幕与真实画面错位。

6. 录制失败时能指出具体 Scene 和步骤，并支持重新运行或从 Scene 继续。

### 2.2 非目标

本项目不包含：

- 在 `clab-tui` 内实现 VHS、FFmpeg 或 TTS；
- 在 Demo Runner 内复制 containerlab deploy/destroy；
- 把普通交互模式改造成自动播放模式；
- 为所有 exercise 自动生成演示内容；
- 在第一阶段实现完整的实时终端渲染器；
- 强制每个 exercise 必须提供 demo；
- 将教学旁白硬编码进 Go 二进制。

## 3. 设计原则

### 3.1 生命周期单一归属

`clablings` 已经掌握 exercise 的 root、chapter、derived topology、lab instance 和状态文件。Demo 必须复用这些能力，不通过独立 shell 脚本重新部署实验。

### 3.2 教学意图与执行细节分离

`demo.yaml` 描述“展示什么”和“等待什么”，不描述：

- `Down 30`；
- VHS 的 `Sleep`；
- derived topology 文件名；
- containerlab 的内部容器名；
- 直接执行的 Docker 命令。

### 3.3 控制与呈现分离

一个操作包含两部分：

- 控制：选择节点、启动抓包、执行命令；
- 呈现：是否让观众看到页面切换、输入过程、菜单和结果，以及停留多久。

自动执行不等于快速跳过。关键导航和结果必须有可见的 Scene 节奏。

### 3.4 事件优先于固定时间

固定时间只用于演示节奏，例如结果展示 5 秒；不用于判断操作是否完成。完成条件必须尽可能使用 clab-tui 或实验状态事件。

### 3.5 后端可替换

演示编排不绑定 VHS：

- VHS backend：把 Demo 编译成 `.tape`；
- PTY backend：实时控制 PTY 并保存带时间戳的终端流；
- 后续可以增加截图或浏览器输出 backend。

## 4. 三仓库职责

## 4.1 clab-exercises

负责教学内容和演示声明：

```text
chapters/01-vlan-trunk/exercises/03_native/
├── exercise.yaml
├── README.md
├── demo.yaml
└── audio/
    ├── topology.zh.wav
    └── capture.zh.wav
```

`demo.yaml` 不是新的 exercise type。它是现有 exercise 的可选演示描述。

它可以引用：

- exercise 已有的 topology；
- exercise 已有的 files/reload；
- exercise 已有的节点和接口；
- exercise 已有的验证概念；
- 章节 concept/reading 中的教学术语。

它不应该直接依赖另一个仓库的内部 Go 类型。

## 4.2 clablings

负责：

- 读取和校验 `demo.yaml`；
- 解析 exercise 和 chapter；
- 运行 preflight；
- 准备 exercise 的初始状态；
- 复用现有 deploy/reload/reset/destroy；
- 解析 derived topology 和实例名称；
- 启动和管理 clab-tui；
- 驱动 Demo；
- 接收事件；
- 生成录制计划、字幕时间线和旁白时间线；
- 调用 VHS/PTy recorder；
- 按策略清理实验。

建议 Demo Runner 作为 `clablings` 的内部模块，例如：

```text
internal/demo/
├── loader.go
├── validate.go
├── runner.go
├── timeline.go
├── backend_vhs.go
└── backend_pty.go
```

不建议第一阶段创建一个与 `clablings` 平行的独立 Demo Runner 二进制。

## 4.3 clab-tui

负责：

- 终端 UI 渲染；
- 语义选择和页面操作；
- Session、Capture、Trace 等实际交互；
- 展示可见输入；
- 在 Demo mode 下显示 Scene 标识和操作提示；
- 输出结构化状态事件；
- 报告步骤失败和当前状态；
- 处理 `--sudo` 及正常权限模型。

不负责：

- exercise 文件解析；
- containerlab 生命周期；
- 字幕和旁白；
- VHS/FFmpeg；
- Demo 的教学文案。

## 5. 用户入口

### 5.1 学习者演示

```bash
clablings demo <exercise-id>
```

示例：

```bash
clablings demo 01-vlan-trunk/03_native
```

`demo` 是面向学习者的可见演示入口，不自动生成视频，重点展示页面切换、
可见输入、操作结果和 Scene 停留。

### 5.2 视频录制

```bash
clablings record 01-vlan-trunk/03_native
```

`record` 复用同一份 `demo.yaml` 和 Scene Runner，额外挂载 VHS backend，
生成原始视频和字幕。

### 5.3 主要选项

建议第一阶段支持：

```text
--root DIR             exercise library root
--demo FILE             覆盖默认 demo.yaml
--backend vhs            第一阶段唯一录制后端
--output DIR            输出目录
--subtitles LANG        生成字幕，例如 zh
--narration             启用旁白
--keep                  演示结束后保留实验
--destroy               演示结束后销毁实验
--scene ID              从指定 Scene 开始
--sudo                  由 clablings 本身提权
```

`--sudo` 的位置和行为应遵循现有 `clablings` 规则。`clab-tui --sudo` 只负责 TUI 进程自身的提权，不替代 `clablings` 对实验生命周期的权限管理。

### 5.4 运行策略

第一阶段不在 `demo.yaml` 中声明 cleanup policy。清理策略只由命令行决定：

```text
--keep/--destroy > 默认保留
```

演示失败时默认保留实验现场；批处理或 CI 必须显式传入 `--destroy`。

## 6. `demo.yaml` 设计

### 6.1 顶层结构

```yaml
version: 1
id: native-vlan-overview
title: Native VLAN 故障演示
exercise: 03_native

prepare:
  mode: exercise

scenes:
  - id: topology
    title: 认识 VLAN 拓扑
    ...

```

### 6.2 Scene 结构

```yaml
- id: capture
  title: 观察 trunk 流量
  purpose: 展示 VLAN 20 的报文如何穿过 trunk

  enter:
    - select:
        node: sw1
        interface: eth3
    - open: interface-actions
    - choose:
        action: packet-capture
    - choose-filter: all

  action:
    - start-capture

  input:
    - session:
        node: h2
        command: ping -c 3 -W 1 10.0.20.1
        reveal: true
        typing-speed: 45ms

  wait:
    - capture.packets >= 2

  caption:
    text: 在 trunk 链路上观察双向 ICMP 报文
    when: capture.started
    duration: 6s

  narration:
    text: 我们现在观察 sw1 到 sw2 的 trunk 链路，确认 VLAN 20 的报文能够双向通过。
    audio: audio/capture.zh.wav

  pacing:
    transition: 500ms
    result-hold: 5s
```

### 6.3 Scene 的阶段

每个 Scene 逻辑上分为：

```text
enter      进入页面、选择对象、打开菜单
explain    显示标题、字幕或旁白
action     执行真正的网络操作
wait       等待真实结果
hold       保持结果画面
exit       关闭 modal、切换到下一 Scene
```

所有阶段不一定都需要显式声明，但执行器必须保持这个生命周期模型。

### 6.4 可见输入

输入支持三种模式：

```yaml
reveal: true       # 逐字显示
reveal: instant    # 显示输入框和提交，但不逐字播放
reveal: false      # 后台执行，不展示
```

默认规则：

- 教学命令、BPF 表达式、Trace 表达式：`true`；
- 环境准备、密码、Token、清理命令：`false`；
- `reveal: false` 的敏感输入不得出现在事件日志、字幕和录制文件中。

### 6.5 语义动作

初始动作集合建议包括：

```text
show topology
select node
select interface
open node-actions
open interface-actions
choose action
start capture
stop capture
open session
type session command
switch tab
toggle help
start trace
change trace filter
wait condition
```

动作名称是稳定接口。具体快捷键可以变化，不应写进 `demo.yaml`。

## 7. clab-tui 控制接口

### 7.1 控制通道：Unix socket + JSONL

正式控制接口采用本地 Unix domain socket，消息格式采用 JSONL
(newline-delimited JSON)。

```text
终端输入 → clab-tui PTY
Demo Runner → Unix socket → clab-tui controller
clab-tui → Unix socket → Demo Runner events
```

不把 stdin/stdout 作为正式控制接口，因为：

- TUI 本身占用 stdin；
- Session 的 insert/raw mode 会与控制命令混淆；
- stdout 可能同时承载日志、终端输出和诊断信息；
- PTY recorder 需要独立观察和控制终端流。

stdin/stdout JSONL 可以作为后续测试或诊断模式，但不是第一阶段的公共
协议。第一阶段不监听 TCP。

### 7.2 Socket 生命周期

推荐由 `clablings` 创建临时运行目录并传入 socket 路径：

```bash
clab-tui --demo --control-socket /run/user/1000/clab-tui/demo.sock
```

约束：

1. socket 文件权限为 `0600`；
2. socket 只在 `--demo` 或明确的 `--control-socket` 模式创建；
3. clab-tui 启动后发送 `hello` 事件；
4. Demo Runner 完成握手后才能执行命令；
5. TUI 退出时删除 socket；
6. Runner 断开时，clab-tui 进入安全状态，不自动执行剩余动作；
7. 每个 Demo 使用独立 socket，不能复用旧 socket 文件。

### 7.3 命令示例

```json
{"id":"1","command":"select","node":"sw1","interface":"eth3"}
{"id":"2","command":"open","target":"interface-actions"}
{"id":"3","command":"choose","action":"packet-capture"}
{"id":"4","command":"capture.start","filter":"all"}
```

返回：

```json
{"id":"1","ok":true,"event":"selection.changed","node":"sw1","interface":"eth3"}
{"id":"2","ok":true,"event":"menu.opened","menu":"interface-actions"}
{"id":"4","ok":true,"event":"capture.started","node":"sw1","interface":"eth3"}
```

### 7.4 状态事件

事件必须包含：

- 单调递增或可关联的事件序号；
- event type；
- wall-clock 或 monotonic timestamp；
- scene/step ID；
- 相关 node/interface/session；
- 成功或失败信息。

示例：

```json
{
  "seq": 42,
  "event": "packets.visible",
  "scene": "capture",
  "node": "sw1",
  "interface": "eth3",
  "count": 4,
  "time": 17.32
}
```

### 7.5 Demo overlay

Demo mode 可以显示不影响普通模式的提示：

```text
Demo 3/6 · sw1:eth3 · Packet Capture
```

该 overlay 应：

- 默认只在 Demo mode 出现；
- 可关闭；
- 不覆盖核心输出；
- 不参与业务状态判断；
- 不替代视频字幕。

## 8. 生命周期与复用现有 clablings

### 8.1 准备流程

`clablings demo` 应复用现有 exercise 流程：

1. 解析 root、chapter 和 exercise；
2. 执行 preflight；
3. 确定当前 lab instance；
4. 按 exercise 类型执行已有 prepare/reload/files；
5. 生成或定位 derived topology；
6. 验证节点和镜像状态；
7. 启动 clab-tui Demo mode。

Demo Runner 不应直接调用 `docker run` 或自行计算 container 名称。

### 8.2 清理流程

清理动作分三类：

```text
TUI cleanup：关闭 capture、session、trace
Exercise cleanup：恢复题目运行态
Lab cleanup：destroy containerlab instance
```

三者必须由各自拥有者负责：

- clab-tui 负责 TUI 内部资源；
- clablings 负责 exercise/lab；
- demo.yaml 只能声明策略，不能直接实现清理细节。

### 8.3 现有 debug 的关系

`clablings debug` 继续提供“打开当前章节 TUI”的快速入口。

`clablings demo` 是更高层的正式教学入口，负责：

- 找到 exercise 关联的 demo；
- 准备运行态；
- 驱动 Scene；
- 录制和生成媒体。

二者不应合并成一个含义模糊的命令。

## 9. 录制后端

## 9.1 VHS backend

第一阶段默认实现：

```text
demo.yaml
  ↓
生成 .tape
  ↓
vhs .tape
  ↓
原始 GIF/MP4
```

优点：

- 复用现有 VHS；
- 输出样式稳定；
- 实现成本低；
- 适合产品介绍和确定性较高的 Scene。

限制：

- VHS tape 是静态脚本；
- 真实事件只能通过预设等待或生成的节奏近似；
- 复杂实验的实时分支能力有限。

## 9.2 PTY backend

第二阶段支持：

```text
Demo Runner
  ↓
PTY master/slave
  ↓
clab-tui
  ↓
带时间戳的终端 transcript/asciicast
  ↓
成熟终端渲染器
```

Demo Runner 只负责 PTY 编排和事件时间线，不实现 ANSI 终端模拟器或视频渲染器。

PTY backend 适合：

- 等待真实 capture/trace 结果；
- 多 Session 交互；
- 根据失败状态选择分支；
- 复杂 exercise 的正式教学演示。

## 9.3 后端一致性

两个 backend 必须消费同一份 Scene 模型和同一套语义动作。不同之处只有：

- 如何驱动 clab-tui；
- 如何记录终端；
- 如何获得实际时间线。

## 10. 字幕、旁白和时间线

### 10.1 事件时间线

Runner 统一生成：

```text
events.jsonl
timeline.json
demo.zh.srt
demo.zh.ass
```

时间线的来源优先级：

1. 真实 clab-tui 事件；
2. Runner 控制命令完成事件；
3. Scene 中的 pacing/hold；
4. 固定时间兜底。

### 10.2 字幕

Scene 可以声明：

```yaml
caption:
  text: ...
  when: capture.started
  duration: 6s
```

字幕生成器负责：

- 生成 SRT/ASS；
- 检查重叠和空洞；
- 检查字幕是否超出画面宽度；
- 支持语言选择；
- 不把字幕永久写入原始视频。

### 10.3 旁白

支持：

```yaml
narration:
  audio: audio/capture.zh.wav
```

或：

```yaml
narration:
  text: ...
  voice: zh-CN
```

TTS 不属于 `clab-tui`。它是媒体后处理阶段的可选 provider。

## 11. 错误处理和恢复

每个 Scene/step 必须有：

- timeout；
- 可观测的失败事件；
- 是否允许 retry；
- 是否允许 skip；
- 失败后是否保留实验。

失败输出示例：

```text
Demo failed
Scene: capture
Step: wait packets.visible >= 2
Actual: 0 packets after 20s

[r] retry scene
[s] skip scene
[q] stop and keep lab
```

默认策略：

- 录制模式遇到失败：停止并保留实验；
- 学习者观看模式遇到失败：显示解释并允许重试；
- CI 模式：返回非零退出码并执行明确的清理策略。

## 12. 安全和权限

1. Demo 文件中的命令属于可执行内容，必须经过内容 lint。
2. 不允许将密码、Token 和私钥写入 `demo.yaml`。
3. `reveal: false` 的输入不能进入 transcript、字幕或日志。
4. 本地控制通道使用 Unix socket，限制文件权限。
5. 默认不监听 TCP。
6. `--sudo` 必须沿用现有 clablings 和 clab-tui 权限语义。
7. 清理失败必须明确报告残留 lab/container。
8. Demo 输出目录不能自动覆盖用户已有文件，除非显式指定。

## 13. 校验规则

`clablings lint` 后续应检查：

- `demo.yaml` schema；
- Scene ID 唯一；
- 引用的 node/interface 存在于 topology；
- 引用的 action 合法；
- wait event 合法；
- caption/narration 至少有一种内容；
- `audio` 文件存在；
- `reveal: true` 的输入不包含明显敏感字段；
- Scene 至少包含一个可见结果或 hold；
- demo 引用的 exercise/chapter 一致。

## 14. 测试策略

### 14.1 clablings 单元测试

- demo.yaml 解析；
- schema 校验；
- scene 顺序；
- action 编译；
- 字幕时间线生成；
- 清理策略；
- `--scene` 起始位置；
- 错误重试策略。

### 14.2 clab-tui 单元/UI 测试

- 语义选择 node/interface；
- 语义打开菜单；
- 控制命令返回事件；
- Session 可见输入；
- Capture/Trace 状态事件；
- Demo overlay；
- 控制通道断开后的安全退出。

### 14.3 集成测试

使用一个小型 Linux topology 验证：

1. `clablings demo --no-record` 能完成；
2. Scene 能选择真实节点；
3. Session 命令能产生预期输出；
4. Capture 事件和 packet wait 能完成；
5. `--destroy` 能清理；
6. 失败时 `--keep` 保留现场。

### 14.4 录制金样

对固定 demo 保留：

- 事件 timeline；
- 字幕文件；
- 关键帧或文本 transcript；
- 视频只在需要时更新。

不建议把完整 GIF 作为唯一回归依据，因为字体和浏览器渲染可能造成无关差异。

## 15. 分阶段实施

### Phase 1：内容和编排基础

- 增加 `demo.yaml` schema；
- `clablings demo --no-record`；
- 复用现有 exercise lifecycle；
- 实现 scene、语义动作和 hold；
- 使用 clab-tui 现有启动能力。

### Phase 2：clab-tui Demo API

- 语义选择；
- 语义菜单动作；
- JSONL/Unix socket 控制；
- 状态事件；
- 可见输入；
- Demo overlay。

### Phase 3：VHS 和字幕

- Demo → VHS tape 编译；
- Scene timeline；
- SRT/ASS 生成；
- FFmpeg 合成；
- 中文旁白支持。

### Phase 4：复杂实验支持

- PTY backend；
- 真实事件驱动等待；
- 多 Session；
- Trace/capture 分支；
- Scene retry/resume；
- 正式课程级旁白和多语言字幕。

## 16. 待 Review 决策

以下问题需要在实现前确定：

1. `demo.yaml` 放在 exercise 目录，还是允许 chapter 级共享 demo？
2. `clablings demo` 默认保留 lab，还是默认 destroy？
3. 第一阶段是否只实现 VHS backend？
4. clab-tui 控制协议采用 Unix socket + JSONL；stdin/stdout 仅作为后续测试/诊断选项。
5. Demo overlay 是否默认启用？
6. 字幕和旁白是否允许作为 exercise 内容提交到仓库？
7. 是否需要 `--no-record` 作为学习者本地的主要使用模式？
8. Scene 失败时是否允许学习者跳过，而录制模式必须停止？
9. 是否允许 demo 复用 exercise 的 `reload`，还是必须单独声明演示前置状态？
10. 录制生成的 MP4/GIF 是否进入仓库，还是只提交 `demo.yaml` 和媒体源文件？

## 17. 结论

正式教学演示不应成为第三套独立的网络实验生命周期系统。

正确的归属是：

```text
clab-exercises：内容和演示场景
clablings：生命周期和 Demo 编排
clab-tui：可控、可观察的教学界面
录制后端：终端记录
媒体工具链：字幕、旁白和视频
```

第一阶段应优先实现 `clablings demo --no-record` 和最小 `demo.yaml`，先证明真实 exercise 可以被按 Scene 稳定演示，再接入 VHS 和媒体生成。
