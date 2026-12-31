# 缺失夹具与阻塞项登记（四级证据分级）

证据级别按设计 D12 固定为「模拟／真实组件集成／隔离端到端／正式验收」。本变更只交付**模拟**与**隔离端到端**证据；任何静态校验、隔离测试与 `openspec validate --strict` 都不是责任域联签、契约冻结、真实联验或生产放行证据。

| 阻塞项 | 精确条件 | 当前证据 | 所需证据级别 | 责任域 |
|---|---|---|---|---|
| 两库正式角色 | `project_management`／`rd_collaboration` 的正式最小权限运行角色、TLS/CA、秘密引用与受众签名均未授予 | `cmd/rd-api/Validate()` 与 `assemble()` 的缺项拒绝断言、`dbconn.Open()` 的 `current_user` 围栏断言（模拟） | 真实组件集成／正式验收 | 数据库责任域、Identity、运维 |
| 真实环境夹具 | 无双 PG 实例、无正式空库初始化／角色重授／回填，`go.mod` 不引入第三方驱动 | `database/<库名>/schema.sql` 只读对齐；`isolated` 装配使用显式注入的内存仓储 | 真实组件集成 | 数据库责任域、运维 |
| 同条件复测（arm64 原生） | 冻结基线为 `go 1.24.0`；本机 arm64 侧为 `go1.27.5 darwin/arm64`，arm64 原生 `go1.24.0` 复测输出仍未取得 | amd64 侧 `go1.24.0` 三项门禁已复跑通过（见 `docs/evidence-baseline.md` 文首口径），架构不同不构成同条件复测，不提级 | 正式验收 | 发布责任域、验收责任域 |
| 外部权威 | 成果 Ref、Git 仓库确切 ref／完整对象 ID、任务／审批权威、目录与资源权威只有隔离适配器 | `internal/integration/adapters` 的确定性 Fake 与故障注入开关 | 真实组件集成 | 成果、Git、任务中心、审批、资源、Identity |
| 契约联签 | 3 项目录缺项、15 项线规、2 项标识映射、机器稿 `UNSIGNED`／10 条 gaps、`SEQ-11` 与 29 入口待签 | 设计侧判据核对见 `docs/conflict-register.md` §8.3 | 正式验收 | 契约联签方、联合评审方 |
| 门禁放行 | `RC-G*`／`RDDB-G*`／`P0-12`／`P1-12`／`REL-*` 全为 `GATE_PENDING` | `docs/gate-pending.md` 与代码侧默认关闭断言 | 正式验收 | 有权发布人 |

## 跳过用例与缺失夹具口径

- 不以 `t.Skip` 充当通过：本变更的测试对缺失外部夹具一律使用显式注入的 Fake／Stub，不写跳过分支；`go test ./... -count=1` 与 `go test -race ./...` 的 `[no test files]` 包在 `docs/evidence-baseline.md` 逐包列出。
- 两套工具链口径见 `docs/evidence-baseline.md` 文首；amd64 复核结果不替代 arm64 原生同条件复测。
- 密钥明文、令牌、证明原文、需求与规格敏感正文不进入文档、代码、日志或测试报告；`contract.WriteError` 只输出已登记码与安全描述，原因链只供 `Unwrap()` 诊断。
- 联调入口覆盖正常／无权／撤权／过期／重复／失败边界与复测收尾，报告按四级标注，见 `internal/integration/harness.go` 与 `scripts/joint_validation_entry.py`。

## 可重复联调入口（04 §3.1）

`scripts/joint_validation_entry.py` 提供自动隔离环境、正式管理接口注册并回读、补齐前置流程等待真实回执、实际业务调用、断言、复测与收尾的固定顺序，输出按四级标注且不含敏感正文。该入口是**隔离端到端**证据，不升级为真实组件集成或正式验收；正式验收仍按 `P0-12` 与全产品验收清单 §12.1 由责任域给出首份交付物。
