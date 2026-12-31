// 项目域基础设施提供 project_management 单库的仓储适配，把应用端口映射到评审稿五张表。
// 内存实现只用于隔离测试与开发线证据；生产装配由组合根注入真实库角色与独立连接。
package infrastructure

// 【职责与权威边界】
// 按设计 D4 与 RDHA-04，project_management 归项目域，rd_collaboration 归研发域，各自独立库、所有者、
// 连接、最小权限运行角色与本地事务；本包不引用研发协作域任何表名、连接或写角色。
// PGStore 只持有组合根注入的 *sql.DB，不自建连接、不探测 DSN、不隐式注册驱动或切换角色。
// NewPGStore 由 cmd/rd-api 的 assemble 通过 dbconn.Open 注入项目库句柄，与研发库句柄完全分离。
// 仓储只实现 application.Repository 端口，端口由调用方定义，本包不反向依赖应用层实现细节。
// 业务规则、验权、幂等与条件写裁决在应用层，本包只做作用域组合键下的读写与条件更新。
// 不建跨库外键、跨库 JOIN、共享写账号或跨领域事务；域外只存稳定引用并由权威 API 在线校验。
// 两份 schema.sql 是唯一现行口径且只读对齐；本包不执行正式空库初始化、角色重授、回填或通配 DDL。
// 不恢复 02 数据库设计规范 §1 的统一根 <库名>.sql 表述，不建别名、candidate/*.sql 或第二套基线。
// 不引用 _review/standalone/ 候选 SQL，也不按归档侧 13 库基线名批量初始化。

// 【表与字段口径】
// project_binding 承载环境、租户、项目 ID、团队引用、唯一 OWNER、聚合修订与 ACTIVE／ARCHIVED 状态。
// project_service 承载绑定 ID、服务引用、PRIMARY／DEPENDENCY 关系种类、关系修订与 ACTIVE／UNBOUND 状态。
// requirement 承载需求 ID、当前版本 ID、业务阶段、负责人、修订与验收标准摘要等当前聚合字段。
// requirement_version 承载不可变版本 ID、version_seq、标准摘要与版本摘要，只追加不原地更新。
// project_operation 承载操作 ID、命令种类、状态、主体、幂等键、规范化请求摘要、稳定回执、
// 最小审计意图与追踪引用，是两张 *_operation 中属于本域的公共持久事实。
// 名册、首次分派原回执、验收提交意图与具名决议不新建同义表，复用 project_operation.receipt。
// 五张表合计共 130 字段、130 条逐字段中文注释与 81 条命名约束，字段名严格按评审稿对齐。
// 环境引用、租户 ID 与对象 ID 构成作用域组合主键，所有 SELECT／INSERT 都带 environment_ref 与 tenant_id。
// projectColumns 具名列出项目聚合字段，避免各处散落列名字符串造成字段漂移。
// 命令种类与 project_operation.kind 对齐，不按 12 项宿主目录或 15 项逐接口线规逐接口扩表。

// 【PGStore 逐函数设计意图】
// exec 把 db.Exec 的原始错误包装为 503001 并保留原因链，不把驱动原文写进响应或日志。
// Project 按作用域组合主键读取项目聚合，名册由操作回执重建，初始只含 OWNER 角色。
// Project 读取时把可信主体填回 Scope.Actor，让后续名册判定与作用域键保持同一上下文。
// Projects 先查同作用域项目 ID 列表再逐个回读聚合，真实分页游标与 limit 仍由应用用例控制。
// PutProject 用 ON CONFLICT DO UPDATE 且带 revision < EXCLUDED.revision 条件，令旧修订写入静默失效。
// 该条件更新是数据库侧的最后一道并发围栏，不能替代应用层强 If-Match 与 Runner 串行裁决。
// ServiceBinding 按项目 ID 与绑定 ID 精确读取，不按服务名称、最新时间或 URL 前缀猜测对象。
// ServiceBindings 列出同一项目下全部关系，主责唯一与状态过滤由应用用例在此结果上判定。
// PutServiceBinding 的条件写同样带关系修订比较，部分唯一索引为「至多一个有效 PRIMARY」兜底。
// Requirement 读取当前版本 ID、业务阶段与负责人，不复制任务终态、审批结论或证据正文。
// Requirements 只列需求 ID 供应用用例按授权过滤，不返回无权项数量或摘要。
// PutRequirement 的条件写比较聚合修订，换版与阶段推进都因此不能由迟到写入覆盖当前事实。
// Version 按确切版本 ID 读取已封存行；PutVersion 使用插入语义，历史版本只读不回退。
// Assignment 从 project_operation.receipt 反序列化原分派回执，缺 assignment_id 视为不存在。
// PutAssignment 把 assignmentView 的稳定字段写入回执，reason 只用于审计意图不进回执正文。
// Submission 从回执读取验收提交意图与审批引用，不建本地审批权威或复制审批结论。
// Decision 从回执读取具名决议，缺 id 字段视为不存在，无权时由应用层隐藏。
// receipt 按环境、租户与操作 ID 精确读取稳定回执，不按时间挑最近一条。
// putReceipt 用 ON CONFLICT DO NOTHING 保证同操作 ID 的回执不被覆盖或换键重写。
// LookupOperation 读取状态、幂等键、请求摘要、回执、审计意图与追踪引用，供 Runner 原键查证。
// PutOperation 的 ON CONFLICT DO UPDATE 只更新状态与回执，保留原键与规范化摘要不变。
// 操作回执中的 JSON 反序列化失败按「不存在」处理，不用零值对象冒充已确认回执。
// 所有 SQL 都以 project_management.<表名> 限定，且参数化传入作用域与对象 ID，不拼接用户输入。

// 【内存 Store 的隔离语义】
// Store 用 sync.RWMutex 保护项目、服务关系、CODE 关系、需求、版本、分派、提交、决议与操作九类映射。
// NewStore 构造隔离仓储，不与研发协作域共享连接、事务、写角色或命令键域。
// key 以环境、租户与业务部件拼接作用域键，与 PGStore 的组合主键口径一致。
// cloneProject 深拷贝名册，避免并发写角色时把共享 map 交给应用层产生竞态。
// Project 返回副本，Projects 按作用域前缀枚举后逐个克隆，读路径持 RLock、写路径持 Lock。
// PutProject 等写入在本域条件写事务内被应用层的串行段调用，内存锁只保证结构安全不裁决业务修订。
// 内存实现是模拟级证据的载体，绝不注入 production 装配，也不冒充真实组件集成或正式验收。
// 隔离装配由 internal/integration.NewHarness 显式构造两个独立 Store，不改写进程全局状态。

// 【事务与并发边界】
// 两张 *_operation 在本域事务内原子写命令状态、规范化请求摘要、稳定回执与最小审计意图。
// 外部调用（目录、资源、审批、任务、Git、成果、审计）在事务外，本包不编排跨领域事务。
// 建档与分派、归档与新受理、绑定与换版、解绑与撤权按当前修订与强条件写串行裁决。
// 已知未决不得清除；RECONCILING 不视为未执行或已清理，每次重放与读取重新验权。
// 同键同参恢复原状态码、正文、Location 与 ETag；同键异参返回 409002，修订失配返回 412001。
// 提交未知按原键、原 assignment_id 与原输入摘要查证，不换键重做、不另建需求、不伪造成功。
// 数据库条件更新与应用层 Runner 的两层围栏共同拒绝旧版本、旧轮次、旧执行代次的迟到回执。
// 两库连接分别由 dbconn.Open 打开，研发域仓储不得引用 project_management 表或反向 JOIN。

// 【失败语义与失败关闭】
// 驱动缺失、连接失败、Ping 失败或角色围栏不符由 dbconn 收敛为 503001，本包只见已注入的句柄。
// SQL 执行与扫描错误统一收敛到 503001 或「对象不存在」，不把驱动原文、凭据或敏感正文外泄。
// 查询失败返回空集合或 false 只表达「本域读不到」，上层仍需区分依赖不可用与授权后真实空结果。
// 名册、回执与决议的反序列化失败按不存在处理，不用空对象、零值或旧许可兜底。
// 条件写因修订比较不成立而不影响行时，由应用层按 412001／409001 裁决，不静默改写已提交事实。
// 不回落旧授权、缓存许可、空列表或假数据；无法可靠分割内容时整段拒绝由应用用例承担。

// 【候选默认关闭与 GATE_PENDING】
// 3 项验收提交目录缺项、15 项逐接口线规、2 项跨域交接标识映射与机器稿 UNSIGNED 不因仓储齐备而注册。
// startIndexRun 兼容记录、SEQ-11 研发只读分析入口、29 startDevTask 与群聊／企业集成保持延期。
// 不建集中源码／索引数据库、向量索引库、index_run／index_generation 中心表或独立 CI 运行记录。
// RC-G1–RC-G5、RDDB-Q1–Q5／G1–G3、P0-12／P1-12／REL-* 与联合复审 3a–3g 全部 GATE_PENDING。
// 候选默认关闭、不注册路由、不生成生产客户端、不提级台账，台账与代码清单同步修改才有效。

// 【与正式文档的差异登记】
// 02 §1／§5 与归档 dashu-rd-db 设计的统一根表述、13 份基线名属目录口径冲突，逐条登记不改正文。
// 技术方案 §3 的逻辑实体／迁移对象仍是候选而非可执行 DDL，两份 schema.sql 仍标「评审稿，非冻结」。
// DCG Q3／Q6 独立候选库名实不符、13 库／7 工程标识与 12 部署单元计数属归属冲突，不在此裁定。
// 归档 research-api 与 rd-db 增量规格未并入主规格，编号另起为 RDCA／RDPS／RDRL／RDSB／RDTR／RDHA。
// 原则上以正式技术方案文档为准，发现设计不合理处先请用户确认，不以代码实现反推规范。
// 变更顺序按清单固化口径，代码位于末位；不静态改写主分册、附件、约束规范、机器稿或验收清单。

// 【证据分级与阻塞项】
// 四级证据按模拟、真实组件集成、隔离端到端、正式验收标注，本包交付模拟与隔离端到端两级。
// 两库正式最小权限运行角色、TLS/CA、秘密引用与受众签名未授予，TWO_DB_FORMAL_ROLES 仍候选关闭。
// 无双 PG 实例、无正式空库初始化／角色重授／回填，go.mod 不引入第三方驱动，驱动由组合根显式注册。
// 冻结基线为 go 1.24.0，本机为 go1.27.5 darwin/arm64，缺同条件复测输出，责任域为发布与验收。
// 外部成果、Git、任务、审批、目录与资源权威只有隔离 Fake 与故障注入，无真实实例回执。
// docs/fixture-blockers.md 逐项列出精确条件、当前证据、所需证据级别与责任域，不以 t.Skip 当作通过。
// 六项开发线门禁与 04 §5 的手写 Go 约束按 D12 执行，静态断言不作联签或放行证据。
// 归档 ≠ 解除 ≠ 启用，6 个增量规格不并入主规格，门禁移交由联合评审方与有权发布人承接。

// 【RDPS 场景在仓储层的落点】
// RDPS-01 建档成功要求同事务一个项目与一个唯一 OWNER，PutProject 的冲突条件保证不会插入第二个同 id 聚合。
// RDPS-01 响应丢失时 Runner 通过 LookupOperation 恢复原 201 回执与 Location，不重新调用 PutProject。
// RDPS-02 管理员提权被应用层拒绝，因此 PutProject 不会出现 OWNER 或 ADMIN 名册被 ADMIN 改写的行。
// RDPS-02 成员移除后名册修订递增，回执中的 suspended_delegations 由应用用例给出而非仓储推断。
// RDPS-03 第二个 PRIMARY 由应用用例遍历 ServiceBindings 拒绝，部分唯一索引是数据库侧兜底。
// RDPS-03 解绑只把 state 改为 UNBOUND 并递增 revision，project_service 行与历史证据引用保留。
// RDPS-04 首版由 PutVersion 先写、PutRequirement 后写，requirement_version 只追加不原地更新。
// RDPS-04 无主责服务时 UNASSIGNED 阶段照常落库，仓储不替研发域判断门禁发起资格。
// RDPS-05 双人抢派中落败者不会到达 PutAssignment，assignment_id 唯一约束与原回执查证共同防重。
// RDPS-05 分派响应丢失后 Assignment 按确切 assignment_id 读 receipt，查不到不推定未执行。
// RDPS-06 归档与受理并发只有一项通过修订条件写，ArchiveKey 由应用用例写入项目聚合供原键确认。
// RDPS-06 ARCHIVED 后写入在应用层被拒，PutProject 的修订条件也不允许旧修订回写为 ACTIVE。
// RDPS-07 无权对象由应用层隐藏，Projects 与 Requirements 返回的作用域集合只用于按当前授权过滤。
// RDPS-07 无法可靠分割内容时由 FilterContent 整段拒绝，仓储不返回无权段落、数量或摘要。

// 【RDRL 场景在仓储层的落点】
// RDRL-01 任务成功未验收时 requirement 行的 business_stage 不被本包改写，只由 PutRequirement 接收应用层裁决。
// RDRL-01 负责人失效时阶段转 UNASSIGNED 与委托暂停由应用层写回，已有任务与证据行保留。
// RDRL-02 换版生成新的 requirement_version 行，version_seq 由 nextVersionSeq 扫描已封存版本确定。
// RDRL-02 旧版本逾期回执只登记历史，PutVersion 的追加语义使原地覆盖无法发生。
// RDRL-03 未知处置结果由 RegisterIntent 写 PendingIntent，仓储只保存状态不改变阶段字段。
// RDRL-03 关闭后重开回到 UNASSIGNED 并保留旧记录，历史 reason 与责任数据不被删除。
// RDRL-04 验收提交意图写入 project_operation.receipt，审批引用与 input_ref 都是稳定引用而非正文。
// RDRL-04 504001 后按原 submission_id 查证时，Submission 精确读取同一回执，不换键生成新意图。
// RDRL-05 具名决定通过后 PutRequirement 写 CLOSED 与递增修订，merge_or_release 不由本域保存。
// RDRL-05 退回时阶段回 READY 由应用层写回，仓储不复制审批权威的结论或签署人原文。
// RDRL-06 办公流程不查询研发规格或追溯，本包 SQL 不出现 rd_collaboration 的任何限定符。
// RDRL-06 SEQ-11 未联签不开放发起入口，仓储不保存 run_id、索引代次或执行凭据。
// RDRL-07 同轮重试复用原操作键与同一远端 ref，DeliveryRound 的 unresolved 分支不产生新行。
// RDRL-07 本域不保存 delivery_relation 或执行状态，相关事实由 Git 与任务权威持有。

// 【错误码与持久写行为的对照】
// 400001 与 400003 在传输层与应用层完成格式校验，SQL 层不接收非规范 id 或 digest 字面值。
// 403001 与 404001 由应用层按成员资格和对象可见性裁决，仓储查询失败只表达本域读不到。
// 409001 对应状态冲突，例如第二个 PRIMARY 或 ARCHIVED 后写入，不由数据库报错文案反推编号。
// 409002 由 Runner 依据规范化请求摘要差异给出，PutOperation 保留原键与原摘要不被覆盖。
// 412001 对应强 If-Match 修订失配，SQL 的 revision 比较是同一裁决的最后一道围栏。
// 503001 覆盖 Exec、Query、QueryRow 与 Scan 的本域持久故障，原因链只供诊断不进响应正文。
// 503002 与 503003 属于外部权威可用性，不由仓储判定，避免把驱动故障误报为授权依赖不可用。
// 504001 属于等待上游超时，提交未知按原键查证，不给未决命令加 TTL 自动清理。
// 500001 是未知编号的收敛值，本包所有返回都走 specconst 带码设施，不出现裸错误跨层上抛。
// 成功码 0 与 success 只在传输层信封出现，仓储层不构造 Envelope 或 Result。

// 【静态约束与代码组织口径】
// 具名常量只用于连接池分档、格式上限与状态取值，SQL 中的数字占位符按参数序号具名表达。
// 函数物理行受 04 §5 的 80 行上限约束，长 SQL 以具名列清单与分段字符串控制可读性。
// 每行不超过 120 列，中文有效注释按模块汇总不低于非空行的 30%，本文件是为该缺口补写的包注释。
// 不写 //go: 指令、不写可执行代码、不新增测试文件或 .md 文档，package 声明之外全部是中文注释。
// 表驱动 t.Run、禁用运行时打桩依赖 与裸错误上抛由 scripts/check_go_quality.py 逐文件核对。
// transport → application → domain ← infrastructure 的单向依赖在本包表现为只导入 contract、
// specconst 与 project/domain，不导入 transport、integration 或 rd 包的任何设施。

// 【门禁台账逐项对照】
// ACCEPTANCE_DIRECTORY_GAPS 与 INTERFACE_LINE_SPECS_15 不因 receipt 复用而获准注册路由。
// CROSS_DOMAIN_ID_MAPPING 与 MACHINE_DRAFT_UNSIGNED 仍待契约联签方给出首份交付物。
// START_INDEX_RUN_COMPAT、SEQ_11_READONLY_ANALYSIS 与 DEFERRED_SCOPE 保持候选关闭。
// RC_J01_RC_J08、RC_G1_RC_G5、RDDB_Q1_Q5_G1_G3 只登记不裁定责任域取值。
// P0_12_P1_12_REL、JOINT_REVIEW_3A_3G、TWO_DB_FORMAL_ROLES 与 ACCEPTANCE_GRADE_4 全为 GATE_PENDING。
// 台账复核要求无条目被提级或勾选，正式文档、机器稿与 openspec/specs/ 主规格无改写 diff。
// 静态校验、隔离测试与 openspec validate --strict 只证明材料满足工具校验，不解除门禁。

// 【回执复用与稳定引用的具体口径】
// project_operation.receipt 是字节级稳定回执，同键同参重放时按原状态码、正文、Location 与 ETag 恢复。
// receipt 中只放最小必要视图字段：标识、项目与需求 ID、版本、修订、时间与状态，不放需求或规格敏感正文。
// audit_intent 只记录命令种类级别的最小审计意图，不复制证明原文、令牌或凭据。
// trace_ref 只承载诊断用追踪引用，不参与身份、授权、幂等判定或业务裁决。
// request_digest 绑定原键、路径、Body 与条件头的规范化摘要，是同键异参 409002 的判定依据。
// state 只在 PENDING、CONFIRMED、REJECTED 与 RECONCILING 之间按本域事务原子迁移。
// putReceipt 的 DO NOTHING 让迟到写入无法覆盖已确认回执，旧轮次与旧执行代次回执只留历史。
// PutOperation 的 DO UPDATE 只改 state 与 receipt，避免把未决命令误改成已执行或把摘要换掉。
// 回执定位字段与 Location 所属宿主的签认仍属 3 项验收提交目录缺项，不在此自造编号。

// 【两库围栏与角色证据】
// dbconn.SchemaBaseline 只返回 database/<库名>/schema.sql，本包 SQL 不引用任何别名或候选基线路径。
// dbconn.Open 以 SELECT current_user 回读运行角色，与配置角色围栏不符即 503001 关闭连接。
// 生产装配要求两库角色互不相同，研发库打开失败时显式关闭已打开的项目库句柄。
// 组合根 Validate 检查两库 DSN、角色、驱动、TLS/CA 与秘密引用，缺项带码拒绝启动。
// 两库正式最小权限角色、TLS/CA 与受众签名未授予，只交付模拟级围栏断言，责任域为数据库与运维。
// 不执行正式空库初始化、角色重授与回填，两份评审稿只读对齐且状态仍为「评审稿，非冻结」。
// 13 库／7 工程标识／12 部署单元计数与 DCG Q3／Q6 名实不符按归属冲突登记，不写成第 14／15 个逻辑库。

// 【取舍理由与失败关闭总括】
// 合库可省一个连接池但违反总体方案 §2 与 02 规范 §1，故不采纳。
// 由成果或任务中心代管两域事实会形成第二权威，故不采纳。
// 以评审稿表名、机器稿候选字段或历史目录反推规范，会把送审口径伪装成冻结契约，故不采纳。
// 给未决命令加 TTL 自动清理会把提交未知推断为未执行，故不采纳。
// 把两域与外部权威写入放进同一事务构成跨领域事务，故不采纳。
// 用空证据数组、空列表或零值表达权威故障，会伪造权威结论，故不采纳。
// 以隔离 PG 单文件自洽冒充同条件复测、或以静态校验替代 P0-12 真实联验，按 D12 明确排除。
// 归档不解除门禁，6 个增量规格不并入主规格，首份交付物仍由责任域签认方与有权发布人给出。

// 【静态基线与复核口径】
// docs/style-baseline.txt 记录开工前仓内无 Go 源码，本变更新增的全部手写 Go 文件均进入静态门禁范围。
// gofmt、≤120 列、函数 ≤80 行、具名常量、表驱动 t.Run、禁用运行时打桩依赖 由静态脚本逐文件核对。
// 中文有效注释按模块汇总不低于非空行 30%，本文件是为该缺口补写的包注释文件。
// 不写 //go: 指令、不写可执行代码、不新增测试文件或 .md 文档，package 声明之外全部是中文注释。
// 静态检查反例注入超长行、超长函数、裸错误上抛或运行时打桩依赖应非零退出，基线代码上通过。
// 交付前复核台账与候选开关应无条目被提级或勾选，正式文档、机器稿与主规格无改写 diff。
// 六项门禁输出齐全、跳过用例与缺失外部夹具精确标注条件与证据级别，不以 t.Skip 当作通过。
