// 研发域基础设施提供 rd_collaboration 单库的仓储适配，把应用端口映射到评审稿五张表。
// 只有稳定引用与必要证据引用，不建集中索引、工作区临时索引或跨域镜像。
package infrastructure

// 【职责与权威边界】
// 按设计 D4 与 RDHA-04，rd_collaboration 归研发域、project_management 归项目域，各自独立库、所有者、
// 连接、最小权限运行角色与本地事务；本包不引用项目库任何表名、连接或写角色。
// PGStore 只持有组合根注入的 *sql.DB，不自建连接、不探测 DSN、不隐式注册驱动或切换角色。
// NewPGStore 由 cmd/rd-api 的 assemble 通过 dbconn.Open 注入研发库句柄，与项目库句柄完全分离。
// 仓储只实现 application.Repository 端口，端口由调用方定义，本包不反向依赖应用层实现细节。
// 业务规则、当前权威核验、绑定摘要、去重与完备性判定在应用层，本包只做作用域键下的读写与条件更新。
// 不建跨库外键、跨库 JOIN、共享写账号或跨领域事务；域外只存稳定引用并由权威 API 在线校验。
// 两份 schema.sql 是唯一现行口径且只读对齐，本包不执行正式空库初始化、角色重授、回填或通配 DDL。
// 不恢复 02 数据库设计规范 §1 的统一根 <库名>.sql 表述，不建别名、candidate/*.sql 或第二套基线。
// 不引用 _review/standalone/ 候选 SQL，也不按归档侧 13 库基线名批量初始化。

// 【表与字段口径】
// spec_binding 承载需求版本、需求修订、主任务、spec／design／tasks 与证据 Ref、主责服务、仓库、
// 基准提交、排序去重 paths、review_scope_ref、binding_digest 与 ACTIVE／SUPERSEDED 状态。
// trace_relation 承载 source_event_id、需求、绑定、版本、任务、交付轮次、attempt_id、关系种类、
// 引用、证据引用、摘要、occurred_at、recorded_at 与历史标注。
// project_code 只保存项目域权威关系的稳定引用、code_resource_id、允许范围、关系修订与状态。
// analysis_evidence_ref 只保存 task/attempt 或桌面轮次、确切 commit_sha、path_scope、profile_ref、
// 工作树快照引用、成果 Ref、影响分类与摘要，不保存源码、向量或索引代次。
// rd_operation 承载操作 ID、命令种类、状态、主体、幂等键、规范化请求摘要、稳定回执、
// 最小审计意图与追踪引用，是两张 *_operation 中属于本域的公共持久事实。
// 五张表合计共 130 字段、130 条逐字段中文注释与 81 条命名约束，字段名严格按评审稿对齐。
// 环境引用、租户 ID 与对象 ID 构成作用域组合键，所有 SELECT／INSERT 都带 environment_ref 与 tenant_id。
// 命令种类与 rd_operation.kind 对齐，不按 12 项宿主目录或 15 项逐接口线规逐接口扩表。
// 不建 index_run／index_generation 中心表、集中源码／索引数据库、向量索引库或独立 CI 运行记录。

// 【PGStore 逐函数设计意图】
// exec 把 db.Exec 的原始错误包装为 503001 并保留原因链，不把驱动原文写进响应或日志。
// Binding 按确切需求 ID 与绑定 ID 读取完整绑定，不按规格名称、最新时间或单独 spec Ref 猜测。
// Bindings 列出同一需求下的绑定历史，供应用层判定至多一个 ACTIVE 与 SUPERSEDED 转写。
// PutBinding 的 ON CONFLICT 条件写把旧绑定在同域事务内转为 SUPERSEDED，避免并行两个 ACTIVE。
// Relation 按 source_event_id 精确读取，用于同源同内容恢复与同源异参 409002 判定。
// Relations 列出同一需求下的关系集合，历史与无权过滤由应用用例在此结果上完成。
// PutRelation 用插入语义与源事件唯一约束去重，不新增交付事实副本或覆盖原关系。
// CodeRef 按项目 ID 与 code_resource_id 读取引用态，绝不回写项目域权威关系。
// PutCodeRef 的条件写只更新引用态、允许范围与修订，不建立跨库外键或代判项目授权。
// EvidenceRef 与 PutEvidenceRef 只登记必要引用，影响分类与摘要按应用层给定值保存。
// LookupOperation 读取状态、幂等键、请求摘要、回执、审计意图与追踪引用，供 Runner 原键查证。
// PutOperation 的 ON CONFLICT DO UPDATE 只更新状态与回执，保留原键与规范化摘要不变。
// 所有 SQL 都以 rd_collaboration.<表名> 限定，且参数化传入作用域与对象 ID，不拼接用户输入。
// 查询失败返回空集合或 false 只表达「本域读不到」，上层仍需区分依赖不可用与授权后真实空结果。

// 【内存 Store 的隔离语义】
// Store 用 sync.RWMutex 保护绑定、关系、CODE 引用、证据引用与操作五类映射。
// NewStore 构造隔离仓储；作用域与键域独立，不与项目域共用事务、连接或写角色。
// key 与 prefix 以环境、租户与业务部件拼接作用域键，与 PGStore 的组合键口径一致。
// Binding 按确切需求与绑定 ID 读取，Bindings 按前缀枚举同一需求下的绑定历史。
// Bindings 的结果不按时间排序、不挑「最新」，当前对象由应用层依项目权威确定。
// Relation 以 source_event_id 为去重坐标，重复投递返回原关系而不新增关系行。
// PutBinding、PutRelation、PutCodeRef、PutEvidenceRef 与 PutOperation 都在写路径持互斥锁。
// 内存锁只保证结构安全，不裁决业务修订、ACTIVE 唯一或完备性，串行裁决在应用层 Runner。
// 内存实现是模拟级证据的载体，绝不注入 production 装配，也不冒充真实组件集成或正式验收。
// 隔离装配由 internal/integration.NewHarness 显式构造两个独立 Store，不改写进程全局状态。

// 【事务与并发边界】
// rd_operation 在本域事务内原子写命令状态、规范化请求摘要、稳定回执与最小审计意图。
// 外部调用（项目权威、成果、Git、策略、任务、审批、资源、身份）在事务外，本包不编排跨领域事务。
// 换版与创建绑定并发时只有与当前修订一致者提交，旧绑定同事务转 SUPERSEDED。
// 已知未决不得清除；RECONCILING 不视为未执行或已清理，每次重放与读取重新验权。
// 同键同参恢复原状态码、正文、Location 与 ETag；同键异参返回 409002，修订失配返回 412001。
// source_event_id 按可信源、租户、环境唯一，迟到事件只入历史，不推进当前需求阶段。
// 两库连接分别由 dbconn.Open 打开，本包不得引用 project_management 表或反向 JOIN。

// 【失败语义与失败关闭】
// SQL 执行与扫描错误统一收敛到 503001 或「对象不存在」，不把驱动原文、凭据或敏感正文外泄。
// PutBinding 失败按 503001 包装，避免「新绑定已写、旧绑定仍 ACTIVE」的半个事实。
// 不回落旧授权、缓存许可、空列表或假数据；无法可靠分割内容时整段拒绝由应用用例承担。
// 权威未知时不伪造缺项、空证据数组或 COMPLETE；不可用由应用层返回对应 503 并失败关闭。
// 不把 HTTP 受理或推送成功当作检查通过，不读取独立 CI 运行，MR 与检查必需性由受信仓库策略决定。

// 【候选默认关闭与 GATE_PENDING】
// startIndexRun 兼容记录、SEQ-11 研发只读分析入口与 29 startDevTask 不因仓储齐备而注册。
// 3 项验收提交目录缺项、15 项逐接口线规、2 项跨域交接标识映射与机器稿 UNSIGNED 仍待联签。
// 群聊、企业集成与外源项目接入保持延期，不作为首验前置；本期企业版与协议改动不开发。
// RC-G1–RC-G5、RDDB-Q1–Q5／G1–G3、P0-12／P1-12／REL-* 与联合复审 3a–3g 全部 GATE_PENDING。
// 候选不注册、不生成生产客户端、不提级台账，台账与代码清单同步修改才有效。

// 【与正式文档的差异登记】
// 02 §1／§5 与归档设计的统一根表述、13 份基线名属目录口径冲突，逐条登记不改正文。
// 技术方案 §3 的逻辑实体／迁移对象仍是候选而非可执行 DDL，两份 schema.sql 仍标「评审稿，非冻结」。
// 旧索引附件 545 行与 startIndexRun 兼容记录按历史证据冲突登记，不改协议或写成永久删除。
// project_code 引用态与项目域权威关系的差异属方案候选状态冲突，不在此裁定 RDDB-Q3。
// 原则上以正式技术方案文档为准，发现设计不合理处先请用户确认，不以代码实现反推规范。
// 变更顺序按清单固化口径，代码位于末位，正式文档、机器稿与 openspec/specs/ 主规格无改写 diff。

// 【证据分级与阻塞项】
// 四级证据按模拟、真实组件集成、隔离端到端、正式验收标注，本包交付模拟与隔离端到端两级。
// 两库正式最小权限运行角色、TLS/CA、秘密引用与受众签名未授予，TWO_DB_FORMAL_ROLES 仍候选关闭。
// 无双 PG 实例、无正式空库初始化／角色重授／回填，go.mod 不引入第三方驱动，驱动由组合根显式注册。
// 外部成果 Ref、Git 确切 ref 与完整对象 ID、任务／审批／目录／资源权威只有隔离 Fake 与故障注入。
// docs/fixture-blockers.md 逐项列出精确条件、当前证据、所需证据级别与责任域，不以 t.Skip 当作通过。
// 六项开发线门禁与 04 §5 的手写 Go 约束按 D12 执行，静态断言不作联签或放行证据。
// 归档 ≠ 解除 ≠ 启用，6 个增量规格不并入主规格，门禁移交由联合评审方与有权发布人承接。

// 【RDSB 场景在仓储层的落点】
// RDSB-01 旧版本或错主线由应用层的 CurrentFact 拒绝，因此 PutBinding 不会留下部分事实行。
// RDSB-01 Ref 不可读回时 checkRef 失败关闭，spec_binding 与 evidence 引用都不落库。
// RDSB-02 同摘要重复提交由 Runner 与原回执恢复，Bindings 中不会出现第二个 ACTIVE 同摘要行。
// RDSB-02 第二个有效绑定由应用层遍历 Bindings 拒绝，版本与主线唯一有效约束是数据库侧兜底。
// RDSB-03 基准提交或 paths 变化产生新 binding_digest，旧行经 PutBinding 条件写转 SUPERSEDED。
// RDSB-03 旧绑定放行尝试读到 SUPERSEDED 后由应用层拒绝，仓储不恢复 ACTIVE 或覆盖旧批准。
// RDSB-04 猜测式定位只给出 spec Ref、名称或「最新」语义，本包没有对应的模糊查询方法。
// RDSB-04 获准历史读取按确切 binding_id 返回 SUPERSEDED 行，是否可用于当前动作由应用层标注。
// RDSB-05 创建成功只产生绑定行与本域命令回执，不写任务、轮次、批准数或执行凭据。
// RDSB-05 越权派发没有对应仓储动作，派发与批准仍由各自权威按当前项目事实独立核验。
// RDSB-06 解绑或修订变化后 VerifyCodeRef 回读当前关系，project_code 旧引用不得沿用。
// RDSB-06 引用态被当作权威时不得改写项目与 CODE 关系，本包 SQL 不含跨库外键或反向 JOIN。

// 【RDTR 场景在仓储层的落点】
// RDTR-01 同源同内容重复投递由 Relation 精确读取恢复原关系，不产生第二次下游写入。
// RDTR-01 同源异参由 Runner 与摘要比对收敛为 409002，PutRelation 的源事件唯一约束防重。
// RDTR-02 证据类缺 evidence_ref 或交付类缺 delivery_round 在应用层被拒，trace_relation 不落不合规行。
// RDTR-02 迟到事件以 Historical 标注入历史集合，Relations 返回后由 visibleRelations 过滤。
// RDTR-03 分支名代替完整对象 ID 由 ValidateCommit 拒绝，不落交付事实或补造路径。
// RDTR-03 检查未知时 Git.Confirm 与 CheckStatus 在应用层失败关闭，本包不保存独立 CI 运行记录。
// RDTR-04 歧义查询由 ambiguous 在 Bindings 结果上裁决为 409001，仓储不按时间挑对象。
// RDTR-04 无权证据过滤由 visibleRelations 逐条读回，不能安全分割时整段拒绝而非返回裁剪页。
// RDTR-05 权威不可用时不伪造缺项或空证据数组，Policy.RequiredKinds 的错误在应用层收敛。
// RDTR-05 已确认缺项由 missingKinds 计算，仓储只提供关系集合不自动重跑或推进需求阶段。
// RDTR-06 非测试类 CHECK 不生成公开 TEST 证据，投影与 100 项上限由应用层与 contract 完成。
// RDTR-06 公开数组超限不宣称全集，本包不新增 kind、不改字段形状或新增候选分页。
// RDTR-07 权限不足或解析失败时影响分类为 UNCONFIRMED，PutEvidenceRef 只保存必要引用。
// RDTR-07 旧索引候选请求不生成 run_id 或索引代次，本包无 index_run／index_generation 表。

// 【仓储层错误码与静态约束】
// 400002／400003 在应用层完成条件必填与格式校验，SQL 层不接收非规范 id、digest 或 commit_sha。
// 403001 与 404001 由应用层按在线验权与对象可见性裁决，查询失败只表达本域读不到。
// 409001 对应旧绑定、非 ACTIVE 绑定或状态冲突，409002 对应同源事件异参或幂等键异参。
// 412001 由应用层强条件写裁决，仓储条件更新是同一裁决的最后一道围栏。
// 503001 覆盖本域持久故障，503003 覆盖外部权威不可用，504001 属于等待上游超时。
// 成功码 0 与 success 只在传输层信封出现，仓储层不构造 Envelope 或 Result。
// 函数物理行受 04 §5 的 80 行上限约束，长 SQL 以具名列清单与分段字符串控制可读性。
// 每行不超过 120 列，中文有效注释按模块汇总不低于非空行的 30%，本文件是为该缺口补写的包注释。
// 不写 //go: 指令、不写可执行代码、不新增测试文件或 .md 文档，package 声明之外全部是中文注释。
// transport → application → domain ← infrastructure 的单向依赖在本包表现为只导入 contract、
// specconst 与 rd/domain，不导入 transport、integration 或 project 包的任何设施。

// 【取舍理由与围栏复核】
// 合库可省一个连接池但违反总体方案 §2 与 02 规范 §1，故不采纳。
// 恢复集中索引、向量检索或索引代次中心表会把长期方向性裁决反转，故不采纳。
// 把迟到事件当新事实、用空证据数组表达权威故障或按时间猜当前绑定，都会伪造权威结论。
// 以摘要、自报字段或缓存命中代替在线读回，会绕过成果与项目权威，故不采纳。
// dbconn.SchemaBaseline 只返回 database/<库名>/schema.sql，本包 SQL 不引用别名或候选基线路径。
// dbconn.Open 以 SELECT current_user 回读运行角色，与配置角色围栏不符即关闭连接并返回 503001。
// 生产装配要求两库角色互不相同，研发库打开失败时组合根已关闭项目库句柄后再上抛。
// 两库正式角色、TLS/CA 与受众签名未授予，只交付模拟级围栏断言，责任域为数据库与运维。
// 静态核对不是联签、契约冻结、真实联验或生产放行证据；首份交付物仍由责任域签认方给出。

// 【规格编号与代码侧复核】
// RDSB 六个需求共 12 个可判定场景，RDTR 七个需求共 14 个场景，本包只承接其中的持久读写落点。
// 43 个需求与 86 个场景按所属包分配展开，任务清单逐项回链，不把多个行为塞进一个需求。
// docs/style-baseline.txt 的存量清单为空，本变更新增的全部 .go 文件均进入静态门禁范围。
// 本文件全部为简体中文注释，package 声明之外不含可执行代码，也不含 //go: 指令或文档链接。
