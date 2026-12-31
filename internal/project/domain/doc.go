// 项目管理域的领域层只声明业务实体、状态轴与不变量，是七态业务阶段与唯一负责人口径的唯一语义来源。
// 本包不导入传输、数据库、研发协作域或外部权威适配，也不持有连接、事务、锁或时钟。
package domain

// 【职责与权威边界】
// 按设计 D5，项目建档与唯一 OWNER、成员名册、SERVICE/CODE 关系、需求与不可变版本、分派与七态阶段由本域承载。
// 领域值对象由应用层经 Repository 端口持久化，本包不决定表名、SQL 方言或 ON CONFLICT 条件写。
// 项目空间附件与主分册只定线规，技术方案 §6.1.1 定业务状态与执行状态分离，本包不复制任务中心终态。
// Git、任务、审批、成果、资源与身份各持唯一权威，本域只保留稳定引用与最小审计意图，不建本地审批权威。
// Scope 取自可信服务上下文，所有实体携带作用域，防止跨租户或跨环境对象被同一修订误判为同一事实。

// 【目录／状态／错误码口径】
// 名册角色只有 OWNER、ADMIN、MEMBER 三种，唯一 OWNER 由聚合修订条件写保证，ADMIN 不得提权。
// 项目生命周期为 ACTIVE 与 ARCHIVED；归档后只读、不新提交或派发，授权恢复不自动重启旧任务。
// 服务关系状态为 ACTIVE 与 UNBOUND，关系种类为 PRIMARY 与 DEPENDENCY，主责服务至多一个有效绑定。
// 七态业务阶段为 UNASSIGNED、READY、IN_PROGRESS、AWAITING_ACCEPTANCE、PAUSED、CANCELLED、CLOSED。
// transitions 按主方案状态图限定迁移：UNASSIGNED 可到 READY 或 CANCELLED，READY 可回 UNASSIGNED。
// IN_PROGRESS 可进 AWAITING_ACCEPTANCE、PAUSED、UNASSIGNED 或 CANCELLED，不因任务成功直写 CLOSED。
// AWAITING_ACCEPTANCE 可到 CLOSED、IN_PROGRESS、READY、UNASSIGNED 或 CANCELLED，退回须具名原因。
// PAUSED 只能回 READY 或 CANCELLED，CANCELLED 与 CLOSED 只允许重开回 UNASSIGNED 并重新确认负责人。
// CanTransition 与 IsStage 只判定设计语义合法性，不验权、不判权威可用性、不生成带码异常。
// 验收提交交接状态为 PENDING_RECONCILIATION、ACCEPTED、INVALIDATED、REJECTED，不是审批决定。
// ETag 由对象 ID 与聚合修订拼成强标签，客户端原样传递，弱标签、星号与列表都不属于本域语义。
// 需求版本 version_seq 与 requirement_version_id 不可变，历史版本只读保留，不复用序号或原地更新。

// 【事务与并发边界】
// 领域层无锁、无 goroutine、无事务边界，并发写入的串行裁决由 contract.Runner 与应用层互斥段承担。
// 需求聚合 revision、当前版本 ID、业务阶段、负责人、主任务 ID、标准摘要、验收责任与待核对意图同处一个聚合。
// 条件写以强 If-Match 与当前聚合修订为坐标，旧版本、旧轮次、旧执行代次的迟到回执只留历史。
// 项目修订串行裁决归档与新受理意图，未知结果不视为已清空，未决意图不得被后续阶段迁移覆盖。

// 【失败语义与失败关闭】
// 领域层本身不返回 specconst 带码异常，非法迁移、非法阶段与失配条件由应用层收敛为 409001 或 412001。
// 把任务终态、流程结束或远端分支确认复制为业务阶段会违反 §6.1 的分离口径，故不选。
// 负责人成员资格失效时阶段转 UNASSIGNED 并暂停原委托，已有任务与证据保留、历史责任不删除。

// 【实体口径与失败关闭的补充】
// Project 持作用域、项目 ID、团队引用、唯一 OWNER、修订、状态、名册与归档意图键。
// ServiceBinding 与 CodeBinding 只描述项目与已登记资源的关系与修订，不授予源 ACL、仓库或环境权限。
// Requirement 与 RequirementVersion 分离当前聚合与不可变版本；Assignment 是按 assignment_id 精确定位的原回执。
// AcceptanceSubmission 只持提交意图、标准摘要、轮次、审批引用与不可变 input_ref，不复制审批结论。
// Decision 是项目范围具名决议，EvidenceRef 与 Summary 不代替批准或验收事实，也不暴露无权内容。

// 【候选默认关闭与 GATE_PENDING】
// 3 项验收提交目录缺项、2 项跨域交接标识映射与 15 项逐接口线规不因领域实体齐备而注册或提级。
// SEQ-11 研发只读分析入口、29 startDevTask 与集中索引兼容记录均保持延期，不改协议或正式枚举。
// 本包不新增公开操作、路径、操作标识或正式状态枚举，RDDB-Q3 与结构评审仍 GATE_PENDING。

// 【状态轴与不变量的逐项说明】
// 唯一 OWNER 的不变量不是「至多一个 OWNER 记录」，而是同一租户有效成员名册中恰有一个 OWNER。
// ADMIN 只可增删普通成员，OWNER 移交须原子替换且原 OWNER 降为 ADMIN，不产生无主状态窗口。
// 主责服务至多一个有效绑定由关系状态与关系种类共同表达，UNBOUND 不删除历史引用。
// 需求业务阶段与执行状态分离意味着任务终态、流程结束、远端分支确认都不进入 transitions。
// 当前版本 ID 与标准摘要属于需求聚合，历史版本按 version_seq 追加且只读。
// PendingIntent 是持久意图坐标，存在时任何阶段迁移都必须先按原操作查证。
// 归档意图键与项目修订组合，令归档与新受理只在同一修订下串行裁决。
// 验收提交交接状态中的 INVALIDATED 表达候选证据失效，不代表审批权威已作出退回决定。
// 强 ETag 由对象 ID 与聚合修订拼成，旧标签不能凭对象 ID 相同而放行新修订。
// Scope 参与所有实体的存储坐标，跨租户或跨环境的同 ID 对象不构成同一事实。

// 【实体与规范的对齐方式】
// 实体字段名与 project_management 库五张评审稿表只读对齐，不把候选字段写成冻结结构。
// 130 字段、130 条逐字段中文注释与 81 条命名约束是结构核对基线，本包不新增迁移文件。
// 领域类型不绑定 database/sql、net/http 或外部权威客户端，保持可独立复验的纯语义。
// CanTransition 与 IsStage 不含错误码，非法取值由应用层收敛为 400003 或 409001。
// 决议中的 EvidenceRef 与 Summary 只是项目范围记录，不复制证据正文或审批签署人原文。
// 需求版本摘要与验收标准摘要由服务端计算后存入实体，客户端自报摘要不被采信。
// AcceptanceOwner 只保存验收责任引用，acceptance_owner_ref 的正式类型仍待 RC-G2／RC-G3 签认。

// 【取舍理由】
// 把任务终态或远端分支确认复制为业务阶段会违反 §6.1 的分离口径，故不采纳。
// 由历史目录、机器稿候选字段或评审稿表名反推规范，会把送审口径伪装成冻结契约，故不采纳。
// 以最新时间挑当前版本或原地更新封存版本，会破坏不可变版本与旧批准失效的可判定性。
// 归档不解除门禁，6 个增量规格不并入主规格，责任域取值由签认方给出首份交付物。
