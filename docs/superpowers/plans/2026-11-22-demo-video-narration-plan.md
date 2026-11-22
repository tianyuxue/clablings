# 教学视频第一版（01_access 修复实录）实施计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 让 `clablings record` 从 `01_access` 生成一段无命令行片头、带中文字幕的排错实录，并支持只改字幕不重录。

**Architecture:** `clab-tui` 增加会话级语义控制（聚焦、输入、读屏）；`clablings` 在 demo 场景中记录真实时间线，录制后用时间线裁片并生成 SRT；字幕与视频分离，烧录按需。录制使用隔离实例，产物写入同级 `vhs-video/<chapter>/<exercise>/`。

**Tech Stack:** Go 1.25、Bubble Tea、VHS 0.12、FFmpeg、containerlab。

**Spec:** `docs/superpowers/specs/2026-11-22-demo-video-narration-design.md`

## Global Constraints

- 正式入口：`clablings record [exercise-id]`，从 exercise 目录可省略 ID。
- 录制使用 `CLABLINGS_INSTANCE=video`，不得触碰学习者当前实验。
- `record` 默认只产出无字幕 MP4、SRT、timeline.json；烧录用 `render --burn`。
- 成片第一帧必须是 TUI，不出现 demo/record 命令。
- 演示不得写 `.clablings_state.json`。
- 字幕每场景一段，阅读速度上限 5 字/秒。
- 视频规格：1440x900、字号 16、25fps、底部 120px 字幕条。

## Review Focus

- shell 未就绪就发命令：`wait` 必须真的等待，不能靠固定 sleep；否则命令会被吞。
- 退出后遗留 `docker exec`：`quit` 和 `q` 都必须关闭会话，录制后用 `docker ps` 复查。
- VHS 提前结束：tape 按最坏时长录制，片尾用 `end` 事件裁掉。
- 字幕错位：裁剪点与 SRT 零点必须是同一个 `crop`。
- 写错目录/覆盖文件：输出目录解析失败必须报错，不得回退到 exercise 目录。

---

### Task 1: clab-tui 会话聚焦、输入与读屏

**Worktree:** `/home/jty/codes/clab-worktrees/clab-tui-demo-control-socket`

**Files:**
- Modify: `internal/tui/tabs/sessions.go`
- Test: `internal/tui/tabs/sessions_test.go`

**Interfaces:**
- Produces:
  - `func (m *SessionModel) Focus(name string) bool`
  - `func (m *SessionModel) SendActive(data []byte) bool`
  - `func (m *SessionModel) ScreenText() string`

- [ ] **Step 1: 写失败测试**

在 `sessions_test.go` 追加：

```go
type nopWriteCloser struct{ buf bytes.Buffer }

func (n *nopWriteCloser) Write(p []byte) (int, error) { return n.buf.Write(p) }
func (n *nopWriteCloser) Close() error                { return nil }

func TestSessionModelFocusAndSendActive(t *testing.T) {
	in := &nopWriteCloser{}
	m := NewSessionModel()
	m.SetSize(80, 20)
	m.AddSession(&engine.SessionHandle{ID: "1", NodeName: "h1", Stdin: in})
	m.AddSession(&engine.SessionHandle{ID: "2", NodeName: "sw1", Stdin: &nopWriteCloser{}})

	if !m.Focus("h1") {
		t.Fatal("expected focus h1")
	}
	if !m.SendActive([]byte("ping -c 2 10.0.10.2\n")) {
		t.Fatal("expected send")
	}
	if got := in.buf.String(); got != "ping -c 2 10.0.10.2\n" {
		t.Fatalf("stdin = %q", got)
	}
	if m.Focus("nope") {
		t.Fatal("expected focus miss")
	}
}

func TestSessionModelScreenText(t *testing.T) {
	m := NewSessionModel()
	m.SetSize(40, 10)
	m.AddSession(&engine.SessionHandle{ID: "1", NodeName: "h1", Stdin: &nopWriteCloser{}})
	m.Feed("1", []byte("2 packets transmitted, 0 received\r\n"))

	if got := m.ScreenText(); !strings.Contains(got, "2 packets transmitted") {
		t.Fatalf("screen = %q", got)
	}
}
```

若测试文件未导入 `bytes`、`strings`、`engine`，补齐。

- [ ] **Step 2: 运行确认失败**

Run: `go test ./internal/tui/tabs -run 'TestSessionModelFocusAndSendActive|TestSessionModelScreenText' -v`
Expected: FAIL with `undefined: Focus` / `undefined: ScreenText`.

- [ ] **Step 3: 实现**

在 `sessions.go` 增加：

```go
func (m *SessionModel) Focus(name string) bool
func (m *SessionModel) SendActive(data []byte) bool
func (m *SessionModel) ScreenText() string
```

- `Focus` 按 `Handle.NodeName`，为空时按 `Handle.DisplayName()` 匹配；命中后设置 `active` 和 `SessionInsert`。
- `SendActive` 写 `Active().Handle.Stdin`；无会话或写失败返回 false。
- `ScreenText` 用 `term.Size()` 取 rows/cols，逐行 `term.View().Cell(x, y)` 取 `Glyph.Char`，空字符补空格，行尾 `TrimRight`，行间 `\n`。

- [ ] **Step 4: 运行确认通过**

Run: `go test ./internal/tui/tabs -run 'TestSessionModelFocusAndSendActive|TestSessionModelScreenText' -v`
Expected: PASS.

- [ ] **Step 5: 提交**

```bash
git add internal/tui/tabs/sessions.go internal/tui/tabs/sessions_test.go
git commit -m "feat: add session focus, input and screen text"
```

---

### Task 2: clab-tui 控制命令与退出清理

**Worktree:** 同上

**Files:**
- Modify: `internal/control/protocol.go`
- Modify: `internal/tui/control.go`
- Modify: `internal/tui/model.go`
- Test: `internal/tui/control_test.go`（新建）
- Test: `internal/control/protocol_test.go`

**Interfaces:**
- Consumes: Task 1 的 `Focus`、`SendActive`、`ScreenText`。
- Produces:
  - `Response.Text string`（`json:"text,omitempty"`）
  - 命令 `session`（`node`）、`input`（`text`）、`screen`
  - `func (m *Model) CloseSessions()`

- [ ] **Step 1: 写失败测试**

`internal/control/protocol_test.go` 追加：

```go
func TestResponseCarriesScreenText(t *testing.T) {
	var got Response
	data := []byte(`{"version":1,"id":"1","ok":true,"text":"2 packets transmitted"}` + "\n")
	if err := ReadJSONL(bytes.NewReader(data), &got); err != nil {
		t.Fatal(err)
	}
	if got.Text != "2 packets transmitted" {
		t.Fatalf("text = %q", got.Text)
	}
}
```

新建 `internal/tui/control_test.go`，用最小 Model 调用 `handleControl`：

```go
func TestControlSessionInputAndScreen(t *testing.T) {
	in := &nopWriteCloser{}
	m := New(/* 用现有测试构造方式，engine 可为 nil */)
	m.sessionModel.SetSize(40, 10)
	m.sessionModel.AddSession(&engine.SessionHandle{ID: "1", NodeName: "h1", Stdin: in})

	resp, _ := m.handleControl(control.Request{Version: 1, ID: "1", Command: "session", Node: "h1"})
	if resp.Error != nil {
		t.Fatalf("session: %#v", resp.Error)
	}
	resp, _ = m.handleControl(control.Request{Version: 1, ID: "2", Command: "input", Text: "ping\n"})
	if resp.Error != nil || in.buf.String() != "ping\n" {
		t.Fatalf("input: %#v %q", resp.Error, in.buf.String())
	}
	m.sessionModel.Feed("1", []byte("100% packet loss\r\n"))
	resp, _ = m.handleControl(control.Request{Version: 1, ID: "3", Command: "screen"})
	if resp.Error != nil || !strings.Contains(resp.Text, "100% packet loss") {
		t.Fatalf("screen: %#v %q", resp.Error, resp.Text)
	}
}
```

`nopWriteCloser` 可定义在 `control_test.go` 内；`New` 的构造按 `model_test.go` 现有 helper，允许 engine 为 nil。

- [ ] **Step 2: 运行确认失败**

Run: `go test ./internal/control ./internal/tui -run 'TestResponseCarriesScreenText|TestControlSessionInputAndScreen' -v`
Expected: FAIL `Response.Text` 未定义 / `unknown_command`.

- [ ] **Step 3: 实现**

- `Response` 增加 `Text string`。
- `handleControl` 增加：
  - `session`：`if !m.sessionModel.Focus(req.Node) { fail("not_found", ...) }`，切 `tabSessions`，发 `session.selected`。
  - `input`：要求有会话，`SendActive([]byte(req.Text))`，失败返回 `session_unavailable`。
  - `screen`：返回 `Response{OK:true, Text: m.sessionModel.ScreenText()}`。
- `Model.CloseSessions()` 遍历 `m.sessionModel.Sessions()`，调用 `Handle.Close`（非 nil），随后清空模型。
- `quit` 命令、`q` 退出路径在 `tea.Quit` 前调用 `CloseSessions`。

- [ ] **Step 4: 运行确认通过**

Run: `go test ./internal/control ./internal/tui -count=1`
Expected: PASS.

- [ ] **Step 5: 手工验证**

```bash
go build -o /tmp/opencode/clab-tui-demo ./cmd/clab-tui
```
在 tmux 里启动 TUI + socket，执行 `select/open/choose ssh/session/input/screen/quit`，退出后 `docker ps` 无残留 `docker exec`。

- [ ] **Step 6: 提交**

```bash
git add internal/control internal/tui
git commit -m "feat: add session control commands and cleanup"
```

---

### Task 3: clablings 场景 caption、wait 与读屏客户端

**Worktree:** `/home/jty/codes/clab-worktrees/clablings-demo-linear`

**Files:**
- Modify: `internal/demo/types.go`
- Modify: `internal/demo/runner.go`
- Modify: `internal/demo/client.go`
- Test: `internal/demo/types_test.go`（新建）
- Test: `internal/demo/client_test.go`（新建）

**Interfaces:**
- Consumes: Task 2 的 `session` / `input` / `screen`。
- Produces:
  - `Scene.Caption string`（`yaml:"caption"`）
  - `Step.Timeout string`（`yaml:"timeout"`）
  - `func (c *Client) Screen() (string, error)`
  - `func (c *Client) WaitScreen(needle string, timeout time.Duration) error`
  - `func Validate(p Plan) error`

- [ ] **Step 1: 写失败测试**

`internal/demo/types_test.go`：

```go
func TestLoadRejectsUnknownCommand(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "demo.yaml")
	os.WriteFile(path, []byte("version: 1\nscenes:\n  - id: a\n    caption: 题目\n    steps:\n      - command: explode\n"), 0o644)
	if _, err := Load(path); err == nil || !strings.Contains(err.Error(), "unsupported command") {
		t.Fatalf("err = %v", err)
	}
}

func TestLoadAcceptsWaitAndCaption(t *testing.T) {
	plan := Plan{Version: 1, Scenes: []Scene{{ID: "a", Caption: "题目", Steps: []Step{{Command: "wait", Text: "ok", Timeout: "2s"}}}}}
	if err := Validate(plan); err != nil {
		t.Fatal(err)
	}
}
```

`internal/demo/client_test.go` 用 `net.Pipe` 起一个假服务端，先写 hello，收到 `screen` 请求后回 `{"ok":true,"text":"2 packets transmitted"}`，断言 `WaitScreen` 成功、超时失败。

- [ ] **Step 2: 运行确认失败**

Run: `go test ./internal/demo -run 'TestLoad|TestWaitScreen' -v`
Expected: FAIL `Caption`/`Timeout`/`Validate` 未定义。

- [ ] **Step 3: 实现**

- `Scene` 增加 `Caption`；`Step` 增加 `Timeout`。
- `Validate(plan)`：
  - 允许命令：`select`、`open`、`choose`、`tab`、`close`、`input`、`session`、`wait`、`quit`。
  - `wait` 必须有 `text` 和合法 `timeout`（默认 `5s`）。
  - `caption` 非空；阅读速度 `runeCount(caption)/hold <= 5`，超限报错。
- `Load` 解析后调用 `Validate`。
- `Client.Screen()` 发 `Request{Command:"screen"}`，返回 `Response.Text`；沿用现有 15s 读超时。
- `WaitScreen` 每 100ms 调 `Screen()`，命中返回，超时返回错误。

- [ ] **Step 4: 运行确认通过**

Run: `go test ./internal/demo -count=1`
Expected: PASS.

- [ ] **Step 5: 提交**

```bash
git add internal/demo
git commit -m "feat: add captions, wait steps and screen polling"
```

---

### Task 4: 时间线与 SRT

**Worktree:** 同上

**Files:**
- Create: `internal/demo/timeline.go`
- Create: `internal/demo/srt.go`
- Test: `internal/demo/timeline_test.go`
- Test: `internal/demo/srt_test.go`

**Interfaces:**
- Produces:
  - `type Timeline struct { Ready time.Time; Scenes []SceneTiming }`
  - `type SceneTiming struct { ID, Caption string; Start, End time.Time }`
  - `func (t *Timeline) MarkReady(at time.Time)`
  - `func (t *Timeline) StartScene(id, caption string, at time.Time)`
  - `func (t *Timeline) EndScene(id string, at time.Time)`
  - `func SaveTimeline(path string, t *Timeline) error`
  - `func LoadTimeline(path string) (*Timeline, error)`
  - `func BuildSRT(plan Plan, t *Timeline, crop time.Time) string`

- [ ] **Step 1: 写失败测试**

`timeline_test.go`：构造 timeline，`SaveTimeline` 后 `LoadTimeline` 相等（时间用 `UTC().Truncate(time.Millisecond)`）。

`srt_test.go`：

```go
func TestBuildSRTRebasesToCrop(t *testing.T) {
	base := time.Date(2026, 11, 22, 20, 0, 0, 0, time.UTC)
	plan := Plan{Scenes: []Scene{
		{ID: "a", Caption: "第一段", Hold: "3s"},
		{ID: "b", Caption: "第二段", Hold: "2s"},
	}}
	tl := &Timeline{Ready: base, Scenes: []SceneTiming{
		{ID: "a", Caption: "第一段", Start: base, End: base.Add(3 * time.Second)},
		{ID: "b", Caption: "第二段", Start: base.Add(3 * time.Second), End: base.Add(5 * time.Second)},
	}}
	got := BuildSRT(plan, tl, base.Add(-500*time.Millisecond))
	want := "1\n00:00:00,500 --> 00:00:03,500\n第一段\n\n2\n00:00:03,500 --> 00:00:05,500\n第二段\n\n"
	if got != want {
		t.Fatalf("srt:\n%s", got)
	}
}
```

- [ ] **Step 2: 运行确认失败**

Run: `go test ./internal/demo -run 'TestTimeline|TestBuildSRT' -v`
Expected: FAIL 类型/函数未定义。

- [ ] **Step 3: 实现**

- `Timeline` JSON 字段：`ready`、`scenes[{id,caption,start,end}]`，时间 RFC3339Nano。
- `BuildSRT`：以 `crop` 为 0 点，`start/end` 转毫秒并 clamp 到 0；序号从 1；`HH:MM:SS,mmm`；段间空行。
- 跳过 caption 为空或 `end <= start` 的段。

- [ ] **Step 4: 运行确认通过**

Run: `go test ./internal/demo -count=1`
Expected: PASS.

- [ ] **Step 5: 提交**

```bash
git add internal/demo
git commit -m "feat: add scene timeline and SRT generation"
```

---

### Task 5: runner 接入时间线与 wait

**Worktree:** 同上

**Files:**
- Modify: `internal/demo/runner.go`
- Test: `internal/demo/runner_test.go`（用假 TUI 脚本）

**Interfaces:**
- Consumes: Task 3 的 `WaitScreen`，Task 4 的 `Timeline`。
- Produces: `CLABLINGS_DEMO_TIMELINE` 环境变量；`Runner.TimelinePath string`。

- [ ] **Step 1: 写失败测试**

用 shell 脚本冒充 clab-tui：启动后创建 socket，读 JSONL，对 `screen` 回固定文本，对 `quit` 退出。启动 `Runner.Run`，设置 `TimelinePath`，断言生成文件里 `ready` 与两个场景的 `start/end` 存在且顺序正确。

- [ ] **Step 2: 运行确认失败**

Run: `go test ./internal/demo -run TestRunnerWritesTimeline -v`
Expected: FAIL（无 timeline 文件）。

- [ ] **Step 3: 实现**

- `Runner` 增加 `TimelinePath string`；为空时读 `CLABLINGS_DEMO_TIMELINE`。
- 收到 `topology.ready` 后 `MarkReady(now)`。
- 每个场景第一个步骤前 `StartScene(scene.ID, scene.Caption, now)`。
- `wait` 步骤：`client.WaitScreen(step.Text, timeout)`，不发送协议命令。
- 场景 `hold` 后 `EndScene`。
- 所有场景结束 `SaveTimeline`。

- [ ] **Step 4: 运行确认通过**

Run: `go test ./internal/demo -count=1`
Expected: PASS.

- [ ] **Step 5: 提交**

```bash
git add internal/demo
git commit -m "feat: record demo timeline and wait steps"
```

---

### Task 6: record 流水线与 render

**Worktree:** 同上

**Files:**
- Create: `internal/demo/video.go`
- Modify: `internal/demo/tape.go`
- Modify: `internal/cli/demo.go`
- Modify: `internal/cli/root.go`
- Test: `internal/demo/video_test.go`
- Test: `internal/cli/demo_test.go`

**Interfaces:**
- Produces:
  - `func MaxTapeDuration(p Plan) time.Duration`
  - `func EncodeSegment(raw, out string, start, end time.Duration) error`
  - `func BurnSubtitles(raw, srt, out string) error`
  - `func resolveVideoDir(explicit, exerciseDir string) (string, error)`
  - `var runFFmpeg = func(args ...string) error`（测试注入）
  - CLI `record` 新参数 `--output-dir`、`--burn`
  - 新命令 `render <exercise-id>`，参数 `--burn`、`--output-dir`

- [ ] **Step 1: 写失败测试**

`video_test.go`：用可注入的 `runFFmpeg` 函数变量，断言 `EncodeSegment` 生成的参数包含 `-ss`、`-to`、`libx264`、`+faststart`；`BurnSubtitles` 包含 `subtitles=` 和 `pad=`。

`demo_test.go` 追加：

```go
func TestVideoDirDefaultsToSibling(t *testing.T) {
	root := t.TempDir()
	exDir := filepath.Join(root, "clab-exercises", "ch", "ex")
	os.MkdirAll(exDir, 0o755)
	video := filepath.Join(root, "vhs-video")
	os.MkdirAll(video, 0o755)

	got, err := resolveVideoDir("", exDir)
	if err != nil || got != filepath.Join(video, "ch", "ex") {
		t.Fatalf("got %q, err %v", got, err)
	}
	if _, err := resolveVideoDir("", t.TempDir()); err == nil {
		t.Fatal("expected error without vhs-video and --output-dir")
	}
}
```

- [ ] **Step 2: 运行确认失败**

Run: `go test ./internal/demo ./internal/cli -run 'TestEncodeSegment|TestVideoDirDefaultsToSibling' -v`
Expected: FAIL 未定义。

- [ ] **Step 3: 实现**

- `video.go`：封装 ffmpeg；`EncodeSegment` 从 raw 截取 `[start,end]` 并转 MP4；`BurnSubtitles` 用 `pad=iw:ih+120:0:0:black` + `subtitles=...:force_style=...`。
- `tape.go`：`MaxTapeDuration` = `Σ(hold) + Σ(wait timeout) + 2s×步骤数 + 10s`；`WriteTape` 使用它；`Output` 改为 `.mp4`。
- `record`：
  1. prepare（隔离实例）；
  2. `t0 := time.Now()` 前启动 VHS；
  3. 读取 timeline；`crop := ready.Sub(t0) + 300ms`，clamp ≥0；`end := 最后场景 End - t0`；
  4. 原始 MP4 写到输出目录的 `.raw.mp4`，`EncodeSegment` 产出 `<exercise>.mp4`；
  5. `BuildSRT` 写 `<exercise>.zh.srt`；timeline 复制为 `<exercise>.timeline.json`；
  6. `--burn` 时 `BurnSubtitles` 产出 `<exercise>-zh.mp4`；
  7. `--destroy` 在 VHS 结束后执行。
- 输出目录：`--output-dir` > `$CLAB_VIDEO_ROOT` > 同级 `vhs-video/<chapter>/<exercise>`；找不到报错。
- 录制前设置 `CLABLINGS_INSTANCE=video`（prepare 与 tape 命令都带）。
- `render`：读 `demo.yaml` + `.timeline.json` 重生成 SRT；`--burn` 时重压；不录制。

- [ ] **Step 4: 运行确认通过**

Run: `go test ./internal/demo ./internal/cli -count=1`
Expected: PASS.

- [ ] **Step 5: 提交**

```bash
git add internal/demo internal/cli
git commit -m "feat: record videos with timeline, srt and render"
```

---

### Task 7: 01_access 场景与 lint

**Repos:** `clab-exercises` 分支 `demo-01-access`；`clablings` 同上

**Files:**
- Modify: `chapters/01-vlan-trunk/exercises/01_access/demo.yaml`
- Modify: `internal/cli/lint.go`
- Test: `internal/cli/lint_test.go`

**Interfaces:**
- Consumes: Task 3 的 `Validate`。
- Produces: lint 在 exercise 存在 `demo.yaml` 时调用 `demo.Load` 并聚合错误。

- [ ] **Step 1: 写失败测试**

`lint_test.go` 增加一个临时章节，exercise 带非法 `demo.yaml`（未知命令），断言 `lint` 返回包含 `demo.yaml` 的错误。

- [ ] **Step 2: 运行确认失败**

Run: `go test ./internal/cli -run TestLintRejectsBadDemo -v`
Expected: FAIL（lint 未检查 demo.yaml）。

- [ ] **Step 3: 实现**

- `lint` 遍历 exercise，若存在 `demo.yaml` 则 `demo.Load`，错误加上 exercise 路径前缀。
- 重写 `01_access/demo.yaml` 为第一版 7 个场景，caption 使用讲稿 S1–S6 的改写，示例：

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
  - id: ping-fail
    caption: |
      地址正常，接口也是 UP。
      第一次 ping 没有回应。
    hold: 4s
    steps:
      - command: close
      - command: select
        node: h1
      - command: open
        target: node-actions
      - command: choose
        action: ssh
      - command: wait
        text: "#"
        timeout: 5s
      - command: input
        text: "ping -c 2 -W 1 10.0.10.2\n"
```

后续场景按设计文档 §4.2：`inspect`、`fix`、`verify`、`ping-ok`、`end`。

- [ ] **Step 4: 运行确认通过**

```bash
cd /home/jty/codes/clab-worktrees/clablings-demo-linear
go run ./cmd/clablings lint --root /home/jty/codes/clab/clab-exercises
```
Expected: lint 通过，caption 长度检查无报错。

- [ ] **Step 5: 提交**

```bash
cd /home/jty/codes/clab/clab-exercises
git add chapters/01-vlan-trunk/exercises/01_access/demo.yaml
git commit -m "Add 01_access narration scenes"

cd /home/jty/codes/clab-worktrees/clablings-demo-linear
git add internal/cli/lint.go internal/cli/lint_test.go
git commit -m "feat: lint exercise demo scenes"
```

---

### Task 8: vhs-video 目录迁移与成片验收

**Repo:** `/home/jty/codes/clab/vhs-video`

**Files:**
- Move: `vlan-overview.*`、`run-demo.sh`、`render-subtitled.sh` → `01-vlan-trunk/`
- Move: `01_access/`（手工素材）→ `01-vlan-trunk/01_access/manual/`
- Move: `vlan-linear-demo.*` → `01-vlan-trunk/03_native/`（或删除）
- Modify: `README.md`
- Create: `01-vlan-trunk/01_access/01_access.mp4`、`.zh.srt`、`.timeline.json`

- [ ] **Step 1: 迁移目录并修正脚本路径**

更新 README 为章节索引；脚本内的相对路径按新位置调整。

- [ ] **Step 2: 录制**

```bash
cd /home/jty/codes/clab/clab-exercises/chapters/01-vlan-trunk/exercises/01_access
clablings record --output-dir /home/jty/codes/clab/vhs-video/01-vlan-trunk/01_access
```

- [ ] **Step 3: 验收**

- `ffprobe` 时长 ≈ 场景总时长；
- 抽首帧确认第一帧是 TUI，无 shell；
- 抽 `ping-fail`、`fix`、`ping-ok` 帧，确认失败/成功输出可见；
- SRT 与场景一致，`render` 改一段字后重新生成 SRT 不改视频；
- `docker ps` 无 `video` 实例残留（`--destroy` 时）；无遗留 `docker exec`。

- [ ] **Step 4: 提交**

```bash
git add -A
git commit -m "Reorganize videos by chapter and add 01_access fix cut"
```
