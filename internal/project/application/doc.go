// 项目域应用层是 RDPS 与 RDRL 两个能力规格的用例承接点，定义调用方端口并串行裁决本域条件写。
// 它持项目建档、名册、资源关系、需求与不可变版本、分派、七态阶段、验收交接与归档恢复的唯一写入行为。
package application

// 【职责与权威边界】
// 按设计 D5，项目域权威覆盖 project_binding、project_service、requirement、requirement_version、
// project_operation 五张表所表达的原生项目、成员名册、SERVICE/CODE 关系、需求与不可变版本、分派与业务阶段。
// 研发域只保存稳定引用，单向依赖本域经应用端口在线回读的当前事实；项目域不复制研发绑定或追溯事实。
// BFF 零业务库，Git、任务中心、审批、成果、资源与身份各持唯一权威，本包不建本地审批权威、不写任务状态。
// 端口由调用方定义、组合根构造注入：Repository 是本域唯一持久化端口，其余为外部权威窄端口。
// 传输层只做取码与映射，本包返回 specconst 带码异常，不散落码字面量、不裸错误上抛、不猜码。
// 公开 V1.0.10 固定 Schema 只作只读投影核验，读取用例不新增公开方法、路径、操作标识或字段。
// 普通办公协作在研发域关闭时仍可独立启用；项目关系只授权协作范围内元数据，不传递源码、环境或审批权限。

// 【目录／状态／错误码口径】
// 命令种类与 project_operation.kind 对齐，不按 12 项宿主目录逐接口扩表，两张 *_operation 是公共持久事实。
// KindProjectCreate、KindProjectArchive、KindProjectRestore 覆盖项目生命周期的条件写与恢复意图。
// KindServiceBind、KindServiceUpdate、KindServiceUnbind 覆盖已登记 SERVICE 关系的绑定、修订与解绑。
// KindRequirementCreate、KindRequirementAssign、KindRequirementRevision 覆盖需求首版、首次分派与换版。
// KindRequirementStage 覆盖业务阶段与验收提交，KindRecoveryIntent 覆盖暂停／取消／重开的持久意图。
// KindDecisionRecord 覆盖项目范围具名决议；每类命令带独立幂等键与规范化请求摘要。
// 失败码分工：400001 拒绝形状错误的负责人字段，400002 缺必填参数，400003 参数值不合法。
// 403001 表示主体有效但明确无权，404001 表示对象不存在或不可见，409001 表示对象状态不允许操作。
// 409002 表示同键异参，412001 表示强 If-Match 修订失配，503001 表示本域持久写失败。
// 503002 表示身份或授权依赖不可用，503003 表示必需依赖不可用，504001 表示等待上游超时。
// 受理状态 202 只表达提交意图已被持久登记，不表达外部权威已确认执行成功。

// 【事务与并发边界】
// Service 持 sync.Mutex 与 contract.Runner，execute 让 Runner 的原键裁决与本域条件写在同一串行段内发生。
// command 生成键域与规范化摘要：种类、原键、作用域键、路径字段与条件头都进入 Digest。
// 每次重放与读取重新验权；Runner 对 CONFIRMED 恢复原状态码、正文、Location 与 ETag。
// 同键异参由 Runner 返回 409002，RECONCILING 返回 503003，未知提交按原键查证而不换键重做。
// 外部调用一律在本域事务外：Directory、Resources、Approval、Clock 由注入端口提供，失败关闭而不清理未决。
// 两域不共享连接、写角色或事务，RDHA-05 要求的原子写命令状态、规范化摘要、稳定回执与最小审计意图由
// project_operation 承接；operationStore 把 Repository 收敛为 Runner 所需的最小 Lookup／Save 接口。
// Clock 由组合根注入，nowUTC 统一 UTC RFC3339 时点，领域层不读取系统时钟以保证同条件复测。
// 建档／分派、归档／新受理、绑定／换版、解绑／撤权按当前修订与强 If-Match 条件写串行裁决。

// 【RDPS-01 原生项目建档与唯一负责人】
// 需求要求在同一本地事务写入原生 project_id、团队引用、唯一 OWNER 成员记录、聚合修订与 ACTIVE 状态。
// 项目名 MUST NOT 作幂等键，建档 MUST NOT 创建任务、送审或派发；201 的 Location 指向可查的项目对象。
// WHEN 具备本租户及团队创建权的主体提交建项目请求，
// THEN 返回 201 与 project_id、revision、my_role 及 Location，同事务只产生一个项目与一个唯一 OWNER。
// WHEN 建档响应丢失且客户端在幂等窗口内以原键原参重放，
// THEN 恢复原 201 回执与同一 project_id，不另建项目、不改写已有修订。
// CreateProjectInput 只含 name、team_ref、description 与可选 assignee_ref 字段，严格解码拒绝未知字段。
// CreateProject 先校验 short 分档与团队 id，再拒绝非空 assignee_ref，避免同一表单预选负责人被写入。
// Directory.CreationAllowed 在线核验团队创建权，未获准返回 403001 而非回落缓存许可。
// 项目 id 由作用域键、团队引用、项目名与原键的摘要派生，已存在同 id 返回 409001 而非隐式覆盖。
// 名册初始只含当前可信主体作为 OWNER，聚合 revision 为 1，PutProject 失败按 503001 包装上抛。
// 若建档外部依赖不可用或提交结果未知，按原键与原输入摘要查证，不另建项目、不伪造成功。
// 默认阻断：不代任务中心创建主任务、不代审批权威送审、不因项目名相同合并两个租户环境的项目。
// 责任域为项目空间与 Identity，所需证据为在线验权回执、同事务唯一 OWNER 断言与真实组件集成证据。

// 【RDPS-02 成员角色、移交与移除】
// 需求要求维护唯一 OWNER／ADMIN／MEMBER 三种角色，ADMIN 只可增删普通成员且不得提权。
// OWNER 移交须原子替换同一租户有效成员并留审计，禁止直接移除或降级唯一 OWNER。
// WHEN ADMIN 尝试将普通成员调整为 ADMIN 或 OWNER，THEN 拒绝且不改变名册修订或角色，不隐式提权。
// WHEN OWNER 移除唯一负责人以外的成员且该成员存在依其委托的在途执行，
// THEN 立即拒绝其新项目访问、待办转待分派、在途执行在下一受控操作前暂停，不自动换人。
// AddMember 只接受 ADMIN 或 MEMBER 目标角色；OWNER 可作任何角色，ADMIN 仅在目标为 MEMBER 时可操作。
// 名册成员资格与员工有效性分开判定：project.Members 与 Directory.ActiveMember 都要通过。
// 已存在成员重复添加返回 409001，名册修订递增后返回强 ETag，不覆盖已有角色。
// RemoveMember 拒绝移除唯一 OWNER，移除其他成员后返回 suspended_delegations 表示委托已暂停。
// TransferOwner 要求当前主体即 OWNER、目标成员为同租户有效员工，随后原子替换 OWNER 并把原 OWNER 降为 ADMIN。
// 名称、成员引用等字段均经 contract.ValidateID 校验，失效成员仅由明确授权的团队管理者接管。
// 并发增员、移交与移除都经过 execute 串行段，按同一名册修订提交，旧修订回执不覆盖名册。
// 默认阻断：不隐式提权、不自动换负责人、不删除历史责任、不把撤权结果推断为已确认。
// 责任域为项目空间、Identity 与任务中心，所需证据为名册修订断言、撤权回执与真实目录权威联验。

// 【RDPS-03 项目资源关系与解绑】
// 需求要求只对已登记 SERVICE／CODE 建立去重关系，主责服务至多一个有效绑定，冲突返回 409001 不隐式替换。
// 条件 PATCH／DELETE 必带强 If-Match 与原键，解绑只把关系转为 UNBOUND，不删除资源或历史证据。
// WHEN 同一项目已有一个有效 PRIMARY 关系时再次绑定另一 SERVICE 为 PRIMARY，
// THEN 返回 409／409001 且原主责不变，不替换、不追加第二个有效主责。
// WHEN 解绑请求携带过期 If-Match，或解绑后执行端试图沿用旧项目委托，
// THEN 分别返回 412／412001 与当前权限拒绝，资源本身不变，历史引用回读重新验权。
// BindService 先以 Resources.Visible 在线核验 SERVICE 可见性，依赖错误按 503003 包装，不可见返回 403001。
// 项目非 ACTIVE 时绑定返回 409001；遍历现有关系时同服务重复绑定与第二个 PRIMARY 都拒绝。
// 关系 id 由作用域键、项目 id、服务引用与原键派生，revision 为 1，Location 指向可查绑定对象。
// UnbindService 按 bindingID 精确定位，强标签不匹配返回 412001，已 UNBOUND 返回 409001。
// 解绑递增关系修订但不删除关系行；PutServiceBinding 失败按 503001 收敛，不用空值掩盖写入故障。
// CodeBinding 只描述项目与已登记 CODE 的关系与修订，不隐含代码访问授权或允许范围越界。
// 关系 MUST NOT 授予源 ACL、仓库或环境权限；研发域 project_code 只是权威关系的稳定引用态。
// 默认阻断：不隐式替换主责、不删除资源或历史证据、不把 Git 路径过滤当安全边界、不以缓存命中代替验权。
// 责任域为项目空间、资源中心与研发协作，所需证据为逐仓验权回执、解绑后旧引用拒绝断言与归属联签。

// 【RDPS-04 需求建档与不可变首版】
// 需求要求在同一事务写入需求聚合、revision=1、不可变 requirement_version_id／version_seq 与验收标准摘要。
// 建档只引用本项目下当前获准资源；请求 MUST NOT 接收负责人字段，MUST NOT 返回 task_id。
// WHEN 客户端在项目空间同一表单预选负责人并请求建档，
// THEN 建档只创建需求及首版、不产生负责人或任务，分派须由 BFF 以独立幂等键另行发起。
// WHEN 普通需求在无主责服务或未关联仓库的项目下建档，
// THEN 建档成功且业务阶段为 UNASSIGNED，但该需求不得发起研发分析或触发研发门禁。
// CreateRequirement 校验 title 与 criteria 的 text 分档，非空 assignee_ref 用 400001 拒绝。
// 项目须为 ACTIVE 且当前主体为名册成员，否则分别返回 409001 与 403001。
// 需求 id 由作用域键、项目 id、标题与原键派生；首版 id 固定带 v1 后缀，version_seq 为 1。
// CriteriaDigest 与版本 Digest 都由服务端计算，PutVersion 先于 PutRequirement 保证首版不可变可回读。
// 首版写入 UNASSIGNED 阶段、空负责人、空主任务 ID，201 返回 project_id、requirement_id、
// requirement_version_id 与 revision 四字段及强 ETag 和需求详情 Location。
// RequirementVersion 追加新行而非原地更新，复用旧 version_seq 或封存版本原地改写一律被 ErrImmutableVersion 拒绝。
// 默认阻断：不接收负责人、不返回 task_id、不派发、不触发研发门禁、不复制任务中心终态。
// 责任域为项目空间与契约联签方，所需证据为四字段回执、不可变版本断言与逐接口线规送审签认单。

// 【RDPS-05 首次分派与原回执查证】
// 需求要求仅对待分派需求按当前强 If-Match 与独立 Idempotency-Key 办理首次分派。
// 请求仅含 assignment_id（UUID v4）、assignee_employee_id（同租户有效成员）与 reason。
// WHEN 两个有权主体以不同 assignment_id 对同一待分派需求并发分派，
// THEN 只有一次成功写入负责人与修订 2，另一次按 409001／412001 拒绝且不覆盖新负责人。
// WHEN 分派响应丢失、客户端按原 assignment_id 查回执后再读需求详情，
// THEN 原回执只证明原提交、当前负责人以需求详情为准；查不到不推定未执行、窗口未知标记「待核对」。
// Assign 校验 UUID v4、成员引用与 reason 文本分档，并把条件头与三个字段一起写入规范化摘要。
// 同一并发边界核对需求修订、UNASSIGNED 阶段、项目 OWNER／ADMIN 权限、员工有效性与名册资格。
// 已存在同 assignment_id 的回执时直接恢复原视图，不重复写入负责人或递增修订。
// 成功后阶段置 READY、负责人置目标成员、修订递增，PutAssignment 与 PutRequirement 在同一串行段内提交。
// AssignmentReceipt 按原分派 ID 精确定位历史回执，查不到返回 404001，不按当前负责人推断原结果。
// assignmentView 只回显分派 ID、项目、需求、版本、被分派人、修订与 UTC 时点，reason 只用于审计不回显。
// 默认阻断：不自动换键、不覆盖新负责人、不换键重做、不把提交未知推断为未执行。
// 责任域为项目空间、任务中心与 Identity，所需证据为并发只一次成功断言、原回执查证与真实目录权威联验。

// 【RDPS-06 归档、恢复与新受理串行裁决】
// 需求要求以同一项目修订串行裁决归档与新受理意图：归档先持久拦新受理并查证在途任务与未决评审，再条件提交。
// 归档后只读、不新提交或派发，授权恢复不自动重启旧任务，已登记的受理意图按原键确认。
// WHEN 归档请求与新的任务受理意图在同一项目修订下并发到达，
// THEN 只有一项按条件写成功；已先登记的受理意图须按原键确认后再提交归档，不把未知视为已清空。
// WHEN 项目处于 ARCHIVED 时提交新需求、分派或研发发起，
// THEN 拒绝且不改变状态或修订，恢复后也不自动重放旧任务。
// Archive 以强 If-Match 核对项目修订，过期返回 412001；存在未决意图时先写 ArchiveKey 并返回 202 待核对。
// pendingIntents 分支保留原状态与修订，不把外部结果未知推断为已清空或已归档。
// 无条件写成功时状态置 ARCHIVED、修订递增并返回新强标签，PutProject 失败按 503001 包装。
// Restore 要求强标签匹配，状态回 ACTIVE、递增修订并清空 ArchiveKey，返回 restarted_tasks 为 false。
// 新受理意图由 KindRecoveryIntent 命令与 RegisterIntent 承载，confirmed 为 false 时只锁意图不推进状态。
// 默认阻断：不自动重放旧任务、不复活已终态任务、不代任务中心查证在途执行、不清除已知未决命令。
// 责任域为项目空间与任务中心，所需证据为归档／受理并发裁决断言、原键确认记录与真实任务权威联验。

// 【RDPS-07 项目数据权限与内容逐项过滤】
// 需求要求项目关系只授权协作范围内元数据，并在详情、搜索、列表摘要、计数、通知、导出及模型上下文逐项过滤。
// 过滤按当前项目范围、评审分派与内容权威交集；无法可靠分割内容时整段拒绝，未知权限失败关闭。
// WHEN 受派外部评审人尝试打开其他需求或超出当前分派有效版本的材料，
// THEN 返回 404001／403001 且不返回任何敏感正文、方案、日志或证据摘要。
// WHEN 列表摘要或导出内容混有当前主体无权查看的段落且无法可靠分割，
// THEN 整段拒绝并失败关闭，不以裁剪后的空页、零值或旧许可兜底。
// ContentScope 表达成员引用、是否外部评审人、需求 ID 与版本 ID 四项过滤坐标。
// visibleProjects 只列当前主体是有效成员且状态 ACTIVE 的项目；ListProjects 排序后按 limit 截断并给空游标。
// ListProjectServices 逐条以 Resources.Visible 回读，依赖错误按 503003 包装，不返回不可见关系数量。
// GetServiceBinding 与 GetDecision 都先验项目成员资格，再按确切 id 读取，无权时隐藏而非返回空摘要。
// GetRequirement 回显当前修订、负责人、阶段与强标签，不复制任务或审批终态；空负责人用 null 表达。
// checkContent 允许名册成员；外部评审人必须匹配当前分派有效版本且需求已有负责人，否则 404001。
// FilterContent 在 separable 为 false 时整段拒绝，requireAuthority 以作用域表达权威可用性，缺项返回 503002。
// requireAuthority 明确只表达可用性，真实权威由注入端口在线判定，不回落旧许可或缓存命中。
// 默认阻断：不泄露无权项数量、摘要或异常原因，不用成功空结果掩盖依赖不可用，不用空页兜底不可分割内容。
// 责任域为项目空间、内容权威与 Identity，所需证据为逐项过滤断言、外部评审越界拒绝与真实权限联验。

// 【RDRL-01 需求业务阶段状态机】
// 需求要求按主方案 §6.1.1 写且只写 UNASSIGNED／READY／IN_PROGRESS／AWAITING_ACCEPTANCE／
// PAUSED／CANCELLED／CLOSED 七态业务阶段；权威决定、证据与当前修订不匹配时不得推进。
// 任务终态、流程结束或远端分支确认 MUST NOT 自动关闭需求，业务状态与执行状态严格分离。
// WHEN 主任务与交付轮次均成功，而审批权威尚无具名验收决定，
// THEN 需求保持 IN_PROGRESS 或 AWAITING_ACCEPTANCE，不写 CLOSED、不复制外域终态。
// WHEN 当前需求负责人成员资格失效或员工撤权，
// THEN 阶段转 UNASSIGNED 并暂停原委托，已有任务与证据保留、历史责任不删除。
// StageChange 先以 domain.IsStage 校验目标阶段，再核对强 If-Match 与当前修订。
// domain.CanTransition 判定状态图合法性，非法迁移返回 409001 而不用宽松兜底迁移。
// requirement.PendingIntent 非空时任何阶段迁移都被 409001 阻断，未决意图必须先按原操作查证。
// 目标为 UNASSIGNED 时清空负责人引用，其余迁移只改阶段与修订，不留半个聚合状态。
// 写入失败按 503001 包装，成功后返回新强 ETag 与阶段、修订，不回显任务终态。
// 默认阻断：不因任务成功、流程结束或分支确认推进阶段，不新增正式状态枚举，不删除历史责任。
// 责任域为项目空间与任务中心，所需证据为状态图迁移表驱动断言与真实任务权威联验记录。

// 【RDRL-02 换版、旧批准失效与迟到回执】
// 需求要求实质变更时生成新的不可变 requirement_version_id／version_seq 与验收标准摘要、递增需求修订。
// 同一 requirement_id 与主任务 ID 保持不变，旧技术批准与旧版本／旧轮次／旧执行代次的迟到回执只留历史。
// WHEN 需求换版成功后收到换版前技术批准或旧执行代次的提交回执，
// THEN 回执登记为历史且当前阶段不被推进，原主任务 ID 不变、不新开主线。
// WHEN 写入方试图原地更新已封存的需求版本或复用旧 version_seq，
// THEN 拒绝且历史版本只读保留，不回退已失效的批准。
// NewVersion 先以 ValidateDigest 校验标准摘要，再把条件头、项目、需求与 criteria 写入规范化命令摘要。
// nextVersionSeq 按需求作用域扫描已封存版本找到第一个空序号，历史版本只读而不原地更新。
// 新版本 ID 带 v 与序号后缀，CriteriaDigest 与版本 Digest 由服务端计算，PutVersion 先于 PutRequirement。
// 当前版本 ID 与标准摘要切换后修订递增；若原阶段为 IN_PROGRESS 或 AWAITING_ACCEPTANCE 则回到 READY。
// 回执显式带 old_approvals_invalidated 为 true，用于表达旧批准已失效而非已被新批准替代。
// 默认阻断：不原地更新封存版本、不复用序号、不新开主线、不推进旧回执对应的当前阶段。
// 责任域为项目空间与审批权威，所需证据为不可变版本断言、旧批准失效回执与真实审批权威联验。

// 【RDRL-03 暂停、取消、重开与持久意图】
// 需求要求按需求修订及持久意图串行判定暂停、取消、重开与新受理。
// 外部结果未知时显示「待核对」并保留原业务阶段、冻结新受影响动作、按原操作查证。
// WHEN 任务权威对暂停或取消的处置结果未知，或通知迟到，
// THEN 保持原阶段与「待核对」状态，不自动重放、续办或显示已取消。
// WHEN 授权人员明确重开 CLOSED 需求，
// THEN 回到 UNASSIGNED 并重新确认负责人和现行批准，保留旧记录，不复活任何已终态任务。
// RegisterIntent 在 confirmed 为 false 时把 action 写入 PendingIntent 并返回 202 与 PENDING_RECONCILIATION。
// confirmed 为 true 时清空意图并返回 CONFIRMED，两种返回都携带原阶段，不宣称已取消或已恢复。
// KindRecoveryIntent 命令与原键绑定，未决意图保持 RECONCILING 语义，不给命令加 TTL 自动清理。
// StageChange 因 PendingIntent 非空而拒绝推进，避免未知外部结果被后续阶段迁移覆盖。
// 默认阻断：不自动重放、不续办、不宣告已取消或已恢复、不复活已终态任务、不以 202 冒充执行成功。
// 责任域为项目空间与任务中心，所需证据为持久意图断言、未知结果失败关闭与真实任务权威回执。

// 【RDRL-04 提交验收与审批只读输入交接】
// 需求要求以独立幂等键与强 If-Match、仅含 submission_id／reason 的请求锁定当前版本、标准摘要、
// 验收责任、原任务、轮次与适用候选证据；研发需求向研发域及各源核对确切候选，普通需求不调用研发域。
// WHEN 审批权威已受理验收提交但尚无具名决定，或提交结果返回 504001，
// THEN 项目域只保留提交意图与审批引用，按原 submission_id 查证，不推进或通过、不换键重提。
// WHEN 审批服务以专用身份读取 getAcceptanceInputs，
// THEN 返回不可变 input_ref、版本、标准摘要、主任务、轮次、候选与证据 Ref 及验收责任，
// 且研发候选引用可核对仓库、ref 与确切 Commit。
// SubmitAcceptance 校验 UUID v4 与 reason 文本分档，命令摘要包含提交 ID、原因与条件头。
// 已存在同 submission_id 的提交时恢复原视图，不重复调用审批端口或生成第二个审批引用。
// AcceptanceInput 只含不可变输入字段与引用，不重复录入证据正文；Approval.Submit 的失败按 504001 包装。
// 提交先写 PENDING_RECONCILIATION 状态与审批引用；仅当 approvalID 非空才把阶段推进到 AWAITING_ACCEPTANCE。
// AcceptanceInputs 由审批专用身份按确切提交 ID 回读，缺失返回 404001，不按最新时间挑提交。
// 本域 MUST NOT 新建本地审批权威，3 项验收提交目录缺项仍只登记不注册，交接经 Approval 端口完成。
// 默认阻断：受理不等于通过、不换键重提、不要求普通需求提供 Git 证据、不建本地审批权威或注册候选路径。
// 责任域为项目空间、审批与控制面，所需证据为审批只读输入线规签认、回执定位字段与 Location 宿主签认。

// 【RDRL-05 关闭与退回条件】
// 需求要求仅在具名验收决定仍匹配当前需求版本、验收标准摘要、交付轮次与同一候选证据时按当前修订条件写 CLOSED。
// 执行者不得代签；证据不全、旧版本或无权不通过，退回须填写原因并回到原需求整改。
// WHEN 已确认候选 Commit、成果版本或测试证据失效，而权威仍可读，
// THEN 原验收请求丧失推进资格、阶段回 IN_PROGRESS 补证；仅暂时读不到权威时保持「待核对」并禁止关闭。
// WHEN 交付执行主体尝试以自己身份提交验收通过决定，
// THEN 明确拒绝，关闭动作只采纳验收人的独立具名决定，且不宣告合并或发布通过。
// CloseRequirement 要求 signerRef 非空且不等于当前可信主体，拒绝执行者代签并返回 403001。
// 需求须处于 AWAITING_ACCEPTANCE，决定中的版本 ID 与标准摘要都须与当前聚合一致，否则 409001。
// ApprovalDecision 未批准时阶段回 READY 并递增修订，返回新强标签供整改后再次提交。
// 批准时阶段置 CLOSED 并递增修订，回执 merge_or_release 恒为 false，验收 MUST NOT 代表 Git 合并或生产发布通过。
// 关闭命令摘要绑定签署人引用与提交 ID，迟到决定不能凭旧版本或旧轮次推进当前阶段。
// 默认阻断：不代签、不采用旧决定、不用空证据关闭、不宣告合并或发布通过、不复制审批权威结论到本域。
// 责任域为项目空间、审批与发布责任域，所需证据为具名决定回执、候选证据有效性核对与正式验收等级记录。

// 【RDRL-06 责任评审与研发门禁分流】
// 需求要求普通需求运行获准办公流程不触发研发门禁；研发分析／交付要求当前主责服务、确切版本、
// 获准仓库与基准 Commit，且各实际修改责任范围均须获批，项目负责人仅协调不代审。
// WHEN 普通项目需求以既有办公入口发起工作流实例，
// THEN 不查询研发规格或追溯、不要求主责服务或仓库，研发域停用也不影响该入口。
// WHEN 调用方借控制面 previewTask／startTask 或 26／29 推断研发发起绑定，
// THEN 不开放发起入口、不借其他操作代办；技术批准只解阻，独立开发受理须显式提交并复核原主线与当前授权。
// DevGate 以 CurrentFact 回读当前事实，主责服务为空、版本为空或阶段为 UNASSIGNED 时返回 409001。
// 批准只解除阻塞，MUST NOT 自动派发或建单；项目负责人不代审，各修改责任范围分别核验。
// CurrentFact 只返回项目 ID、需求 ID、当前版本、修订、阶段、主任务、负责人与主责服务引用，
// 不返回需求正文、规格正文或证据摘要，研发域只消费不改写这些事实。
// 项目非 ACTIVE 时 CurrentFact 返回 409001，研发域的绑定与追溯写入因此失败关闭而非返回空列表。
// SEQ-11 研发只读分析入口与 29 startDevTask 启用条件仍 GATE_PENDING，不注册、不生成 run_id 或索引代次。
// 默认阻断：不把办公流程绑到研发门禁、不代审、不自动派发、不借控制面操作代办发起绑定。
// 责任域为项目空间、研发协作、控制面与任务中心，所需证据为门禁分流断言、逐仓验权与公开入口联签。

// 【RDRL-07 固定主任务与多轮交付引用】
// 需求要求保持研发需求唯一稳定研发主任务 ID，每个明确批准的交付轮次独立锁定需求版本、仓库、
// 基准 Commit、范围与批准；同轮重试复用原分支与原操作，新轮次明确确认且不得用于逃避未决旧推送。
// WHEN 同一交付轮次推送应答丢失或超时，
// THEN 按原操作与同一远端 ref 查证，不换分支、不重发、不另建新轮次规避对账。
// WHEN 需求换版或整改需要新交付轮次，
// THEN 显式确认新轮次并仍沿原主任务，旧分支与旧推送未决状态先对账，旧轮次回执不推进当前阶段。
// DeliveryRound 对 round 小于 1 返回 400003，unresolved 为真时返回 409001 阻止另建轮次。
// 成功回执只含需求 ID、轮次、原操作键与 new_branch 为 false，不生成远端分支名或执行凭据。
// 本域 MUST NOT 保存 delivery_relation 或执行状态，任务终态与 Git 推送事实归各自权威。
// Requirement.MainTaskID 稳定不变；换版只改当前版本与标准摘要，不新开主线或复制任务状态。
// 默认阻断：不换分支、不重发、不另建轮次规避对账、不保存执行状态、不以 HTTP 受理当作推送成功。
// 责任域为项目空间、Git 成果与任务中心，所需证据为同轮重试断言、旧推送对账与真实仓库策略联验。

// 【应用层端口与读取用例的补充口径】
// Repository 的 LookupOperation／PutOperation 把持久命令形状收敛给 Runner，其余方法各对应一张评审稿表。
// Directory 只回答在线成员资格、团队管理者资格与创建权，不返回员工敏感属性或自报作用域。
// Resources.Visible 只回答已登记 SERVICE／CODE 的可见性，不授予源 ACL 或替代逐仓验权。
// Approval.Submit 与 Approval.Decision 分别对应受理与具名决定，两者由外部权威给出且受理不等于通过。
// AcceptanceInput 与 ApprovalDecision 是端口数据形状，字段与正式附件的待联签类型差异按协议待联签登记。
// ProjectFact 与研发域 Fact 字段一一对应，组内端口交接执行同等验权，不因同进程跳过权威检查。
// GetProject 在权威可用性检查失败时返回 503002，与成员无权或对象不可见的 403001／404001 严格区分。
// ListProjects 返回成功空 items 与 next_cursor:null 只在授权且权威可用时成立，不能混用失败关闭。
// nullable 把空负责人、空轮次等字段输出为 null，而不是省略字段或输出零值，保持公开 Schema 稳定。
// GetDecision 只在项目成员范围内返回证据引用与摘要，无权时隐藏对象而不是返回空摘要。
// FilterContent 覆盖详情、搜索、列表摘要、计数、通知、导出与模型上下文的同一过滤坐标。
// nowUTC 使用注入 Clock 的 UTC RFC3339 格式化，避免本机时区影响同条件复测与回执内容。

// 【失败语义与失败关闭汇总】
// 已启用但依赖不可用、明确拒绝、外围子系统未启用与授权后真实空结果是四种互不替代的返回语义。
// 外部权威不可用一律按 503002／503003／504001 失败关闭，不回落旧授权、缓存许可、空列表或假数据。
// 提交未知按原键、原 assignment_id／submission_id 与原输入摘要查证，不换键重做、不伪造成功。
// 无法可靠分割内容时整段拒绝，未知权限失败关闭，不泄露无权项数量、摘要或异常原因。
// 旧版本、旧轮次、旧执行代次回执只留历史，不推进当前阶段；RECONCILING 不视为未执行或已清理。
// 写入故障统一经 specconst.Wrap 收敛到 503001 并保留原因链，原因链原文不进响应正文或日志。

// 【并发边界的逐项实现说明】
// Service.execute 的两层串行是 Runner 的 mu 与 Service 的 mu，前者管原键与回执，后者管本域条件写。
// 读取用例如 AssignmentReceipt、CurrentFact、AcceptanceInputs、GetRequirement、FilterContent 也持同一把 mu。
// 这种设计让隔离端到端断言可以在无真实双 PG 实例时复现并发顺序，但不冒充真实组件集成证据。
// 并发分派只一次成功由「强标签核对＋阶段核对＋修订递增＋同一串行段」四步共同保证。
// 并发归档与新受理都按同一项目修订提交条件写，先登记意图者保留原键，后者按 412001 或 202 待核对处置。
// 需求换版与研发域创建绑定并发时，只有与当前修订一致者提交，项目域 CurrentFact 是在线裁决的唯一入口。
// 解绑与撤权按关系修订与目录成员资格分别串行，旧项目委托不得在下一受控操作前继续生效。
// 每次重放与读取重新验权是 D8 的硬要求，同宿主应用端口交接不跳过身份、受众与作用域检查。
// 两张 *_operation 是本域事务内原子写的公共持久事实，不是逐接口命令表；命令种类不随 15 项线规扩张。
// 已知未决不得清除，提交未知按原键查证；任何自动 TTL 清理都会把未知推断为未执行，故不选。
// 外部调用在事务外意味着受理、目录、资源与时钟结果的迟到不改变已提交的本地条件写。
// 旧轮次、旧执行代次与旧版本回执只登记历史，不触发阶段推进，也不复活已终态任务。
// 名册修订递增与强 ETag 的组合令过期 If-Match 在应用层即可收敛为 412001，不必依赖数据库报错文案。

// 【函数级失败语义补充】
// CreateProject 的 PutProject 成功后返回 Location，重放时 Runner 直接恢复同一 Location 与正文。
// AddMember 与 RemoveMember 都以 KindProjectCreate 类命令配合不同字段摘要登记，键域不因操作相似而合并。
// TransferOwner 要求目标成员同租户有效，且只由当前 OWNER 发起，避免 ADMIN 借移交路径提权。
// BindService 对 Resources.Visible 的错误用 specconst.Wrap 收敛到 503003，不把依赖不可用误报为无权。
// UnbindService 只改 State 与 Revision，PutServiceBinding 失败时没有部分成功的「已解绑」视图。
// CreateRequirement 先写不可变首版再写需求聚合，是为了让后续读取总能回读 version_seq 为 1 的封存行。
// Assign 的 existing 分支返回 StatusOK 与原分派视图，避免同键重放被误判为新一次分派。
// NewVersion 的标准摘要与版本摘要都由服务端计算，客户端提交的摘要字面量不被采信。
// StageChange 对 PendingIntent 的阻断让未知外部结果不会在阶段迁移中被静默吞掉。
// RegisterIntent 的 202 回执明确带 status 与 stage，客户端不会把受理当作已取消或已恢复。
// SubmitAcceptance 在 approvalID 为空时保留 PENDING_RECONCILIATION，不擅自把阶段推进到待验收。
// CloseRequirement 的 merge_or_release 恒为 false，明确验收与 Git 合并、生产发布是不同权威的决定。
// DevGate 只解阻不派发，返回 ProjectFact 供研发域按当前事实继续核验，不签发执行凭据。
// DeliveryRound 的 unresolved 分支把旧推送未决挡在新轮次之前，不另建分支规避对账。
// Archive 的 pendingIntents 分支保留 ArchiveKey 供原键确认，恢复时 Restore 显式清空该键。
// RecordDecision 校验 EvidenceDigest 的 sha256: 格式后写入证据引用与摘要，不复制证据正文进本域。
// ListProjectServices 逐条回读资源可见性，任一依赖错误即整段失败关闭，不返回部分可见列表。
// GetServiceBinding 与 GetDecision 用 404001 隐藏无权对象，避免通过错误码区分对象存在性。
// FilterContent 的 requireAuthority 只检查作用域完整性，真实权限由注入端口在线判定。

// 【候选默认关闭与 GATE_PENDING】
// 3 项验收提交目录缺项只经 Approval 端口交接并留意图，不注册 submitRequirementAcceptance 等路由。
// 2 项跨域交接标识映射 acceptRdTask 与 requestPrivateRequirementReview 不借控制面操作代办。
// 4 批 15 项逐接口线规、机器稿 UNSIGNED、10 条 x-review-gaps 与 3 条 x-catalog-gaps 保持待签。
// SEQ-11 研发只读分析入口、29 startDevTask、startIndexRun 与集中索引兼容记录全部候选关闭。
// 群聊、企业集成、外源项目接入按 D13 延期，本期不注册企业连接入口、不双写外部项目或需求系统。
// RC-G1–RC-G5、RDDB-Q1–Q5／G1–G3、P0-12／P1-12／REL-* 与联合复审 3a–3g 全部 GATE_PENDING。
// 不自行编号、不推定冻结值、不补造字段、不新增公开操作或正式状态枚举，不宣称已验或生产放行。
// 台账与代码清单必须同步修改，任何一侧单独开启都视为越权提级，交付复核应无条目被提级或勾选。

// 【与正式文档的差异登记】
// 原则上以正式技术方案文档为准；发现设计不合理处先请用户确认，不以代码实现反推规范。
// 02 数据库设计规范 §1／§5 与归档设计的统一根 <库名>.sql 表述属目录口径冲突，不改文档正文或建别名。
// 总体方案 V3.5 §2.0.1 与技术方案 §3 的候选逻辑实体、迁移对象不是直接执行的迁移 DDL。
// 两份 schema.sql 仍标「评审稿，非冻结」，130 字段与 81 条命名约束只读对齐，不新增迁移或第二套基线。
// DCG Q3／Q6 独立候选库名实不符、13 库／7 工程标识与 12 部署单元计数属归属冲突，不在此裁定。
// 机器稿 1830 行仍 x-review-status: UNSIGNED，8 块 10 条 x-review-gaps 与 10 条建议保持原状态。
// Idempotency-Key 16–128 与 1–128 ASCII、acceptance_owner_ref 类型、绑定摘要规范化字节规则、
// 强 ETag Schema 表达与幂等保留窗口候选至少 7 天都登记为协议待联签，需 RC-G2／RC-G3 签认。
// 变更顺序按清单「变更顺序（固化）」，代码位于末位；不静态改写主分册、模块附件、约束规范或验收清单。
// 归档 research-api 的 RC-J01–RC-J08 与 dashu-rd-db 的 RDDB-Q1–Q5／G1–G3 责任域取值由签认方给出。

// 【证据分级与阻塞项】
// 四级证据按模拟、真实组件集成、隔离端到端、正式验收标注，本包用例主要交付模拟与隔离端到端两级。
// 六项门禁为 gofmt、静态检查脚本、go test ./... -count=1、go vet ./...、go test -race ./... 与严格校验。
// 04 §5 要求中文有效注释 ≥30%、函数 ≤80 行、≤120 列、具名常量、表驱动 t.Run、禁用运行时打桩依赖。
// 表驱动 t.Run 覆盖正常、无权、撤权、过期、重复、并发与失败边界，跳过用例与缺失夹具精确标注。
// 不以 t.Skip 充当通过，缺外部夹具一律显式注入 Fake／Stub，隔离适配器见 internal/integration/harness.go。
// 两库正式角色、TLS/CA、秘密引用、受众签名、真实目录／资源／审批／任务／Git 权威均未授予。
// 正式空库初始化／角色重授／回填不执行，冻结 go 1.24.0 与本机 go1.27.5 缺同条件复测输出。
// docs/fixture-blockers.md 精确登记阻塞条件、当前证据、所需证据级别与责任域，不把缺夹具写成通过。
// 静态核对不是联签、契约冻结、真实联验或生产放行证据；P0-12 与全产品验收清单 §12.1 仍 GATE_PENDING。
// 归档不解除门禁，6 个增量规格不并入 openspec/specs/ 主规格，门禁移交由责任域给出首份交付物。

// 【用例与两库评审稿表的对齐关系】
// Repository.Project 与 PutProject 对齐 project_binding 的环境、租户、项目 ID、团队引用、OWNER、修订与状态。
// ServiceBinding 与 ServiceBindings 对齐 project_service 的绑定 ID、服务引用、关系种类、修订与状态。
// Requirement 与 PutRequirement 对齐 requirement 的当前版本、业务阶段、负责人与聚合修订。
// Version 与 PutVersion 对齐 requirement_version 的不可变版本 ID、version_seq、标准摘要与版本摘要。
// LookupOperation 与 PutOperation 对齐 project_operation 的操作 ID、种类、状态、幂等键、请求摘要与回执。
// 名册、分派回执、验收提交意图与具名决议不新建同义表，复用 project_operation.receipt 作为稳定回执。
// 这种对齐让 10 张表上限成立：项目域 5 张、研发域 5 张，不按 12 项目录或 15 项线规逐接口扩表。
// 两张 *_operation 是公共持久事实，不是逐接口命令表，也不构成跨领域事务的桥梁。
// 研发域的 spec_binding、trace_relation、project_code、analysis_evidence_ref 与 rd_operation 不由本包引用。
// 不设跨库外键、JOIN 或共享写角色；域外只存稳定引用并由权威 API 在线校验。
// 评审稿 130 条逐字段中文注释与 81 条命名约束只读对齐，本包不执行通配初始化或改写 DDL。
// 生产装配由 dbconn.Open 两次注入独立句柄，PGStore 与内存 Store 实现同一 Repository 端口。
// 内存 Store 仅用于隔离测试与开发线证据，production 不回落内存 fixture 或静态开发身份。

// 【场景与错误码的对应复核】
// RDPS-01 的建档响应丢失对应同键同参恢复 201；RDPS-02 的管理员提权对应 403001 与名册修订不变。
// RDPS-03 的第二个主责对应 409001，过期 If-Match 对应 412001，解绑后旧委托对应当前权限拒绝。
// RDPS-04 的表单预选负责人对应 400001 拒绝形状错误字段，缺主责服务只影响研发门禁发起资格。
// RDPS-05 的双人抢派对应 409001／412001，分派响应丢失对应 404001 查不到回执时标记待核对。
// RDPS-06 的归档与受理并发对应条件写只一项成功，ARCHIVED 后写入对应 409001 且修订不变。
// RDPS-07 的外部评审越界对应 404001／403001，不可安全分割对应 403001 整段拒绝而非裁剪空页。
// RDRL-01 的任务成功未验收对应阶段不写 CLOSED，负责人失效对应 UNASSIGNED 与委托暂停。
// RDRL-02 的换版后旧回执对应历史登记，历史版本覆盖尝试对应 409001 或 ErrImmutableVersion 语义。
// RDRL-03 的取消处置未确认对应 202 与 PENDING_RECONCILIATION，关闭后重开回到 UNASSIGNED。
// RDRL-04 的受理不等于通过对应 504001 后按原 submission_id 查证，审批只读输入返回不可变 input_ref。
// RDRL-05 的候选证据失效对应阶段回 IN_PROGRESS 补证，执行者代签对应 403001 明确拒绝。
// RDRL-06 的办公需求入流程不查询研发规格，SEQ-11 入口未联签不开放发起入口。
// RDRL-07 的同轮重试复用原分支与原操作，新轮次须先对账旧推送未决状态。
// 上述 28 个场景与 RDCA、RDSB、RDTR、RDHA 的场景合计 86 个，每个需求恰有 2 个可判定 WHEN/THEN。
// 任务清单逐项回链需求与场景，不把多个行为塞进一个需求，也不以静态校验替代场景可判定性。

// 【门禁与证据的复核口径】
// 交付前复核台账与候选开关应无条目被提级或勾选，正式文档、机器稿与主规格无改写 diff。
// 六项门禁输出齐全、跳过用例与缺失外部夹具精确标注条件与证据级别，不以 t.Skip 当作通过。
// 静态检查反例注入超长行、超长函数、裸错误上抛或运行时打桩依赖应非零退出，基线代码上通过。
// 不以一次性改写存量凑注释比例；04 §5 只作用于新增／修改的手写 Go 代码。
// 联调入口覆盖正常／无权／撤权／过期／重复／失败边界与复测收尾，报告按四级标注且不含敏感正文。
// 设计侧判据核对只输出逐项状态、差异与责任域，不勾选签认、不解除 GATE_PENDING、不把静态断言写成放行证据。
// 首份交付物仍由责任域签认方给出；本包交付的是开发线实现口径与可复验证据，不宣称契约冻结或结构冻结。

// 【不采纳的备选与取舍理由】
// 把建档、分派与任务受理打包成一个事务会抹掉部分成功与独立恢复，故不采纳。
// 把任务终态或远端分支确认复制为业务阶段会违反 §6.1 的业务状态与执行状态分离，故不采纳。
// 由成果或任务中心代管两域事实会形成第二权威，与总体方案 §2 的数据所有权冲突，故不采纳。
// 给未决命令加 TTL 自动清理会把提交未知推断为未执行，与技术方案 §3 的恢复口径冲突，故不采纳。
// 把两域与外部权威写入放进同一事务构成跨领域事务，与 D4 和 RDHA-04 的独立本地事务要求冲突。
// 以最新时间、规格名称或单独 Ref 猜当前对象会伪造权威结论，本包只按当前修订与确切 ID 定位。
// 用缓存许可、旧授权、空列表或零值兜底依赖不可用，会把失败关闭改写成看似成功的真实空结果。
// 以隔离 PG 单文件自洽冒充同条件复测，或以静态校验替代 P0-12 真实联验，均按 D12 明确排除。
// 不注册 3 项验收提交目录缺项、startIndexRun、群聊／企业集成／外源项目接入与研发只读分析入口。
// 不建设集中代码索引、Git 写入／推送／分支对账、独立 CI、任务或审批权威，也不以范围收敛删改协议。
// 本期登录统一平台内部账号密码，企业侧能力、群聊与第三方渠道属延期或需独立获准，不作为首验前置。
// 阶段推进、关闭与退回都由权威决定、证据与当前修订共同裁决，项目负责人仅协调不代审或代签。
