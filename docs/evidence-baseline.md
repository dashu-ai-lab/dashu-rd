# 开发线基线与可复验证据

变更 ID：`dashu-rd-dev`；工程：`dashu-rd`；模块名 `dashu-rd`，`go.mod` 冻结 `go 1.24.0`。本机存在两套 Go 工具链：`/opt/homebrew/bin/go` 为 `go1.27.5 darwin/arm64`（本文件交付侧登记口径），`/usr/local/go/bin/go` 为 `go1.23.1 darwin/amd64`，在 `GOTOOLCHAIN=auto` 且 `go.mod` 要求 `go 1.24.0` 时自动切到 `go1.24.0 darwin/amd64`。归档前复核（2026-12-31 07:43）在 `go1.24.0 darwin/amd64` 下复跑 `go test ./... -count=1`、`go vet ./...`、`go test -race ./... -count=1` 与 `gofmt -l .` 全部通过（12 个包、0 条 `--- SKIP`）；该结果只覆盖 amd64 工具链，不冒充 arm64 原生的 `go1.24.0` 同条件复测，也不提级证据等级。本文件只登记开发线证据，按「模拟／真实组件集成／隔离端到端／正式验收」四级标注；不作责任域联签、契约冻结、真实联验或生产放行证据。

## 1. 开工前仓内现状

| 项 | 基线 |
|---|---|
| SQL 文件 | 恰好 2 份：`database/project_management/schema.sql`、`database/rd_collaboration/schema.sql`（评审稿，非冻结；2 库 10 表／130 字段／130 条逐字段中文注释／81 条命名约束） |
| Go 代码 | 0 份：`go.mod`、`cmd/`、`internal/`、测试与静态检查脚本均不存在 |
| 正式文档状态 | 正式技术方案、API 主分册与三份模块附件、局部机器稿、约束规范、`接口评审状态清单.md`、`openspec/specs/` 主规格正文均不改写入；`dashu-document` 与 `openspec` 仓库中已存在的未提交 diff 与本变更无关，登记于 `docs/conflict-register.md`，不归因、不作为证据 |
| 门禁初值 | 六类冲突台账与 `GATE_PENDING`／候选开关清单见 `docs/conflict-register.md`、`docs/gate-pending.md` |

## 2. 基线三项命令输出

在 `dashu-rd` 与 `openspec` 仓分别执行，输出为文本原样摘录（无密钥、令牌或敏感正文）。

```
$ cd dashu-rd && go test ./... -count=1
（基线：无 go.mod 与 Go 源码，无法执行；本变更交付后按第 4 节复跑）

$ cd dashu-rd && go vet ./...
（基线：无 go.mod 与 Go 源码，无法执行；本变更交付后按第 4 节复跑）

$ openspec validate dashu-rd-dev --strict
Change 'dashu-rd-dev' is valid
```

严格校验在提案阶段与实施前复核各通过一次；`openspec status --change dashu-rd-dev` 显示 4/4 制品完成，6 个能力增量规格共 43 个需求／86 个可判定场景／47 项任务。基线 Go 两项「无法执行」不是通过证据，按 §3 单列为阻塞并向交付侧第 4 节复跑补齐。

## 3. 阻塞项单列

| 阻塞 | 条件 | 证据级别 |
|---|---|---|
| 两库正式角色、TLS/CA 与秘密引用 | 未授予，缺真实组件集成与正式验收 | 缺 |
| 正式空库初始化／角色重授／回填 | 不执行，两份 `schema.sql` 只读 | 缺 |
| `go1.24.0` arm64 原生同条件复测 | 本机 arm64 侧仅 `go1.27.5`；`go1.24.0 darwin/amd64` 下三项门禁已复跑通过（见文首环境口径），架构不同不构成同条件复测 | 缺（arm64 原生） |
| 外部成果／Git／任务／审批／目录／资源权威 | 只有隔离 Fake 与故障注入，无真实实例回执 | 模拟／隔离端到端 |
| `P0-12`／§12.1 真实联验与联签 | 未开始，`GATE_PENDING` 不提级 | 缺 |

完整条件与责任域见 `docs/fixture-blockers.md`。不以 `t.Skip` 当作通过：缺失外部夹具一律以显式注入的 Fake／Stub 表达，不写跳过分支；`[no test files]` 包在复跑输出中逐包列出。

## 4. 交付后六项门禁复跑输出

按 `RDHA-08`／D12 跑通六项门禁，命令与原始输出如下（无密钥、令牌或敏感正文）。

```
$ cd dashu-rd && gofmt -l .
（无输出，格式化干净）

$ python3 scripts/check_go_quality.py
检查 58 个 Go 文件，违规 0 项

$ go test ./... -count=1
ok  	dashu-rd/cmd/rd-api	0.306s
ok  	dashu-rd/internal/infrastructure/dbconn	0.154s
ok  	dashu-rd/internal/integration	0.582s
ok  	dashu-rd/internal/platform/contract	0.435s
ok  	dashu-rd/internal/platform/specconst	0.720s
ok  	dashu-rd/internal/project/application	1.461s
ok  	dashu-rd/internal/project/domain	1.177s
ok  	dashu-rd/internal/project/infrastructure	0.870s
ok  	dashu-rd/internal/rd/application	1.029s
ok  	dashu-rd/internal/rd/domain	1.310s
ok  	dashu-rd/internal/rd/infrastructure	1.589s
ok  	dashu-rd/internal/transport	1.725s

$ go vet ./...
（无输出，静态检查通过）

$ go test -race ./...
ok  	dashu-rd/cmd/rd-api	2.691s
ok  	dashu-rd/internal/infrastructure/dbconn	1.298s
ok  	dashu-rd/internal/integration	1.849s
ok  	dashu-rd/internal/platform/contract	2.121s
ok  	dashu-rd/internal/platform/specconst	4.064s
ok  	dashu-rd/internal/project/application	2.956s
ok  	dashu-rd/internal/project/domain	4.338s
ok  	dashu-rd/internal/project/infrastructure	3.789s
ok  	dashu-rd/internal/rd/application	3.514s
ok  	dashu-rd/internal/rd/domain	2.404s
ok  	dashu-rd/internal/rd/infrastructure	1.566s
ok  	dashu-rd/internal/transport	3.236s

$ openspec validate dashu-rd-dev --strict
Change 'dashu-rd-dev' is valid
```

逐包说明：12 个包全部有测试用例，无 `[no test files]` 包；无 `t.Skip` 分支；并发裁决与并发创建由 `TestConcurrentAssignment`／`TestBindingDigestAndSupersede` 与 `go test -race ./...` 覆盖。

静态脚本反例注入验证（`--files` 显式指定临时反例，不写入仓内）：

```
$ python3 scripts/check_go_quality.py --files /tmp/rd_quality_counterexample.go
/private/tmp/rd_quality_counterexample.go:9 裸错误跨层上抛，须用 specconst 带码错误
/private/tmp 模块简体中文有效注释 0.0% 低于 30%
检查 1 个 Go 文件，违规 2 项
exit=1   # 裸错误与注释比例反例
exit=1   # 超长行反例（同上脚本，附加 >120 列语句）
```

四级证据标注：以上全部为「模拟」与「隔离端到端」；「真实组件集成」与「正式验收」未取得，精确条件与责任域见 `docs/fixture-blockers.md`。`scripts/joint_validation_entry.py --check` 输出静态计划，`--run` 自动隔离环境、复测并登记阻塞，均不解除 `GATE_PENDING`。
