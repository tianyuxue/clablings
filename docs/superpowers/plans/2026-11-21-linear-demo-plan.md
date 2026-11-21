# Linear Exercise Demo Implementation Plan

> **For agentic workers:** Use this plan task-by-task. The first phase is intentionally linear and VHS-backed.

**Goal:** Add a minimal semantic-control socket to `clab-tui` and a linear
`clablings` demo/record flow without changing exercise progress.

**Architecture:** `clab-tui` listens on a local Unix socket and translates
JSONL commands into existing Bubble Tea behavior. `clablings` prepares the
exercise, starts the TUI child, connects as controller, and runs a linear
demo. VHS remains the only recording backend.

**Spec:** `docs/superpowers/specs/2026-11-20-exercise-demo-system-design.md`

## Global Constraints

- Formal privileged entry point: `clablings --sudo demo/record`.
- clab-tui owns/listens on the socket; clablings connects.
- Default cleanup is keep; destroy is explicit.
- No PTY backend, TTS, runtime branching, or progress mutation.
- Existing debug/watch/--sudo and normal keyboard behavior remain compatible.

### Task 1: clab-tui socket protocol

**Files:** `internal/control/`, `cmd/clab-tui/root.go`, protocol tests.

- Define versioned JSONL request/response/event types.
- Implement optional `--control-socket PATH`.
- Listen with `0600`, send `hello`, clean up on exit.
- Support semantic `select`, `open`, `choose`, `tab`, and `input`.
- Test malformed requests, handshake, cleanup, and structured errors.

### Task 2: clab-tui semantic model commands

**Files:** `internal/tui/model.go`, `internal/tui/tabs/devtree.go`, tests.

- Route semantic commands through the same model paths as keyboard actions.
- Select nodes/interfaces by name, open existing action menus, switch tabs,
  and inject visible session input.
- Emit selection/menu/tab events and safe controller-disconnect behavior.

### Task 3: linear clablings demo runner

**Files:** `internal/demo/`, CLI demo/record commands, tests.

- Load a minimal versioned linear demo file.
- Reuse existing content, topology preparation, preflight, and lifecycle.
- Start clab-tui with a socket path and connect as JSONL controller.
- Add `demo` and `record`; do not modify progress state.
- Keep by default; honor explicit `--destroy`.

### Task 4: VHS backend

**Files:** `internal/demo/vhs.go`, tests.

- Compile a linear plan into a VHS tape.
- Launch the prepared demo in the inherited terminal.
- Generate raw video and a basic caption timeline.
- Test tape generation and command invocation with a fake VHS executable.

### Task 5: end-to-end validation

- Run both Go test suites.
- Run the linear demo with the real VLAN topology using `--keep`.
- Verify semantic selection reaches the intended node/interface and the TUI
  remains usable after the controller disconnects.
- Run `record`, inspect raw output, then separately verify `--destroy`.
