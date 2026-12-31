// 研发域应用层承接 RDSB 与 RDTR 两个能力规格的用例，定义调用方端口并串行裁决本域条件写。
// 本域只保存稳定引用与必要证据引用，单向依赖项目域权威在线回读的当前事实，不复制项目事实或源码索引。
package application

// 【职责与权威边界】
// 按设计 D6，spec_binding 由服务端计算规范化字段、排序去重 paths 与 Ref 的 binding_digest。
// trace_relation 按 source_event_id 去重，证据类条件必填，交付 Commit 核对确切 ref 与完整对象 ID。
// 按设计 D7，绝对不采用集中代码索引：检索、AST 与受控 LSP 由桌面或 Harness Worker 的隔离工作区按需执行。
// analysis_evidence_ref 只保存 task/attempt 或桌面轮次、确切 commit_sha／path_scope／profile_ref、
// 工作树快照引用、成果 Ref 与影响分类，不建 index_run／index_generation 中心表或向量索引库。
// 项目域持项目／需求／业务阶段权威；Git 权威持仓库与完整对象 ID；成果、任务、审批、资源、身份各持唯一权威。
// 端口由调用方定义、组合根构造注入：Repository 是 rd_collaboration 单库端口，其余为外部权威窄端口。
// Fact 是项目域应用端口在线回读的当前事实，研发域只消费不改写；ProjectAuthority 不导入项目域仓储。
// 绑定创建只登记规格与范围事实，不批准、不启动执行、不写任务或审批状态、不签发执行凭据。

// 【目录／状态／错误码口径】
// 命令种类与 rd_operation.kind 对齐：KindSpecBindingCreate、KindTraceRelation、KindProjectCodeRef、
// KindEvidenceRef 与 KindRecovery，不按 12 项目录或 15 项线规扩表。
// 绑定状态只有 ACTIVE 与 SUPERSEDED；引用状态 ACTIVE 与 UNBOUND 不代表项目域权威关系取值。
// 八类追溯关系为 TASK／APPROVAL／COMMIT／PR／CHECK／TEST／ARTIFACT／ACCEPTANCE，公开 kind 按固定 Schema 投影。
// 完备性 NOT_READY、INCOMPLETE、COMPLETE 与影响分类 MODIFY、REGRESSION、UNCONFIRMED 是领域判定口径。
// 400002 缺必填参数、400003 参数值不合法、403001 明确无权、404001 对象不存在或不可见。
// 409001 状态不允许操作、409002 同源事件异参或幂等键异参、412001 条件修订不匹配。
// 503001 本域持久写失败、503002 身份或授权依赖不可用、503003 必需依赖不可用、504001 等待上游超时。
// Ref 由 ID、VersionID 与 Digest 三元组构成，Text 返回规范化稳定引用，正文归成果权威。
// SpecBindingInput 是创建绑定的完整锁定字段，tasks 指规格文档而非执行子任务。
// TraceabilityQuery 是私有扩展查询，省略参数时依据项目与任务权威确定当前对象，不选最新时间。

// 【事务与并发边界】
// Service 持 sync.Mutex 与 contract.Runner，execute 让 Runner 的原键裁决与本域条件写在同一串行段内。
// command 把种类、原键、作用域键与字段一起写入规范化摘要，键域跨租户、环境与可信主体隔离。
// 同键同参恢复原状态码、正文、Location 与 ETag；同键异参返回 409002，RECONCILING 返回 503003。
// 换版、基准 Commit、路径范围或规格实质变更时，旧绑定在同一事务条件写转 SUPERSEDED 仅作历史。
// 外部调用一律在本域事务外：CurrentFact、CodeRelation、Readable、Confirm、CheckStatus 与 RequiredKinds。
// rd_operation 在本域事务内原子写命令状态、规范化请求摘要、稳定回执与最小审计意图。
// 每次重放与读取重新验权；组内应用端口交接执行与对外 API 同等的验权、幂等与条件写检查。
// 已知未决不得清除，提交未知按原键查证，不给未决命令加 TTL 自动清理。
// 项目域与研发域各自独立连接、写角色与本地事务，本包不编排跨领域事务或跨库 JOIN。

// 【RDSB-01 创建绑定时的当前权威核验】
// 需求要求创建前核验当前需求版本与项目修订、原研发主线及项目资源关系，并以可信来源回读每个 Ref。
// 锁定字段包含 requirement_version_id、requirement_revision、task_id、spec/design/tasks、evidence、
// primary_service_ref、repository_id、baseline_commit、非空 paths 与 review_scope_ref。
// WHEN 提交绑定所引用的需求版本、聚合修订或主任务与当前项目权威不一致，
// THEN 拒绝创建且不留部分事实，不按最新时间或规格名称推断当前对象。
// WHEN spec／design／tasks 或证据 Ref 无法由成果权威按权限读回，或 repository_id 与已登记 CODE 映射不符，
// THEN 返回对应依赖错误并失败关闭，不以摘要、自报字段或缓存命中代替在线读回。
// CreateSpecBinding 先经 validateBindingInput 校验字段与在线读回，再计算摘要并进入 execute 串行段。
// validateBindingInput 校验版本、任务、修订、非空 paths、主责服务、仓库与 commit 的完整对象 ID 格式。
// checkRef 逐项校验 Ref 三元组并以 Artifacts.Readable 在线读回，不可读返回 404001，依赖错误按 503003 包装。
// Project.CodeRelation 返回关系引用与修订，缺失直接 403001，不把研发域行当作权威关系。
// 串行段内再以 Project.CurrentFact 核对版本、修订、主任务与主责服务，任一不符返回 409001。
// 默认阻断：不留部分事实、不按名称或时间猜测、不以缓存命中代替在线读回、不代项目域改写事实。
// 责任域为研发协作、项目空间与成果权威，所需证据为在线读回回执、当前事实核对与真实组件集成。

// 【RDSB-02 完整绑定摘要与唯一有效绑定】
// 需求要求由服务端计算规范化字段、路径排序去重及 Ref 的 binding_digest。
// 相同完整绑定在同一需求版本与原主线下唯一且至多一个 ACTIVE 绑定，禁止按规格名称、最新时间或单独 spec Ref 猜测。
// WHEN 同一需求版本与原主线以完整相同的字段再次提交创建，
// THEN 返回原 binding_id／binding_digest 的原回执，不新增 ACTIVE 绑定。
// WHEN 同一需求版本与原主线在已有一个 ACTIVE 绑定时提交不同摘要的绑定，
// THEN 按版本与主线唯一有效约束拒绝或按换版流程处理，不并行存在两个 ACTIVE 绑定。
// bindingDigest 把版本、修订、任务、四个 Ref、主责服务、仓库、基准提交、排序 paths 与证据 Ref 全部纳入哈希。
// NormalizePaths 排序去重后与摘要计算共用同一规范，客户端提交顺序不影响 binding_digest。
// 已存在同摘要 ACTIVE 绑定时直接返回 bindingView，不重复 PutBinding 或生成第二个 ID。
// 新绑定 ID 由作用域键、需求 ID 与摘要派生，Location 指向可查的绑定对象。
// 默认阻断：不按摘要、名称或时间猜测当前绑定，不用客户端自报摘要替代服务端计算。
// 绑定摘要规范化字节规则尚未联签，登记为协议待联签并需 RC-G2／RC-G3 签认。
// 责任域为研发协作与契约联签方，所需证据为同摘要重复提交断言与唯一 ACTIVE 约束实测。

// 【RDSB-03 换版与范围变更使旧绑定失效】
// 需求要求换版、基准 Commit、路径范围或规格实质变更时建立新绑定，并使旧绑定在同一事务条件写转为 SUPERSEDED。
// SUPERSEDED MUST NOT 恢复为 ACTIVE，旧批准与旧绑定不得用于当前受理、批准或写仓。
// WHEN 同一需求版本下 baseline_commit 或 paths 变化后重新提交绑定，
// THEN 生成新 binding_digest 与新绑定，旧绑定转 SUPERSEDED，审批与派发只可用新 binding_id。
// WHEN 任务中心或审批权威以 SUPERSEDED 绑定 ID 与摘要发起当前轮次受理，
// THEN 当前项目事实复核后拒绝，不覆盖旧批准、不按历史读取结果放行。
// CreateSpecBinding 在写入新绑定前遍历已有绑定，把同版本同主线且仍 ACTIVE 的旧行条件写为 SUPERSEDED。
// PutBinding 失败按 503001 包装，避免「新绑定已写、旧绑定仍 ACTIVE」的半个事实。
// GetSpecBinding 读取 SUPERSEDED 绑定时附加 usable_for_current_action 为 false，明确其不可用于当前动作。
// 默认阻断：不并行两个 ACTIVE、不恢复 SUPERSEDED、不覆盖旧批准、不以历史读取结果放行。
// 责任域为研发协作、任务中心与审批，所需证据为同事务转写断言、旧绑定放行拒绝与真实权威联验。

// 【RDSB-04 精确读取与重新验权】
// 需求要求按 requirement_id 与 binding_id 精确返回完整绑定，每次读取重新验权。
// 不存在或不可见返回 404001，旧记录仅在获准历史读取下可见且依据当前动作判断不可放行。
// WHEN 调用方仅给出 spec Ref、规格名称或「最新」语义请求当前绑定，
// THEN 拒绝猜测并返回结构或状态错误，不返回任何绑定正文。
// WHEN 获准审计方按确切 binding_id 读取 SUPERSEDED 绑定，
// THEN 返回历史绑定并重新验权，同时标注其不可用于当前动作，不泄露无权字段。
// GetSpecBinding 先校验 bindingID 格式，再以 Project.CurrentFact 在线核验当前项目事实。
// 串行读取持 Service.mu，避免与换版、绑定创建并发时读到半更新的绑定集合。
// bindingView 只回显锁定字段的稳定引用、摘要与状态，不返回规格正文或源码内容。
// 默认阻断：不接受猜测式定位、不泄露无权字段、不按最新时间挑当前对象。
// 责任域为研发协作与 Identity，所需证据为精确读取断言、历史标注与真实验权回执。

// 【RDSB-05 创建不批准、不派发、不签凭据】
// 需求要求绑定创建只登记规格与范围事实，不批准、不启动执行、不写任务或审批状态、不签发执行凭据。
// 任务中心与审批权威 MUST 使用不可变 binding_id／binding_digest 与当前项目事实进行审批和派发。
// WHEN POST /internal/v1/requirements/{requirement_id}/spec-bindings 返回 201，
// THEN 只产生绑定行与本域命令回执，任务中心任务数、轮次、批准数与执行凭据均不变。
// WHEN 调用方仅凭新绑定摘要请求直接派发或送审，
// THEN 研发域不提供该动作，派发与批准仍由各自权威按当前项目事实独立核验。
// CreateSpecBinding 的结果只含绑定 ID、需求 ID、当前版本、任务 ID、各 Ref、主责服务、仓库、
// 基准提交、paths、binding_digest 与 state，不含 approval、round 或 credential 字段。
// 命令回执写入 rd_operation，是公共持久事实而非逐接口命令表或跨领域事务桥梁。
// 默认阻断：不代任务中心建单、不代审批权威批准、不签发执行凭据、不提供派发动作。
// 责任域为研发协作、任务中心与审批，所需证据为创建后权威状态不变断言与归属联签。

// 【RDSB-06 获准 CODE 范围引用与逐仓验权】
// 需求要求 project_code 只保存项目域权威关系的稳定引用、code_resource_id、允许范围与关系修订，逐仓逐证据验权。
// 解绑、撤权或关系修订变化后旧引用不得沿用，引用 MUST NOT 授予源 ACL、不把 Git 路径过滤当安全边界。
// WHEN 项目解绑或 relation_revision 变化后执行侧仍以旧 relation_ref 与 allowed_paths 主张获准仓库，
// THEN 回读当前项目关系验权后拒绝并暂停在途受控动作，即使个人仍有 Git 权限也不沿用旧项目委托。
// WHEN 写入方试图用研发域 project_code 行改写项目与 CODE 的权威关系或建立跨库外键，
// THEN 拒绝该跨域直写，权威关系仍归项目管理域与资源域，本域只保留引用态与历史。
// RegisterCodeRef 先以 Project.CodeRelation 取得关系引用与修订，再写规范化 allowed_paths 与摘要。
// VerifyCodeRef 要求存储引用状态为 ACTIVE、当前关系引用与修订完全一致、存储修订等于当前修订。
// 任一条件不满足返回 403001，不回落缓存命中、个人 Git 权限或旧项目委托。
// 默认阻断：不跨域直写、不建立跨库 FK、不以缓存命中代替权限、不把路径过滤当安全边界。
// 责任域为研发协作、项目空间、资源中心与 Git 成果，所需证据为逐仓验权回执与归属联签。

// 【RDTR-01 追溯关系登记与源事件去重】
// 需求允许获准的任务、审批、交付或成果权威服务按事件类型登记追溯关系，来源从认证取得。
// source_event_id 按可信源、租户、环境唯一；同源同内容返回原关系、异内容返回 409002。
// 未知写按原请求重放，MUST NOT 写任务或审批状态、不新增交付事实副本。
// WHEN 同一可信源以相同 source_event_id 与规范化关系内容重复登记，
// THEN 返回原关系与 source_event_id，不新增关系行、不产生第二次下游写入。
// WHEN 同一 source_event_id 携带不同 relation 或不同 delivery_round，
// THEN 返回 409／409002，原关系不变且不换键吸收新事实。
// RecordTraceRelation 以 source_event_id 作命令原键，规范化摘要绑定版本、绑定、任务、轮次、代次、
// 种类、引用、证据引用与 commit_sha，同键异参由 Runner 与应用层共同收敛为 409002。
// 串行段先经 Project.CurrentFact 在线核验当前事实，再要求目标绑定存在且为 ACTIVE。
// 已存在同源关系时按摘要比对，相同则恢复 relationView，不同返回 409002。
// relationView 只回显 source_event_id、kind、ref 与 historical 标注，不复制证据正文。
// 默认阻断：不新增交付事实副本、不写任务或审批状态、不换键吸收新事实、不按时间猜当前对象。
// 责任域为研发协作、任务中心、审批与成果权威，所需证据为同源去重断言与真实事件源联验。

// 【RDTR-02 关系种类、证据类条件必填与轮次代次】
// 需求要求支持八类关系并验证源对象、绑定、轮次与代次；交付类必填 delivery_round，评审前事件为 null。
// 执行事件必填 attempt_id，证据类必须有可读不可变 evidence_ref，occurred_at 不作排序裁决依据。
// WHEN COMMIT／CHECK／TEST 等证据类关系未携带 evidence_ref，或交付类缺 delivery_round，
// THEN 按 400002／400003 拒绝，不落关系行、不生成伪证据。
// WHEN 历史版本、旧轮次或旧执行代次的迟到关系事件到达，
// THEN 可入历史但标注旧坐标，不推进当前需求阶段、不按 occurred_at 覆盖新事实。
// validateTraceInput 校验源事件、版本、绑定、任务与需求 ID 的 1–128 ASCII 格式。
// IsRelationKind 判定八类合法种类；IsDeliveryKind 决定轮次必填或必须为零。
// executionKinds 要求 COMMIT、CHECK、TEST 与 ARTIFACT 携带 attempt_id，缺项返回 400002。
// IsEvidenceKind 要求证据类携带 evidence_ref，缺项返回 400002，不生成伪证据。
// Historical 由 fact.VersionID 与提交版本是否一致计算，迟到事件只进历史集合。
// visibleRelations 过滤 Historical，令迟到事件不进入当前适用证据聚合。
// 默认阻断：不落不合规关系行、不生成伪证据、不按 occurred_at 覆盖新事实、不冻结新 API 枚举。
// 责任域为研发协作与契约联签方，所需证据为条件必填表驱动断言与逐接口线规送审签认单。

// 【RDTR-03 交付 Commit 与检查引用核对】
// 需求要求对交付 Commit／检查引用核对仓库、确切 ref 与完整 commit_sha，只接受 Git 权威确认的完整对象 ID。
// 不接受分支名替代；MUST NOT 凭摘要认定检查通过、不读取独立 CI 运行，MR 与检查是否必需由受信仓库策略决定。
// WHEN 交付关系以 ai/task-123/r2 等分支名代替 40／64 位完整对象 ID，
// THEN 拒绝且不留交付事实，不补造路径或改查其他提交。
// WHEN 适用 Git 原生检查读取失败或策略未知，
// THEN 展示缺项并保持「未知」，不写 COMPLETE、不把 HTTP 受理或推送成功当作检查通过。
// validateExternal 只在 commit_sha 非空时进入，先用 ValidateCommit 拒绝非完整对象 ID。
// Git.Confirm 按绑定中的 repository_id、确切 ref 与 commit_sha 在线核对，未确认返回 409001。
// Git.Confirm 的依赖错误按 503003 包装，不把上游不可用误报为检查通过或明确拒绝。
// Git.CheckStatus 返回 UNKNOWN 且关系种类为 CHECK 时返回 503003，保持未知而非写 COMPLETE。
// 默认阻断：不读独立 CI 运行、不凭摘要认定通过、不改查其他提交、不以推送成功代替检查结论。
// 责任域为研发协作与 Git 成果，所需证据为完整对象 ID 断言、检查未知处置与真实仓库策略联验。

// 【RDTR-04 getTraceability 当前对象与权限过滤】
// 需求要求在省略 requirement_version_id／delivery_round／binding_id 时依据项目、任务权威确定当前对象，不选最新时间。
// 显式历史查询须验权，歧义返回 409001；每条证据附 binding_id、delivery_round、attempt_id（不适用为 null）。
// 敏感项按源权限过滤且不能安全分割时拒绝。
// WHEN 私有扩展查询同时指向多个候选对象且权威无法唯一确定当前对象，
// THEN 返回 409／409001 与错误描述，不按时间顺序挑一个、不合并多个轮次证据。
// WHEN 当前主体对部分证据无源权限，且响应无法安全分割，
// THEN 整段拒绝并失败关闭，不泄露无权项数量、摘要或异常原因。
// Traceability 先持 Service.mu 串行，再经 CurrentFact 取当前版本、ambiguous 判定歧义。
// activeBinding 只取 ACTIVE 且版本等于当前版本的绑定，旧绑定不能用于当前动作。
// visibleRelations 对每条带 evidence_ref 的关系以 Artifacts.Readable 回读，不可读且 separable 为 false 时整段拒绝。
// ambiguous 在 query.BindingID 为空时不做候选计数，显式指定版本时按版本过滤候选集合。
// 默认阻断：不按时间挑对象、不合并轮次证据、不以裁剪后的空页兜底、不泄露无权项数量或异常原因。
// 责任域为研发协作、成果权威与 Identity，所需证据为歧义拒绝断言、逐项过滤与真实权限联验。

// 【RDTR-05 完备性判定与缺项】
// 需求要求输出 completeness 为 NOT_READY（无规格）／INCOMPLETE（已确认缺项）／COMPLETE（当前适用证据齐备）与 missing_kinds。
// 授权或必要权威未知返回对应 503 并失败关闭，COMPLETE MUST NOT 表示审批通过或验收关闭。
// WHEN 判定当前证据时成果、Git 或审批权威不可用，
// THEN 返回对应 503 与错误描述，不伪造缺项、空证据数组或 COMPLETE。
// WHEN 当前轮次适用的测试或验收证据明确缺失，
// THEN 返回 INCOMPLETE 与 missing_kinds，不自动重跑、不写仓、不推进需求阶段。
// Policy.RequiredKinds 给出当前轮次适用的必需证据种类，错误按 503003 包装而非回落到空集合。
// missingKinds 以已见关系种类集合对比必需种类，排序输出已确认缺项，不把权威故障算作缺项。
// 无 ACTIVE 绑定时 completeness 为 NOT_READY；有绑定但有缺项为 INCOMPLETE；两者都满足才为 COMPLETE。
// spec 视图只在有绑定时给出绑定 ID、当前版本与摘要，其余情况为 null，不制造 Ref。
// 默认阻断：不用空证据数组表达权威故障、不自动重跑、不写仓、不把 COMPLETE 写成验收关闭。
// 责任域为研发协作、审批与策略权威，所需证据为完备性三态断言、缺项清单与真实策略联验。

// 【RDTR-06 公开投影固定 Schema 边界】
// 需求要求公开 getTraceability 保持 V1.0.10 固定字段投影，私有 kind 按 COMMIT／REVIEW／TEST／
// ACCEPTANCE／ARTIFACT／DEPLOYMENT（INDEX 仅历史）投影，PR 的评审证据投影 REVIEW。
// CHECK 的测试类事实投影 TEST，任务与审批关系分别投影 ID 列表；公开数组各至多 100 且 MUST NOT 凭关系类型生成证据。
// WHEN CHECK 类关系中非测试类事实试图投影为公开 TEST 证据，
// THEN 不生成该证据项，公开数组也不新增 kind、不改字段形状。
// WHEN 当前适用证据超过公开数组 100 项上限，
// THEN 不宣称全集、不用于验收放行，按固定 Schema 与已有状态冲突或依赖错误处置。
// project 把 TASK 与 APPROVAL 分别投影到排序后的 ID 列表，其余种类经 domain.PublicKind 判定。
// kind 为空或 evidence_ref 为空时不生成证据项，避免凭关系类型凭空造证据。
// 证据项固定带 kind、ref、digest、binding_id、delivery_round 与 attempt_id，空轮次与空代次输出 null。
// project 在证据数达到 contract.MaxLimit 时停止追加，不新增分页或候选字段。
// contract.PublicProjection 再按固定五字段投影，超限返回 409001，不套用私有扩展查询字段。
// 默认阻断：不新增 kind、不改字段形状、不凭关系类型生成证据、不宣称全集或用于验收放行。
// 责任域为研发协作与控制面，所需证据为固定 Schema 双向契约测试与公开入口联签。

// 【RDTR-07 工作区按需理解与禁止集中索引】
// 需求要求只用 analysis_evidence_ref 保存 task/attempt 或桌面轮次、确切 commit_sha／path_scope／profile_ref、
// 工作树快照引用、成果 Ref 与 MODIFY／REGRESSION／UNCONFIRMED 影响分类。
// MUST NOT 建设集中源码／索引数据库、向量索引库、index_run／index_generation 中心表、
// startIndexRun 协调或独立 CI 运行记录。
// WHEN 隔离工作区逐仓验权不足、解析器失败或影响未知，
// THEN 证据标 UNCONFIRMED 并绑定确切 commit/path/profile，不表示无影响、不回退其他提交。
// WHEN 调用方请求启动集中索引运行或向本域派发索引任务，
// THEN 该候选保持延期、不注册路由、不生成 run_id 或索引代次，不把旧索引成功语义改成本地搜索成功。
// RegisterEvidence 校验源事件 ID 与完整 commit_sha，路径排序去重后要求 profile_ref 与 artifact_ref 非空。
// 缺桌面轮次时必须同时给出 task_id 与 attempt_id，否则返回 400002。
// Confirmed 为 false 时影响分类为 UNCONFIRMED；为真时为 MODIFY，本域不自行推断 REGRESSION。
// 提交前按确切绑定 ID 回读绑定，缺失返回 404001，不留无主证据引用。
// EvidenceInput 的 SnapshotRef 只保存工作树快照引用，不保存源码或索引内容。
// 默认阻断：不改义旧索引成功语义、不注册候选路由、不生成 run_id、不回退其他提交或宣称无影响。
// 责任域为研发协作、控制面与桌面工作区，所需证据为引用登记断言与长期方向性裁决的符合性核对。

// 【用例级实现与失败语义补充】
// Traceability 返回 requirement_id、当前版本、binding_id、task_id、delivery_round、spec、evidence、
// task_ids、approval_ids、completeness 与 missing_kinds，形状稳定不按候选输入增删字段。
// nullable 与 nullableRound 把空值与零轮次输出为 null，保持公开 Schema 与私有扩展一致。
// sortStrings 与 missingKinds 中的排序让隔离端到端断言不依赖 map 遍历顺序，保证同条件复测。
// relationView 的 historical 标注只表达事件坐标，不推进当前需求阶段。
// bindingView 的 usable_for_current_action 只在 SUPERSEDED 时附加，不把历史绑定当当前放行依据。
// RegisterCodeRef 的摘要绑定关系引用、修订与规范化路径，修订变化后旧摘要不沿用。
// VerifyCodeRef 持 Service.mu 串行，避免与解绑、撤权并发时读到旧关系修订。
// specconst.Wrap 把仓储写入故障收敛到 503001，把外部权威故障收敛到 503003，原因链不进响应正文。
// 依赖不可用、明确拒绝、外围子系统未启用与授权后真实空结果是四种互不替代的返回语义。

// 【候选默认关闭与 GATE_PENDING】
// startIndexRun 延期兼容记录、SEQ-11 研发只读分析入口、29 startDevTask 与集中索引候选保持关闭。
// 清单 :105 的「旧方案保留作延期评估」表述照旧登记，不写成永久删除，也不改协议。
// 3 项验收提交目录缺项、2 项跨域交接标识映射、4 批 15 项线规与机器稿 UNSIGNED 仍待签约。
// 群聊、企业集成与外源项目接入按 D13 延期，本期不注册企业连接入口或双写外部需求系统。
// RC-G1–RC-G5、RDDB-G1–G3、P0-12／P1-12／REL-* 与联合复审 3a–3g 全部 GATE_PENDING。
// 候选不注册、不生成生产客户端、不提级台账，台账与代码清单同步修改才有效。

// 【与正式文档的差异登记】
// 原则上以正式技术方案文档为准；发现设计不合理处先请用户确认，不以实现反推规范。
// 旧索引附件 545 行与 startIndexRun 兼容记录仍在清单中，但长期方向性裁决明确排除集中索引实现。
// 绑定摘要规范化字节规则、acceptance_owner_ref 类型、强 ETag Schema 表达与幂等保留窗口属协议待联签。
// project_code 引用态与项目域权威关系的差异属方案候选状态冲突，不改方案正文或建第二套权威。
// 归档 research-api 的 RC-J01–RC-J08 与 RDDB-Q1–Q5／G1–G3 责任域取值由签认方给出首份交付物。
// 编号另起为 RDCA／RDPS／RDRL／RDSB／RDTR／RDHA，避开归档 RDDB-* 与 RC-*，不启用通配执行。
// 变更顺序按清单固化口径，代码位于末位，正式文档、机器稿与 openspec/specs/ 主规格无改写 diff。

// 【证据分级与阻塞项】
// 四级证据按模拟、真实组件集成、隔离端到端、正式验收标注，本包交付模拟与隔离端到端两级。
// 外部成果 Ref、Git 仓库确切 ref 与完整对象 ID、任务／审批／目录／资源权威只有隔离 Fake 与故障注入。
// 两库正式角色、TLS/CA、秘密引用与受众签名未授予，正式空库初始化／角色重授／回填不执行。
// 冻结 go 1.24.0 与本机 go1.27.5 缺同条件复测输出，责任域为发布与验收责任域。
// docs/fixture-blockers.md 精确登记阻塞条件、当前证据、所需证据级别与责任域，不以 t.Skip 当作通过。
// 六项开发线门禁与 04 §5 的手写 Go 约束按 D12 执行，静态断言不作联签或放行证据。
// 联调入口覆盖正常／无权／撤权／过期／重复／失败边界与复测收尾，报告按四级标注且不含敏感正文。
// 归档 ≠ 解除 ≠ 启用，6 个增量规格不并入主规格，门禁移交由联合评审方与有权发布人承接。

// 【取舍理由】
// 按最新时间或单独 spec Ref 猜当前绑定、把迟到事件当新事实、用空证据数组表达权威故障，都会伪造结论。
// 恢复 startIndexRun、建中心索引表或把旧索引成功语义改成本地搜索成功，都是用户裁决明确排除的方案。
// 把两域与外部权威写入放进同一事务构成跨领域事务，故不采纳。
// 以摘要、自报字段或缓存命中代替在线读回，会绕过成果与项目权威，故不采纳。
// 以隔离 PG 单文件自洽冒充同条件复测、或以静态校验替代 P0-12 真实联验，按 D12 明确排除。

// 【场景编号与代码落点复核】
// RDSB-01–06 共 12 个场景由 CreateSpecBinding、GetSpecBinding、RegisterCodeRef 与 VerifyCodeRef 承接。
// RDTR-01–07 共 14 个场景由 RecordTraceRelation、Traceability、RegisterEvidence 与投影函数承接。
// 每个需求恰有 2 个可判定 WHEN/THEN 场景，任务清单逐项回链，不合并行为或自造编号。
// 26 个场景与 RDCA、RDPS、RDRL、RDHA 的场景合计 86 个，形成 43 个需求的可判定基线。
// bindingDigest 与 command 的摘要都使用 contract.Digest 的零字节分隔规范，避免字段边界歧义。
// itoa 是版本序号与修订的最小具名转换，避免散落格式化调用影响规范化摘要稳定性。
// Service.mu 同时保护写入命令段与 Traceability、GetSpecBinding、VerifyCodeRef 的读取路径。
// 两域不共享 mutex 或 Runner，项目事实的并发裁决仍归项目域应用层。
// 每次重放与读取重新验权，组内应用端口交接执行与对外 API 相同的身份、受众与作用域检查。
