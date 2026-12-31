# GATE_PENDING 台账与候选开关清单

本清单是 `dashu-rd-dev` 的开发线登记，与 `docs/conflict-register.md` 配套。所有条目状态固定为 `GATE_PENDING`、默认关闭；代码交付、静态校验、隔离测试与 `openspec validate dashu-rd-dev --strict` 都不提级为联签、契约冻结、真实联验或生产放行。**移交 ≠ 解除 ≠ 启用**。

| 候选／门禁 | 登记内容 | 默认关闭行为 | 责任域 | 状态 |
|---|---|---|---|---|
| `ACCEPTANCE_DIRECTORY_GAPS` | 主分册 §4 的 3 项验收提交目录缺项：`submitRequirementAcceptance`／`getAcceptanceSubmission`／`getAcceptanceInputs` | 不注册路由、不生成生产客户端；验收提交只经审批权威端口交接并留意图 | 项目空间、审批 | `GATE_PENDING` |
| `INTERFACE_LINE_SPECS_15` | 4 批 15 项逐接口线规送审清单 | 只适配已登记码与公共线规，不补造冻结字段、不自行编号 | 契约联签方、接口负责人 | `GATE_PENDING` |
| `CROSS_DOMAIN_ID_MAPPING` | 2 项跨域交接标识映射：`acceptRdTask`／`requestPrivateRequirementReview` | 不借控制面 `previewTask`／`startTask` 或 06/07/26/29 代办研发发起绑定 | 任务中心、控制面、审批 | `GATE_PENDING` |
| `MACHINE_DRAFT_UNSIGNED` | 机器稿 `x-review-status: UNSIGNED`、8 块 10 条 `x-review-gaps`、`x-catalog-gaps` 3 条与 `x-review-recommendations` 10 条 | 不改状态、不自拟字段，不把机器稿写成已冻结契约 | 研发协作、控制面 | `GATE_PENDING` |
| `START_INDEX_RUN_COMPAT` | 清单 `:105` 的 `startIndexRun` 延期兼容记录与「旧方案保留作延期评估」表述 | 不注册路由、不生成 `run_id`／索引代次、不改义旧索引成功语义；不改协议 | 控制面、研发协作 | `GATE_PENDING` |
| `SEQ_11_READONLY_ANALYSIS` | 研发只读分析入口（`SEQ-11`）与 29 `startDevTask` 启用条件 | 不开放发起入口，不建集中源码/索引数据库、向量索引库、`index_run`／`index_generation` 中心表或独立 CI 运行记录 | 控制面、研发协作 | `GATE_PENDING` |
| `DEFERRED_SCOPE` | 群聊／企业集成／外源项目接入 | 不作为首验前置、不注册、不调用；企业版与协议改动本期不开发 | 企业集成、项目空间 | `GATE_PENDING` |
| `RC_J01_RC_J08` | 8 项送审口径 | 只登记，不写成结论或代码裁决 | 联合评审方 | `GATE_PENDING` |
| `RC_G1_RC_G5` | `research-api` 5 项实施门禁 | 不推定冻结值、不宣称已验 | 联合评审方 | `GATE_PENDING` |
| `RDDB_Q1_Q5_G1_G3` | `dashu-rd-db` 5 项待决问题与 3 项门禁（含 `RDDB-G1`–`G3`） | 不代责任域取值、不以 SQL 评审稿代替结构冻结 | 数据库责任域 | `GATE_PENDING` |
| `P0_12_P1_12_REL` | `P0-12`／`P1-12`／`REL-*` 验收与发布门禁 | 只登记顺序，不作为已放行批次；无真实联验或有权发布人放行 | 全产品验收责任域、发布责任域 | `GATE_PENDING` |
| `JOINT_REVIEW_3A_3G` | 联合复审 3a–3g 证据组 | 静态核对与隔离测试不写成联签或放行证据 | 联合评审方 | `GATE_PENDING` |
| `TWO_DB_FORMAL_ROLES` | 两库正式角色、正式空库初始化与真实环境夹具 | 不执行通配初始化／角色重授／回填；精确登记为阻塞 | 数据库责任域、运维 | `GATE_PENDING` |
| `ACCEPTANCE_GRADE_4` | 四级证据中的「正式验收」级 | 隔离端到端是本地可复验证据，不升格为真实组件集成或正式验收 | 验收责任域 | `GATE_PENDING` |

## 代码侧断言

`internal/platform/contract/catalog.go` 的 `CandidateCatalog` 登记同一组候选标识与固定状态 `GATE_PENDING`，`CandidateEnabled()` 对任意操作恒定返回 `false`，`HostRoutes` 的 12 项 `Candidate` 恒为 `false`。`cmd/rd-api/default_closed_test.go` 与 `internal/platform/contract/catalog_test.go` 用表驱动 `t.Run` 断言：每个候选默认关闭、显式启用请求不改变状态、`FindRoute` 不命中候选路径、台账与代码清单标识一致，且正式文档与 `openspec/specs/` 主规格无改写 diff。台账与代码清单必须同步修改，任何一侧单独开启都视为越权提级。
