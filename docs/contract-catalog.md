# 宿主逐操作契约目录（12 项）

按[主分册 §2/§2.1/§2.2](<../../dashu-document/03-接口协议/02-服务 API 分册/大树研发协作服务 API 接口详细设计-正式版-V1.0.md>) 与 `RDCA-01` 建立 `(method, path, 归属域, 契约状态, 候选开关)` 目录。代码单一来源为 `internal/platform/contract/catalog.go` 的 `HostRoutes`；`internal/transport/handler.go` 的 `routes` 只按操作标识绑定窄端口，不靠 URL 前缀或宿主身份推断领域权限。

| # | method | path | 操作标识 | 归属域 | 契约状态 | 候选开关 |
|---|---|---|---|---|---|---|
| 1 | POST | `/internal/v1/projects` | `createProject` | `project_management` | 新私有候选 | 关闭 |
| 2 | POST | `/internal/v1/projects/{project_id}/service-bindings` | `bindProjectService` | `project_management` | 新私有候选 | 关闭 |
| 3 | GET | `/internal/v1/projects/{project_id}/service-bindings/{binding_id}` | `getProjectServiceBinding` | `project_management` | 新私有候选 | 关闭 |
| 4 | GET | `/internal/v1/projects` | `listProjects` | `project_management` | 公开投影候选 | 关闭 |
| 5 | GET | `/internal/v1/projects/{project_id}` | `getProject` | `project_management` | 公开投影候选 | 关闭 |
| 6 | GET | `/internal/v1/projects/{project_id}/services` | `listProjectServices` | `project_management` | 公开投影候选 | 关闭 |
| 7 | POST | `/internal/v1/projects/{project_id}/decisions` | `recordDecision` | `project_management` | 公开投影候选 | 关闭 |
| 8 | GET | `/internal/v1/projects/{project_id}/decisions/{decision_id}` | `getDecision` | `project_management` | 公开投影候选 | 关闭 |
| 9 | POST | `/internal/v1/requirements/{requirement_id}/spec-bindings` | `createSpecBinding` | `rd_collaboration` | 新私有候选 | 关闭 |
| 10 | GET | `/internal/v1/requirements/{requirement_id}/spec-bindings/{binding_id}` | `getSpecBinding` | `rd_collaboration` | 新私有候选 | 关闭 |
| 11 | POST | `/internal/v1/requirements/{requirement_id}/trace-relations` | `recordTraceRelation` | `rd_collaboration` | 新私有候选 | 关闭 |
| 12 | GET | `/internal/v1/requirements/{requirement_id}/traceability` | `getTraceability` | `rd_collaboration` | 新私有候选 | 关闭 |

## 目录缺项与候选（只登记，不注册）

| 类别 | 条目 | 状态 |
|---|---|---|
| 验收提交目录缺项 | `submitRequirementAcceptance`、`getAcceptanceSubmission`、`getAcceptanceInputs` | `GATE_PENDING` |
| 跨域交接标识映射 | `acceptRdTask`、`requestPrivateRequirementReview` | `GATE_PENDING` |
| 逐接口线规 | 4 批 15 项送审清单 | `GATE_PENDING` |
| 机器稿 | `x-review-status: UNSIGNED`、10 条 `x-review-gaps` | `GATE_PENDING` |
| 延期兼容 | `startIndexRun`、研发只读分析入口（`SEQ-11`）、29 `startDevTask` | `GATE_PENDING` |
| 范围延期 | 群聊／企业集成／外源项目接入 | `GATE_PENDING` |

公开 V1.0.10 固定 Schema 只作只读投影核验，不新增公开方法、路径、操作标识或字段；私有扩展查询字段只属 `/internal/v1`。完整门禁清单见 `docs/gate-pending.md`。
