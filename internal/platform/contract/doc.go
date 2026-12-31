// 契约平台包提供宿主逐操作目录、三字段信封、可信身份、严格解码、幂等条件写与持久命令公共线规。
// 它只实现公共约定与目录登记，不承载两域任何业务写入事实，也不决定某个领域的权威归属。
package contract

// 【职责与权威边界】
// 按设计 D3，目录按 (method, path, 归属域, 契约状态, 候选开关) 建立，方法与路径绑定唯一业务域。
// 不靠 URL 前缀、宿主身份或目录状态推断领域权限；研发域动作仍须在线核验当前项目授权与确切需求版本。
// 本包是目录与公共线规的单一代码来源，docs/contract-catalog.md 与台账按同一组标识复核，不建第二套目录。
// 公开 V1.0.10 只作只读投影核验，私有扩展查询字段与返回项只属 /internal/v1 候选。
// specconst 提供已登记六位码与安全描述，本包只调用带码错误设施，不另造错误框架或散落码字面量。
// 两域仓储、外部权威适配与事务实现都不在本包内；调用方定义端口、组合根构造注入，本包不反向依赖业务层。
// 公共约定来自 API 主分册 §1–§4、三份模块附件与领域公共约定，字段级线规以文档为准，代码只作适配。
// 用户裁决的异常返回形态是「异常同时带错误码与错误描述」，同步错误满足 floor(code/1000)==HTTP。

// 【目录状态与代码侧候选台账】
// StatusPrivateCandidate、StatusPublicProjection 与 StatusDesignBaseline 是目录状态标注，不等于已上线。
// GatePending 是候选条目的固定状态，代码侧与 docs/gate-pending.md 的开关清单同步修改，单侧开启视为越权提级。
// createProject 与 bindProjectService 是项目域新私有候选，getProjectServiceBinding 精确读取服务关系。
// listProjects、getProject、listProjectServices 是公开投影候选，只按控制面公开固定 Schema 核验。
// recordDecision 与 getDecision 也是公开投影候选，决议只作项目范围具名记录，不代替批准或验收事实。
// createSpecBinding 与 getSpecBinding 归研发协作域，分别创建与精确读取规格绑定。
// recordTraceRelation 与 getTraceability 归研发协作域，分别登记源事件去重关系与聚合当前适用证据。
// 12 项 HostRoutes 中项目空间 8 项、研发协作域 4 项，每项 Candidate 恒为 false。
// Lookup 按方法与路径精确查目录，RoutesForMethod 给出同一路径已声明方法供 405 的 Allow 头使用。
// MatchPath 匹配目录模板并提取路径参数，参数 id 必须满足 1–128 ASCII 且不含路径分隔符或空白。
// FindRoute 命中目录时排除候选与目录缺项，返回路由与参数；候选路径一律不命中，不生成生产客户端。
// CandidateCatalog 逐条登记 submitRequirementAcceptance、getAcceptanceSubmission 与 getAcceptanceInputs 三项缺项。
// acceptRdTask 与 requestPrivateRequirementReview 登记为 2 项跨域交接标识映射，不借其他操作代办。
// startIndexRun 登记为集中索引延期兼容记录，x-review-status: UNSIGNED 登记为机器稿待联签状态。
// RC-J01–RC-J08、RC-G1–RC-G5、RDDB-Q1–RDDB-G3 与 P0-12／P1-12／REL-* 分别登记送审口径与门禁。
// group-chat／enterprise-integration／external-project 登记为本期范围延期，不作为首验前置。
// 每条 Candidate 带 Kind、Owner 与 Evidence 字段，写清登记内容、责任域与所需证据，不写成结论。
// CandidateEnabled 对任意操作恒定返回 false：候选注册尝试被忽略且台账不提级，显式启用请求不改变状态。

// 【RDCA-01 宿主逐操作目录与分域装配】
// WHEN 请求分别命中 GET /internal/v1/projects 与 GET /internal/v1/requirements/{requirement_id}/traceability，
// THEN 前者由项目管理域装配、后者由研发协作域装配，且研发域动作先校验当前项目授权与确切需求版本。
// WHEN 装配试图注册 submitRequirementAcceptance 等 3 项验收提交目录缺项或 startIndexRun 旧索引候选，
// THEN 目录登记为「私有候选／目录缺项待联签」并保持默认关闭，不注册路由、不生成生产客户端。
// 该需求的责任域是接口负责人与研发协作，所需证据为完整内部 OpenAPI 与逐接口线规送审签认单。

// 【RDCA-02 三字段信封与六位错误码】
// Envelope 顶层恰为 code（整数，成功 0）、message（字符串，成功 success）与 data（对象或 null）。
// WHEN 动作所需的身份、权限、项目或研发权威不可用，而非主体有效但明确无权，
// THEN 返回 503／503002 与错误描述并失败关闭，不返回 403001、不返回成功空列表或零值。
// WHEN 请求命中已登记路径但方法未声明，THEN 返回无正文 405 且带 Allow、X-Request-ID 与 no-store，
// 不套三字段信封、不自造错误码；WriteMethodNotAllowed 是这一协议层例外的唯一实现。
// WriteSuccess 输出成功信封并带公共头，Location 与 ETag 只在成功回执出现，不把 202 当执行成功。
// WriteError 以 CodeOf 取码与描述、以 StatusOf 取状态，401 时追加 Bearer 质询，原因链不进响应正文。
// 责任域为错误码维护方与接口规范，所需证据为已登记码表核对与双向契约测试。

// 【RDCA-03 可信身份、受众与公共头】
// Identity 只取可信服务上下文：租户、环境、主体与受众均不采信报文自报值，作用域由认证适配器提供。
// Authenticate 同时核验 mTLS 服务身份、宿主受众与准确领域动作，受众必须是 dashu-rd 加操作标识。
// WHEN 请求体或自定义头自报 tenant_id／environment_ref 并携带伪造 X-Request-ID 与不可信 traceparent，
// THEN 作用域只取可信上下文、请求号由宿主新建并回传，追踪上下文重建或忽略且不影响验权。
// WHEN 调用方以其他服务的受众或员工委托直接调用研发协作域私有动作，
// THEN 宿主受众与领域动作同时核验并拒绝，不因同宿主部署放行、不复用其他服务受众。
// newRequestID 每入口生成不可预测请求号，NewRequestID 供协议层例外与验权前拒绝使用。
// sanitizeTrace 只接受规范 W3C traceparent，traceparent 与 tracestate 仅作诊断且不参与幂等判定。
// writeHeaders 统一返回 X-Request-ID 与 Cache-Control: no-store，凭据、证明原文与敏感正文不进诊断字段。

// 【RDCA-04 幂等键域、条件写与原键查证】
// 适用写操作强制 Idempotency-Key 1–128 ASCII，键域为租户＋环境＋可信调用方＋操作＋原键＋规范化参数摘要。
// RequireKey 读取幂等键，ValidateKey 拒绝空值与非规范字符；RequireIfMatch 读取条件修改的单个强标签。
// ValidateIfMatch 不接受逗号列表、W/ 弱标签、星号或不匹配强标签格式的取值，失败为 400002／400003。
// WHEN 首次分派以同一 Idempotency-Key 改派其他成员或替换原 If-Match，
// THEN 返回 409／409002 且原分派不变，不自动换键、不覆盖新负责人，重复先验当前权限。
// WHEN 建档或分派响应丢失、或依赖返回 504001／503003 而未确认写入结果，
// THEN 按原键、原 assignment_id 与原输入摘要查证，不换键重做、不另建需求、不伪造成功。
// 同键同参恢复原状态码、正文、Location 与 ETag；修订失配返回 412001，未知提交不推断为未执行。
// Idempotency-Key 长度 16–128 与 1–128 ASCII 的差异登记为协议待联签，需 RC-G2／RC-G3 签认。
// 幂等保留窗口候选至少 7 天尚未联签，本包不自行编号、不补造冻结字段、不宽松解码。

// 【RDCA-05 严格解码、路径策略与载荷上限】
// StrictDecode 拒绝未知字段、重复键、非规范 id／digest／positive_int、可空字段误传与尾部多余 JSON 值。
// rejectDuplicateKeys 逐层扫描对象栈并拒绝重复键，不宽松接纳最后一个取值；skipValue 维护对象栈。
// 上限取附件 §1：64 KiB JSON、id 1–128 ASCII、short 1–256、text 1–4096、UTC RFC3339 时点。
// DigestPrefix 为 sha256:，DigestLength 为 71，ValidateDigest 只接受 64 位小写十六进制后缀。
// ValidateCommit 只接受 40 或 64 位完整对象 ID，ValidateUUIDv4 校验预先生成的 assignment_id／submission_id。
// ValidateLimit 令 limit 缺省 50、范围 1–100，逐页验权并使用稳定游标，不返回未授权总数。
// WHEN 请求以尾斜杠、大小写变体或重复编码试图命中另一资源，THEN 返回 404／404001 而非重写、重定向
// 或二次解码，且不触发业务写入；传输层 validPath 与 MatchPath 共同实施该路径策略。
// WHEN JSON 请求超过 64 KiB、limit 超过 100 或摘要不满足 71 字符格式，
// THEN 按 400001／400003 与错误描述拒绝，不截断降级、不返回未授权总数。
// Digest 用零字节分隔规范化字段后计算 SHA-256，NormalizePaths 排序去重路径，摘要与存储共用同一规范。

// 【RDCA-06 公开只读投影边界】
// PublicProjection 按控制面公开 V1.0.10 固定 Schema 投影 getTraceability 的五字段。
// WHEN 公开 getTraceability 请求夹带 requirement_version_id／delivery_round／binding_id 私有查询参数，
// THEN 忽略或拒绝该私有候选输入，公开响应仍按固定五字段投影，不新增候选分页或字段形状。
// WHEN 无规格、内容不可安全分割或必要权威未知，公开投影无法按固定 Schema 表达，
// THEN 返回已有状态冲突或对应依赖错误，不制造 Ref、不拼凑空证据、不宣称 COMPLETE。
// 公开数组各至多 100，超限不宣称全集、不用于验收放行；INDEX 仅历史，不凭关系类型生成证据。
// 投影范围只覆盖 listProjects、getProject、listProjectServices、getTraceability、recordDecision 与 getDecision。

// 【RDCA-07 依赖失败关闭与错误分级】
// 需区分「外围子系统未启用」「已启用但依赖不可用」「明确拒绝」「授权后的真实空结果」四种情况。
// WHEN 项目管理域未启用，或其身份／权限／资源权威返回不可用，
// THEN 返回区分未启用与依赖不可用的正式依赖错误并失败关闭，不回落旧授权、缓存许可、空列表或假数据。
// WHEN 当前主体已获授权且权威可用，但项目下确实没有可见需求，
// THEN 返回成功空 items 与 next_cursor:null，不把该成功空结果与失败关闭混用、不泄露无权项数量。
// 已登记码表覆盖 400001／400002／400003、401001／401002、403001、404001、409001／409002、412001、
// 429001／429002、500001、503001–503004 与 504001，只按表选码，不自行编号或推定冻结值。

// 【持久命令与事务并发边界】
// OperationRecord 是两域 *_operation 表的公共形状：作用域、主体、种类、键、摘要、状态、状态码、
// 正文、Location、ETag、最小审计意图与追踪引用，本域事务内原子写入这四要素。
// Command 的输入坐标绑定路径、原键、Body 与条件头；command 由各应用层生成规范化摘要后交给 Runner。
// Runner 以 sync.Mutex 串行裁决同域命令，domainKey 由作用域键、命令种类与原键拼成，键域跨租户隔离。
// Run 先验键与摘要再执行本域条件写：同键异参返回 409002，RECONCILING 返回 503003，
// CONFIRMED 恢复原状态码／正文／Location／ETag，未决命令保持待核对并失败关闭。
// MarkReconciling 登记已知未决的持久命令，不清除原键、不换键重做；按 D8，不给未决命令加 TTL 自动清理。
// 每次重放与读取重新验权；建档／分派、归档／新受理、绑定／换版、解绑／撤权按当前修订串行裁决。
// 外部调用（资源中心、Identity、任务中心、审批、Git、成果、审计）一律在本域事务外，不组跨领域事务。
// OperationStore 由各域仓储实现，Save 失败按 503001 包装，未知提交结果按原键查证而非换键重做。
// ErrImmutableVersion 表示不可变版本已存在，禁止原地更新或复用 version_seq，收敛为 409001。

// 【带码错误与失败语义】
// 各层 error 自带已登记码、可安全展示描述与 Unwrap 原因链，传输层只取码映射、不猜码、不另造框架。
// 裸 errors.New／fmt.Errorf 跨层上抛或使用未登记编号由静态断言非零退出，不接受从文案猜码作为替代。
// 带码错误经应用层包装后到达传输层时沿用原码与可展示描述，原因链原文不进响应正文。
// 无法可靠分割内容时整段拒绝，未知权限失败关闭，不泄露无权项数量、摘要或异常原因。
// 405 与未知路径分别按协议层例外和 404001 处置；未知路径不触发业务写入，也不自造错误码。

// 【候选默认关闭与 GATE_PENDING】
// 3 项验收提交目录缺项、15 项逐接口线规、2 项跨域交接标识映射、机器稿 UNSIGNED 与 10 条 gaps 保持待签。
// 登记候选不注册路由、不生成生产客户端、不提级 RC-G1–RC-G5／RDDB-G*／P0-12，也不新增公开操作。
// 不借控制面 previewTask／startTask 或 06／07／26／29 代办研发发起绑定，不挂 startIndexRun。
// 交付前复核台账与候选开关应无条目被提级或勾选，正式文档、机器稿与 openspec/specs/ 主规格无改写 diff。
// 设计定稿不等于启用，清单 :23-26 的「设计定稿（仅设计基线）」口径不因目录骨架齐备而改变。

// 【六类冲突与差异登记】
// 归属冲突：两域权威、BFF 零业务库、Git／任务／审批／成果／资源各持唯一权威，DCG Q3／Q6 名实不符。
// 方案候选状态：§3 逻辑实体／迁移对象仍是候选而非可执行 DDL，两份 schema.sql 仍标「评审稿，非冻结」。
// 目录口径冲突：02 §1／§5 与归档设计仍写统一根 <库名>.sql 与 13 份基线名，check_layout.py 已登记废弃。
// 协议待联签：Idempotency-Key 长度口径、绑定摘要规范化字节规则、acceptance_owner_ref 类型与保留窗口。
// 门禁冲突：RC-G*、RDDB-G*、P0-12／P1-12／REL-*、联合复审 3a–3g 与研发只读分析入口全部待签。
// 历史证据冲突：归档 rd-db／research-api 增量规格未并入主规格，旧索引附件 545 行与兼容记录并存。
// 逐条写登记内容、默认阻断、责任域与所需证据；原则上以正式技术方案文档为准，发现不合理先请用户确认。
// 不以历史评审稿、试点表名或候选字段反推规范，不静默改写文档正文，不宣称责任域联签或契约冻结。
// 编号另起为 RDCA／RDPS／RDRL／RDSB／RDTR／RDHA，避开归档 RDDB-* 与 RC-*，不启用通配执行。

// 【证据分级与阻塞项】
// 目录与公共线规可给出模拟与隔离端到端证据，四级证据依次为模拟、真实组件集成、隔离端到端、正式验收。
// 完整内部 OpenAPI、双向契约测试、逐接口线规送审签认单与公开入口联签仍由契约联签方给出首份交付物。
// 真实受众签名、TLS/CA、秘密引用与两库正式角色未授予；缺真实组件集成与正式验收级证据。
// 静态检查脚本按 04 §5 覆盖 gofmt、≤120 列、函数 ≤80 行、中文有效注释 ≥30%、表驱动 t.Run 与禁用运行时打桩依赖。
// 反例注入超长行、超长函数、裸错误上抛或运行时打桩依赖应令静态检查非零退出，且不以改写存量凑注释比例。
// go test ./... -count=1、go vet ./...、go test -race ./... 与 openspec validate --strict 是开发线门禁。
// 跳过用例与缺失外部夹具精确标注条件与证据级别，不以 t.Skip 当作通过；归档 ≠ 解除 ≠ 启用。

// 【目录逐项与公共线规的实现对照】
// POST /internal/v1/projects 绑定 createProject，由项目域建档并同事务产生唯一 OWNER。
// POST /internal/v1/projects/{project_id}/service-bindings 绑定 bindProjectService，主责唯一不隐式替换。
// GET /internal/v1/projects/{project_id}/service-bindings/{binding_id} 精确读取关系并回读资源权限。
// GET /internal/v1/projects 与 GET /internal/v1/projects/{project_id} 分别投影列表与项目元数据。
// GET /internal/v1/projects/{project_id}/services 只列当前有权且资源中心可见的关系引用。
// POST /internal/v1/projects/{project_id}/decisions 与 GET 对应子路径登记与读取项目范围具名决议。
// POST /internal/v1/requirements/{requirement_id}/spec-bindings 创建绑定，不批准、不派发、不签凭据。
// GET 同一子路径按 requirement_id 与 binding_id 精确读取，每次读取重新验权并标注旧绑定不可用于当前动作。
// POST /internal/v1/requirements/{requirement_id}/trace-relations 按 source_event_id 去重登记关系。
// GET /internal/v1/requirements/{requirement_id}/traceability 省略参数时按权威确定当前对象，不按时间猜测。
// 目录项 Route 的 Domain 只能取 project_management 或 rd_collaboration，不引入第三个业务域标识。
// 目录项 Status 与 Candidate 分离：状态标注契约成熟度，候选开关只表达是否注册为实际路由。

// 【格式与解码设施的设计意图】
// Scope.Key 以环境、租户、主体拼作用域组合键，供两库各表作用域唯一约束与命令键域共用。
// validID 判定不透明 id 的 1–128 ASCII 与字符集，ValidateID 把它收敛为 400003 带码异常。
// ValidateShort 校验 short 分档，ValidateText 去除首尾空白后要求非空且不超过 text 分档。
// ValidateKey 对空键返回 400002 缺必填参数或请求头，对非规范键返回 400003，只读操作不调用。
// ValidateLimit 对 0 值给出 DefaultLimit，越界返回 400003，不把越界值截断为 100 后继续服务。
// ValidateDigest 先比 71 字符长度再比 sha256: 加 64 位小写十六进制，避免过长报文进入摘要比较。
// ValidateUUIDv4 用版本位 4 与变体位约束调用方预先生成的分派 ID 与提交 ID，服务端不代生成。
// StrictDecode 用 io.LimitReader 限制 64 KiB 加 1 字节，读取后再判长度，避免无界读取与静默截断。
// DisallowUnknownFields 与尾部多余值检查共同拒绝宽松解码；DecodeBytes 供应用层复用同一严格语义。
// rejectDuplicateKeys 以 json.Decoder.Token 维护 map 栈，遇到重复键立刻返回 400001 而不取最后值。
// skipValue 对嵌套对象或数组递归调用重复键扫描，标量值直接跳过，避免把子结构当作已校验内容。
// Digest 对每个字段追加零字节分隔符再哈希，防止字段拼接边界歧义导致不同输入算得同一摘要。
// NormalizePaths 先以集合去重再排序，令绑定摘要与幂等参数摘要不依赖客户端提交顺序。

// 【信封与身份设施的设计意图】
// Envelope 的三个字段无 omitempty，data 为 null 时仍显式输出，避免成功与失败响应形状漂移。
// Result 携带 Status、Data、Location 与 ETag，StatusCode 由应用层用例给出，传输层不自行改写。
// writeHeaders 只在成功回执设置 Location 与 ETag，错误响应不夹带条件写标签造成误判。
// WriteSuccess 设置 application/json 后输出成功信封，Content-Type 具名常量避免各层重复字面值。
// WriteError 对 401 附加 WWW-Authenticate: Bearer，其余状态由 StatusOf 从登记码表映射。
// PublicProjection 对非 getTraceability 的 kind 在 data 为 nil 时返回 503003，不输出空对象假数据。
// getTraceability 的公开投影固定为 requirement_id、requirement_version_id、spec、evidence、completeness。
// 投影缺少 requirement_version_id 或 evidence 超过 MaxLimit 时返回 409001，不改字段形状或宣称全集。
// Authenticate 对自报 X-Tenant-Id／X-Environment-Ref 直接返回 403001，再核验可信头四项是否齐备。
// 可信租户、环境与主体都须通过 validID，缺失返回 401001，受众或动作不匹配返回 403001。
// audienceOf 只解析 Bearer 前缀后的短期凭据文本，正式签名与 mTLS 由外部适配器承担，本包不签发凭据。
// sanitizeTrace 对不符合正则的 traceparent 返回空串，追踪引用只进入 OperationRecord.TraceRef 供诊断。

// 【登记码到状态的映射口径】
// 400001、400002 与 400003 映射到 400；401001 与 401002 映射到 401；403001 映射到 403。
// 404001 映射到 404；409001 与 409002 映射到 409；412001 映射到 412；429001 与 429002 映射到 429。
// 500001 映射到 500；503001、503002、503003 与 503004 映射到 503；504001 映射到 504。
// StatusOf 对未登记编号回落到 500001 的状态，Registered 与 description 共同保证未知编号不向外扩散。
// CodeOf 的第三返回值 ok 表达是否找到带码错误，无码错误仍收敛为 500001 的安全描述再输出。
// Wrap 在原因链已有 Fault 时复制原码与原描述并把原错误挂到 cause，不把原因链文本写进 message。
// Fail 把上游原文只放在 cause 中，Error 输出码与安全文案，日志与响应都不含凭据或敏感正文。

// 【RDHA 场景在本包的落点】
// RDHA-05 要求两张 *_operation 原子写命令状态、规范化请求摘要、稳定回执与最小审计意图，见 OperationRecord。
// WHEN 持久命令以同键同参重放、随后以同键异参重试，THEN 先恢复原回执再对异参返回 409002。
// WHEN 需求换版与创建绑定并发到达同一需求修订，THEN 只有与当前修订一致者提交，
// 旧绑定同事务转 SUPERSEDED，未决命令保持 RECONCILING 并按原键查证。
// RDHA-06 要求层间错误自带已登记码、安全描述与 Unwrap 原因链，裸错误上抛由静态断言非零退出。
// RDHA-07 要求候选注册尝试被忽略且台账仍 GATE_PENDING，台账复核时无条目被提级或勾选。
// RDHA-08 的静态检查反例注入与基线通过记录，以及 RDHA-09 的方案与代码口径差异登记，均按责任域交接。
// 组内调用与对外 API 执行同一业务验证：同宿主经应用端口交接不跳过权威检查、幂等键域或强条件写。

// 【冲突条目的默认阻断与所需证据】
// 归属冲突默认不跨库 FK／JOIN／共享写账号／跨领域事务、不代判权、不复制项目事实，需归属联签与两库角色围栏实测。
// 方案候选状态默认不把候选写成冻结结构、不启用候选、不改方案正文，需 RDDB-Q3 与结构评审。
// 目录口径冲突默认不恢复统一根、不建别名或第二套基线、不静默改写正式规范，需 RDDB-Q1 同步口径。
// 协议待联签默认不宽松解码、不补造字段、不新增公开操作或正式状态枚举，需 RC-G1–RC-G3 签认。
// 门禁冲突默认全部 GATE_PENDING、候选不注册、不自行编号或推定冻结值，需送审签认单与逐项实测证据。
// 历史证据冲突默认编号另起、不以历史评审稿或试点表名反推规范，需正式验收等级证据与台账复核记录。
// 变更顺序固化为契约改动、清单、主分册／附件、技术方案、时序图、验收清单、代码；代码只作适配且位于末位。

// 【能力增量规格与场景的目录侧归属】
// 6 个能力规格共 43 个需求、86 个可判定 WHEN/THEN 场景，编号另起避免与归档编号混列。
// RDCA-01–07 的 14 个场景由本包目录、信封、身份、线规与投影设施直接承接。
// RDHA-01–09 的 18 个场景由组合根、静态检查脚本、本包命令设施与台账复核共同承接。
// RDPS-01–07、RDRL-01–07 共 28 个场景归项目域应用与仓储，RDSB-01–06 与 RDTR-01–07 共 26 个场景归研发域。
// 每个需求恰有 2 个可判定场景，任务清单逐项回链，不把多个行为塞进一个需求导致场景不可判定。
// 本包只保留公共线规的可判定断言，不替两域判定业务阶段、绑定摘要或证据完备性。
// 静态基线记录开工前仓内仅 2 份 SQL、无 Go 源码，本变更新增的全部手写 Go 文件均进入静态门禁范围。
// docs/style-baseline.txt 为空清单；若后续把某新增文件移出开发线范围，须在此登记并同步任务与证据文件。
// docs/evidence-baseline.md 只登记开发线证据，基线 Go 两项「无法执行」不是通过证据，按阻塞单列并复跑补齐。
// 门禁台账的 14 组候选与开关条目全部为 GATE_PENDING，代码侧 CandidateCatalog 与之标识一致、状态不变。
// 目录骨架齐备、静态断言通过或 openspec validate --strict 有效，都不构成契约冻结、结构冻结或真实联验。
// 公开投影核验只读控制面 V1.0.10，不挂控制面、不写成第 14／15 个已登记逻辑库或 13 个部署单元之外的新单元。
// 正式空库初始化、角色重授与回填不执行；两库正式角色夹具的缺项精确标注条件与证据级别，不用 t.Skip 顶替。
