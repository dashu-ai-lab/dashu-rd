// 传输层是单宿主统一私有 HTTP 监听的协议层，只做路径策略、目录、可信身份、域门禁、严格解码、
// 信封与已登记码映射，不写任何业务表、不判定两域权威、不注册候选路由。
package transport

// 【职责与权威边界】
// 按设计 D2 与 RDHA-02，transport → application → domain ← infrastructure 是单向依赖方向。
// Ports 由组合根注入两个应用服务、两个独立启用开关与公开投影基址，端口由调用方定义、构造注入。
// Handler.routes 只按操作标识绑定窄端口函数，不靠 URL 前缀或宿主身份推断领域权限。
// NewHandler 建立 12 项宿主目录的装配点：项目空间 8 项、研发协作域 4 项，候选与目录缺项不注册。
// 业务验证、幂等、条件写与事务边界在应用层；本层只把已登记码映射为 HTTP 状态与安全描述。
// 公开 V1.0.10 只作只读投影核验，不新增公开方法、路径、操作标识或字段。
// 组内调用与对外 API 执行同一业务验证，不调用自身 HTTP、不配环回地址或独立 Nacos 注册。

// 【目录与路由策略】
// ServeHTTP 的处理顺序固定：生成请求号、路径策略、目录命中、可信身份、域门禁、研发域项目头、
// 操作标识绑定、用例调用、成功或错误信封输出。
// validPath 要求路径以 /internal/v1 开头、无尾斜杠、无重复斜杠、EscapedPath 与 URL.Path 一致且全小写。
// 尾斜杠、大小写变体、重复编码与转义路径不一致都返回 404／404001，不重写、不重定向或二次解码。
// FindRoute 命中目录时排除候选与目录缺项；MatchPath 提取路径参数并拒绝非规范 id。
// 路径已声明但方法未声明时 RoutesForMethod 给出 Allow，WriteMethodNotAllowed 输出无正文 405。
// 405 带 Allow、X-Request-ID 与 Cache-Control: no-store，不套三字段信封、不自造错误码。
// 目录模板命中却方法不匹配时也走 405 分支，避免把已登记路径误报为未知路径。
// 未命中任何目录或模板时返回 404001，且不触发业务写入。

// 【可信身份、受众与域门禁】
// Authenticate 同时核验 mTLS 服务身份、宿主受众与准确领域动作，租户与环境取可信认证上下文。
// 自报 tenant_id／environment_ref、伪造 X-Request-ID 与不可信 traceparent 都被拒绝或忽略。
// 请求号每入口新建并回传，traceparent 与 tracestate 仅作诊断，不参与身份、授权或幂等判定。
// identity.RequestID 覆盖协议层预生成请求号，使验权后响应与错误共用同一请求号。
// gate 区分外围子系统未启用、已启用但依赖不可用、明确拒绝与授权后真实空结果。
// 项目域未启用返回 503003 必需依赖不可用；研发域未启用但项目域已启用返回 503002。
// 研发域动作额外要求可信 ProjectID 通过 validID，缺失返回 403001，避免跨项目事实混用。
// 研发启用以项目启用为前置，项目域停用时研发亦不得新受理或派发，宿主故障不传播到普通办公链路。

// 【写操作与严格解码】
// createProject、bindProjectService、recordDecision、createSpecBinding 都先 StrictDecode 再 RequireKey。
// StrictDecode 拒绝未知字段、重复键、超过 64 KiB 的 JSON 与尾部多余值，不宽松解码或截断降级。
// RequireKey 强制 1–128 ASCII 的 Idempotency-Key，缺头返回 400002、非规范返回 400003。
// RequireIfMatch 只接受单个强标签，不接受星号、弱标签或列表，修订失配由应用层收敛为 412001。
// bindingInput 只含 service_ref、relation 与可选 reason，未知字段一律被严格解码拒绝。
// recordTraceRelation 不要求幂等键头，因为源事件去重以 source_event_id 为原键在应用层完成。
// queryLimit 解析 limit，缺省 50、范围 1–100，越界按 400003 拒绝，不返回未授权总数。
// getTraceability 只在非公开投影时读取 requirement_version_id、binding_id 与 delivery_round 私有扩展字段。
// delivery_round 非正整数或无法解析时返回 400003，不把非法值归零后继续查询。
// projection=public 时忽略全部私有扩展参数，公开响应仍按固定五字段投影，不新增候选分页。
// separable=false 表达内容无法安全分割，交由用例整段拒绝，不泄露无权项数量或异常原因。

// 【信封、错误码与失败语义】
// WriteSuccess 输出恰为 code／message／data 的三字段信封，成功码为 0、message 为 success。
// writeHeaders 统一返回 X-Request-ID 与 no-store，Location／ETag 只在成功回执出现。
// WriteError 从 specconst.CodeOf 取码与安全描述、从 StatusOf 取状态，401 时追加 Bearer 质询。
// 同步错误满足 floor(code/1000)==实际 HTTP 状态码，传输层只取码映射、不猜码、不另造错误框架。
// 异常返回 MUST 同时带已登记六位码与错误描述；原因链只供 Unwrap 诊断，不进响应正文。
// 依赖不可用返回 503002／503003 与错误描述并失败关闭，不返回 403001、成功空列表或零值。
// 明确拒绝用 403001，对象不存在或不可见用 404001，状态冲突用 409001，同键异参用 409002。
// 参数格式与取值分别用 400001／400003，缺必填参数或请求头用 400002，等待上游超时用 504001。
// 授权且权威可用但确实无可见项时由用例返回成功空 items 与 next_cursor:null，不与失败关闭混用。
// 无法安全完整投影时由 PublicProjection 返回已有状态冲突或依赖错误，不制造 Ref 或空证据。
// 无法可靠分割内容时整段拒绝，未知权限失败关闭，不泄露无权项数量、摘要或异常原因。

// 【并发与事务边界】
// 传输层不持业务锁、不开事务、不写 *_operation，所有写命令经应用端口进入各自本域串行段。
// 每次请求重新验权与重新取可信作用域，重放与读取都不复用上一次的身份或缓存许可。
// 同键同参恢复由应用层 Runner 完成，Location 与 ETag 原样回传，不在本层改写状态码。
// 外部权威调用在两域本域事务外，传输层不编排跨领域事务、不跨库 JOIN 或不共享写角色。
// 两域应用服务由 Ports 分别注入，组内交接经应用端口在线核验，不因同进程部署跳过验权。

// 【候选默认关闭与 GATE_PENDING】
// 3 项验收提交目录缺项、2 项跨域交接标识映射、15 项逐接口线规与机器稿 UNSIGNED 不注册路由。
// startIndexRun 兼容记录、SEQ-11 研发只读分析入口、29 startDevTask 与群聊／企业集成保持候选关闭。
// 不生成生产客户端、不新增公开操作、路径或操作标识，不提级 RC-G1–RC-G5／RDDB-G*／P0-12。
// 台账复核应无条目被提级或勾选，正式文档、机器稿与 openspec/specs/ 主规格无改写 diff。
// 静态校验、隔离测试与 openspec validate --strict 只证明材料满足工具校验，不解除门禁。

// 【证据分级与阻塞项】
// 四级证据按模拟、真实组件集成、隔离端到端、正式验收标注；联调入口是隔离端到端级证据。
// 真实 mTLS 网关、Identity 受众适配、两库正式角色与外部权威回执均未授予，只交付隔离 Fake。
// 04 §5 的手写 Go 约束与六项开发线门禁按 D12 执行，跳过用例与缺失夹具精确标注条件与证据级别。
// 本层交付开发线实现口径与可复验证据，不宣称责任域联签、契约冻结、真实联验或生产放行。

// 【12 项操作的窄端口绑定】
// createProject 严格解码 CreateProjectInput 并要求幂等键，交给项目应用服务建档。
// bindProjectService 从路径取 project_id，从正文取 service_ref 与 relation，交给项目应用服务绑定。
// getProjectServiceBinding 按 project_id 与 binding_id 精确读取并回读当前资源权限。
// listProjects 先解析 limit 再交给项目应用服务，成功后经 PublicProjection 按固定 Schema 核验。
// getProject 与 getDecision 直接回传应用服务的读取结果，不新增公开字段或改写状态码。
// listProjectServices 交给项目应用服务逐条过滤可见关系，同样经 PublicProjection 核验。
// recordDecision 严格解码 DecisionInput 并要求幂等键，交由项目应用服务登记具名决议。
// createSpecBinding 严格解码 SpecBindingInput 并要求幂等键，交由研发应用服务创建绑定。
// getSpecBinding 按 requirement_id 与 binding_id 精确读取，并传入可信 ProjectID 供在线核验。
// recordTraceRelation 严格解码 TraceInput 后交给研发应用服务按 source_event_id 去重。
// getTraceability 依据 projection 参数区分公开固定投影与私有扩展查询，避免私有字段进入公开响应。
// 每个 handlerFunc 都接收 contract.Identity 与路径参数，不自行读取自报租户、环境或受众。

// 【RDCA 场景在协议层的落点】
// RDCA-01 同宿主分域路由：GET /internal/v1/projects 由项目域装配，traceability 由研发域装配。
// RDCA-01 目录缺项与候选注册：FindRoute 不命中候选路径，NewHandler 的装配点没有候选操作标识。
// RDCA-02 授权依赖不可用：Authenticate 或 gate 失败返回 503002／503003 而非 403001 或空列表。
// RDCA-02 405 协议层例外：WriteMethodNotAllowed 输出无正文 405 与 Allow 及公共头。
// RDCA-03 自报作用域与伪造追踪头：Authenticate 拒绝自报头、新建请求号并忽略不可信 traceparent。
// RDCA-03 受众不匹配：宿主受众与领域动作同时核验，不因同宿主部署而放行。
// RDCA-04 分派同键异参：RequireKey 取原键，Runner 在应用层返回 409002，本层只映射状态。
// RDCA-04 提交结果未知：按原键与原输入摘要查证的语义不下沉到传输层，本层不换键重做。
// RDCA-05 尾斜杠与重复编码：validPath 与 MatchPath 拒绝变体，返回 404001 且不触发业务写入。
// RDCA-05 超长与越界参数：StrictDecode 与 queryLimit 分别收敛为 400001／400003。
// RDCA-06 私有扩展影响公开投影：projection=public 时忽略私有查询参数，公开响应只含固定五字段。
// RDCA-06 无法安全完整投影：PublicProjection 返回 409001 或依赖错误，不制造 Ref 或空证据。
// RDCA-07 停用与故障：gate 区分未启用与依赖不可用，失败关闭且不回落旧授权或缓存许可。
// RDCA-07 真实空结果：由应用用例返回成功空 items 与 next_cursor:null，不与失败关闭混用。

// 【RDHA 场景在协议层的落点】
// RDHA-01 缺必需配置与单监听装配由组合根裁决，本层只接受已注入的单一 Handler。
// RDHA-02 反向依赖注入由架构红线断言拦截，本层不导入任何仓储实现或研发域传输设施。
// RDHA-02 组内端口交接经应用端口在线核验，本层不因同进程部署跳过身份或受众检查。
// RDHA-03 研发域停用时 gate 返回 503002，项目域读取与办公流程仍可正常服务。
// RDHA-03 项目域停用时研发动作失败关闭且不得由项目域代写或返回空列表。
// RDHA-05 同键同参与异参由 Runner 恢复或拒绝，本层原样回传 Location 与 ETag。
// RDHA-06 跨层包装沿用原码与安全描述，裸错误上抛由静态断言非零退出，不从文案猜码。
// RDHA-07 候选注册尝试被忽略且台账仍 GATE_PENDING，不借 06／07／26／29 代办。
// RDHA-08 静态检查反例注入与基线通过记录按 D12 执行，不以一次性改写存量凑注释比例。
// RDHA-09 方案与代码口径差异按文档为准登记并请确认，不改文档正文或门禁状态。

// 【门禁台账与证据复核】
// ACCEPTANCE_DIRECTORY_GAPS、INTERFACE_LINE_SPECS_15、CROSS_DOMAIN_ID_MAPPING 与 MACHINE_DRAFT_UNSIGNED 仍关闭。
// START_INDEX_RUN_COMPAT、SEQ_11_READONLY_ANALYSIS、DEFERRED_SCOPE 与 TWO_DB_FORMAL_ROLES 保持 GATE_PENDING。
// RC_J01_RC_J08、RC_G1_RC_G5、RDDB_Q1_Q5_G1_G3、P0_12_P1_12_REL 与 JOINT_REVIEW_3A_3G 只登记。
// ACCEPTANCE_GRADE_4 的正式验收级不由隔离端到端断言升格，责任域为验收责任域。
// 六项门禁输出齐全、跳过用例与缺失外部夹具精确标注条件与证据级别，不以 t.Skip 当作通过。
// 联调入口覆盖正常／无权／撤权／过期／重复／失败边界与复测收尾，报告按四级标注且不含敏感正文。
// 密钥明文、令牌、证明原文、需求与规格敏感正文不进入日志、响应诊断字段或测试报告。
// 设计侧判据核对只输出逐项状态、差异与责任域，不勾选签认、不解除 GATE_PENDING。
// 43 个需求与 86 个场景按所属包分配展开，本层只承接 RDCA 与 RDHA 的协议侧可判定断言。
// docs/contract-catalog.md 的 12 项操作标识与 Handler.routes 的键一一对应，不新增或改写操作标识。
// 本文件全部为简体中文注释，package 声明之外不含可执行代码，也不含 //go: 指令或文档链接。
// 每行不超过 120 列，中文有效注释按模块汇总不低于非空行的 30%，本文件是为该缺口补写的包注释。
