// 研发协作域的领域层只声明稳定引用实体、关系种类与判定口径，不持有项目事实、需求正文或源码索引。
// 按设计 D6 与 D7，本域保存绑定摘要、追溯关系、获准 CODE 引用与按需代码理解证据引用，不建集中索引。
package domain

// 【职责与权威边界】
// 本包不导入传输、数据库、项目管理域仓储或外部权威适配，不发起在线读回、不开事务、不持锁或时钟。
// 项目域持项目／需求／业务阶段权威，研发域单向依赖项目权威在线回读当前事实，只消费不改写。
// Git 权威持仓库、确切 ref 与完整对象 ID；成果权威持不可变 Ref；任务、审批、资源、身份各持唯一权威。
// 检索、AST 与受控 LSP 由桌面或 Harness Worker 的隔离工作区按需执行，本域只登记必要引用与影响分类。

// 【目录／状态／错误码口径】
// 绑定状态只有 ACTIVE 与 SUPERSEDED，SUPERSEDED 不得恢复为 ACTIVE，旧绑定不得用于当前受理或批准。
// 引用状态 ACTIVE 与 UNBOUND 与 rd_collaboration 库 CHECK 约束一致，不代表项目域权威关系的取值。
// 八类追溯关系为 TASK、APPROVAL、COMMIT、PR、CHECK、TEST、ARTIFACT、ACCEPTANCE，不额外冻结 API 枚举。
// IsRelationKind 判定八类关系；IsEvidenceKind 判定证据类必须有可读不可变 evidence_ref。
// IsDeliveryKind 判定需要 delivery_round 的事件类别，评审前事件轮次为 null，执行事件必填 attempt_id。
// 完备性三态为 NOT_READY（无规格）、INCOMPLETE（已确认缺项）、COMPLETE（当前适用证据齐备）。
// COMPLETE 不表示审批通过或验收关闭，授权或必要权威未知时由应用层返回对应 503 并失败关闭。
// 影响分类 MODIFY、REGRESSION、UNCONFIRMED 中，UNCONFIRMED 不表示无影响、不回退其他提交。
// PublicKind 把私有关系投影到公开 COMMIT、REVIEW、TEST、ACCEPTANCE、ARTIFACT 与 DEPLOYMENT 固定 kind。
// PR 的评审证据投影 REVIEW，CHECK 的测试类事实投影 TEST，非测试类 CHECK 不生成证据项。
// INDEX 仅作历史 kind 记录，公开数组各至多 100，MUST NOT 凭关系类型生成证据或新增字段形状。

// 【事务与并发边界】
// 领域层无并发设施；ACTIVE 唯一、SUPERSEDED 同事务转写与 source_event_id 去重在应用层与仓储层裁决。
// SpecBinding 锁定需求版本、需求修订、主任务、spec／design／tasks Ref、证据、主责服务、仓库、基准提交、
// 排序去重 paths 与 review_scope_ref，规范化后由服务端计算 binding_digest，不按名称或最新时间猜测。
// TraceRelation 以 source_event_id 为去重坐标，携带绑定、轮次、代次、种类、引用、证据引用、摘要、
// occurred_at 与历史标注；occurred_at 不作排序裁决依据，迟到事件不覆盖当前新事实。
// ProjectCodeRef 只保存项目域权威关系的稳定引用、code_resource_id、允许范围、关系修订与摘要。
// AnalysisEvidenceRef 只保存 task/attempt 或桌面轮次、确切 commit_sha、path_scope、profile_ref、
// 工作树快照引用、成果 Ref、影响分类与摘要，不保存源码、向量、索引代次或独立 CI 运行记录。

// 【失败语义与失败关闭】
// 领域判定函数只返回布尔或投影字符串，非法种类与缺项由应用层收敛为 400002、400003 或 409001。
// 猜测式定位、旧绑定放行、分支名代替完整对象 ID 与证据冒充测试都在应用层拒绝，本包不伪造权威结论。
// 权威未知、无法安全分割内容与公开数组超限都失败关闭，不制造 Ref、不拼凑空证据、不宣称全集。

// 【候选默认关闭与 GATE_PENDING】
// startIndexRun 兼容记录与研发只读分析入口保持延期，不注册路由、不生成 run_id 或索引代次。
// 清单 :105 的「旧方案保留作延期评估」表述照旧登记，不写成永久删除，也不改义旧索引成功语义。
// 3 项验收提交目录缺项、15 项线规与 2 项标识映射仍 GATE_PENDING，本包不新增公开操作或状态枚举。
// 绑定摘要规范化字节规则、acceptance_owner_ref 类型与强 ETag Schema 表达待 RC-G2／RC-G3 签认。

// 【关系种类与判定口径的逐项说明】
// evidenceKinds 含 COMMIT、PR、CHECK、TEST、ARTIFACT 与 ACCEPTANCE，证据类必须有可读不可变 Ref。
// relationKinds 在证据类之外补入 TASK 与 APPROVAL，任务与审批关系分别投影 ID 列表。
// IsDeliveryKind 决定 delivery_round 必填，评审前事件轮次为 null，执行事件必填 attempt_id。
// PublicKind 对 CHECK 与 TEST 只在 testFact 为真时给出 TEST，非测试类事实不生成证据项。
// KIND 到公开 kind 的映射不新增 DEPLOYMENT 之外的枚举，INDEX 仅作历史记录。
// occurred_at 只作事件记录字段，Historical 由当前版本与提交版本是否一致标注。
// CompletenessComplete 只表达当前适用证据齐备，不代表审批通过、验收关闭或 Git 合并放行。
// ImpactUnconfirmed 表达权限不足、解析失败或影响未知，不表示无影响、不回退其他提交。
// BindingDigest 由服务端计算的规范化字段构成，不采信客户端自报摘要或按名称匹配。
// SUPERSEDED 是终态，旧绑定 ID 与摘要可由获准审计方读取但不可用于当前受理或批准。

// 【实体与规范的对齐方式】
// 实体字段名与 rd_collaboration 库五张评审稿表只读对齐，不把候选字段写成冻结结构。
// 130 字段、130 条逐字段中文注释与 81 条命名约束是结构核对基线，本包不新增迁移文件。
// SpecBinding 的 Paths 已排序去重，EvidenceRefs 与 ReviewScopeRef 都只保存稳定引用。
// TraceRelation 的 Digest 绑定源事件、版本、绑定、任务、轮次、代次、种类与引用，供同源异参判定。
// ProjectCodeRef 的 RelationRevision 用于逐仓验权，解绑或修订变化后旧引用不得沿用。
// AnalysisEvidenceRef 的 SnapshotRef 只保存工作树快照引用，不保存源码、向量或索引代次。
// Scope 参与所有实体的存储坐标，跨租户或跨环境的同 ID 引用不构成同一事实。

// 【取舍理由】
// 按最新时间、规格名称或单独 spec Ref 猜当前绑定会伪造权威结论，故不采纳。
// 恢复集中索引、向量检索或索引代次中心表与用户长期方向性裁决冲突，故不采纳。
// 把迟到事件当新事实或用空证据数组表达权威故障，会破坏完备性判定，故不采纳。
// 不因范围收敛删除既有目标设计，也不以开关默认关闭冒充候选已注册或已联签。
