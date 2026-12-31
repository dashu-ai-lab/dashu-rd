-- 大树研发协作宿主项目管理域独立库空库结构（评审稿，非冻结）：逻辑库与 Schema 均为 project_management，由 dashu-rd 的项目管理域唯一写入。
-- 唯一现行口径：./database/{库名}/schema.sql（相对模块代码根），本文件即 dashu-rd/database/project_management/schema.sql；一库一目录、文件名统一 schema.sql、所有环境共用同一套结构口径，环境差异只限连接、账号、凭据与授权。
-- `dashu-ai-services` 仓、统一 `database/` 根 `<库名>.sql` 正式入口、13 份基线名与 `check_layout.py` 登记／跨仓改造清单均已废弃；本文件不冒充正式空库初始化入口、不参与通配执行、不启用任何候选、不写成第 14 个已登记逻辑库。
-- 依据：大树总体技术方案-正式版-V3.5 §2/§2.0.1/§11（数据所有权及库表设计规范，含「如果已有服务能够满足…不再创建同义库表」）、大树研发协作服务技术方案-正式版-V1.0 §1/§2/§3/§4/§5/§6.1/§6.1.1、大树研发协作服务 API 接口详细设计-正式版-V1.0 §2/§2.1、大树项目空间模块 API 接口详细设计 V1.0（评审稿）§1/§3.8.1、02 - 数据库设计规范 V1.1（评审稿）§1–§7，以及 openspec/changes/2026-12-29-dashu-rd-db/design.md 的两库归属与首版表清单裁决。
-- 本库为 DCG Q3／Q6 登记的 `_review/standalone/project`（目标 Schema project_management）独立候选库的送审口径候选升格，只作设计侧评审稿；不改 13 库／7 工程标识与 12 部署单元计数，不改 CONTROL-PLANE 零业务库结论。
-- 只含首版 5 张目标表（project_binding／project_service／requirement／requirement_version／project_operation）；方案 §3 其余候选实体与「不建表清单」全部条目默认关闭、不进入基线。
-- 严格不建：集中源码/索引数据库、向量索引库、index_run／index_generation 中心表、Git ACL／MR／提交副本、CI 运行记录、项目/需求正文副本、资源域 SERVICE/CODE 权威事实、任务/身份/审批/计量/成果跨域镜像、全局事件收件箱、逐接口命令表与第二套基线。
-- 本库与 rd_collaboration 各自独立数据库、所有者、连接、最小权限运行角色与本地事务；不设跨库外键、JOIN、共享写账号或跨领域事务，研发单向依赖项目权威且只经接口／稳定引用，域外事实由权威 API 在线校验。
-- 每个字段正上方紧贴一行中文 -- 注释「含义和用途；取值：范围、单位、是否可空等」；COMMENT ON TABLE 保留但不替代行上注释，不以 COMMENT ON COLUMN 替代；状态枚举与迁移、不可变需求版本与修订序号、sha256: 摘要格式、UTC 时点、条件必填与由业务契约校验的部分均在行上写明。
-- 每个逻辑库独立执行；角色授权由责任域按需白名单配置。仅用于全新空库，不执行历史迁移、不回填、不重授正式角色、不冻结结构；RDDB-Q1–RDDB-Q5 与 RDDB-G1–RDDB-G3 仍为待决／GATE_PENDING。
-- 本文件内全部对象限于 project_management 单库 Schema。

SET statement_timeout = 0;
SET lock_timeout = 0;
SET idle_in_transaction_session_timeout = 0;
SET client_encoding = 'UTF8';
SET standard_conforming_strings = on;
SELECT pg_catalog.set_config('search_path', '', false);
SET check_function_bodies = false;
SET xmloption = content;
SET client_min_messages = warning;
SET row_security = off;

CREATE SCHEMA project_management;

SET default_tablespace = '';
SET default_table_access_method = heap;

-- A · 原生项目与唯一负责人 --------------------------------------------------

CREATE TABLE project_management.project_binding (
    -- 可信部署环境引用，用于环境隔离与作用域组合键；取值：最多 256 字符，必填，由受信服务上下文给出，不接受请求体自报身份。
    environment_ref varchar(256) NOT NULL,
    -- 可信租户标识，与环境构成隔离作用域；取值：最多 160 字符，必填，由受信服务上下文给出，跨租户引用由作用域组合键拒绝。
    tenant_id varchar(160) NOT NULL,
    -- 大树原生项目稳定标识，建档时一次性生成；取值：不透明 id，1–128 ASCII 字符，必填，外源项目绑定延期，不随移交或归档改写。
    project_id varchar(128) NOT NULL,
    -- 项目所属团队稳定引用，建档资格由可信身份与目录权威在线核验；取值：最多 128 字符，必填，不复制企业组织目录正文。
    team_ref varchar(128) NOT NULL,
    -- 唯一 OWNER 的可信主体稳定引用；取值：最多 160 字符，必填，移交在同一条件写事务内原子替换，员工事实归 Identity／企业目录。
    owner_ref varchar(160) NOT NULL,
    -- 项目聚合修订号，名册、关系、移交与归档均以当前修订作条件写；取值：positive_int，默认 1，必填，每次有效变更递增，不以软删除重用旧修订。
    revision bigint DEFAULT 1 NOT NULL,
    -- 项目协作生命周期状态；取值：ACTIVE／ARCHIVED，默认 ACTIVE，必填；ACTIVE→ARCHIVED 须先拦新受理并查证未决意图，ARCHIVED→ACTIVE 为授权恢复且不自动重启旧任务，状态迁移由归档与受理并发裁决契约校验。
    state text DEFAULT 'ACTIVE' NOT NULL,
    -- 建档时点，用于稳定排序与游标；取值：UTC timestamptz，默认 now()，必填，接口统一 UTC。
    created_at timestamptz DEFAULT now() NOT NULL,
    -- 有效变更更新时点，列的默认值不负责更新；取值：UTC timestamptz，默认 now()，必填，由写入方随有效变更同事务更新。
    updated_at timestamptz DEFAULT now() NOT NULL,
    CONSTRAINT pk_project_binding PRIMARY KEY (environment_ref, tenant_id, project_id),
    CONSTRAINT ck_project_binding_scope CHECK (environment_ref <> '' AND tenant_id <> '' AND project_id <> ''),
    CONSTRAINT ck_project_binding_owner CHECK (owner_ref <> '' AND team_ref <> ''),
    CONSTRAINT ck_project_binding_revision CHECK (revision >= 1),
    CONSTRAINT ck_project_binding_state CHECK (state IN ('ACTIVE', 'ARCHIVED'))
);

COMMENT ON TABLE project_management.project_binding IS '项目管理域唯一写入的大树原生项目权威：可信作用域、唯一 OWNER、团队引用、聚合修订与 ACTIVE/ARCHIVED 生命周期；不含项目名称、描述、需求正文或任何源 ACL，不替外域签发权限';

CREATE INDEX idx_project_binding_created
    ON project_management.project_binding (environment_ref, tenant_id, state, created_at, project_id);

-- B · 项目与 SERVICE 关系及修订 ----------------------------------------------

CREATE TABLE project_management.project_service (
    -- 可信部署环境引用，用于环境隔离与作用域组合键；取值：最多 256 字符，必填，由受信服务上下文给出，不接受请求体自报身份。
    environment_ref varchar(256) NOT NULL,
    -- 可信租户标识，与环境构成隔离作用域；取值：最多 160 字符，必填，跨租户引用由作用域组合外键拒绝。
    tenant_id varchar(160) NOT NULL,
    -- 所属项目稳定标识，与作用域列构成组合外键兜底；取值：1–128 ASCII 字符，必填，项目权威仍在 project_binding。
    project_id varchar(128) NOT NULL,
    -- 项目服务关系稳定标识，按绑定强 If-Match 与独立幂等键办理；取值：不透明 id，1–128 ASCII 字符，必填，解绑不复用该标识。
    binding_id varchar(128) NOT NULL,
    -- 已登记 SERVICE 资源稳定引用；取值：最多 128 字符，必填，域外资源事实与可见性由资源中心权威 API 在线校验，不授予 CODE 权限。
    service_ref varchar(128) NOT NULL,
    -- 项目内服务关系类型，主责服务至多一个有效绑定；取值：PRIMARY／DEPENDENCY，必填，唯一主责冲突由组合唯一索引与业务契约以 409001 拒绝，不隐式替换。
    relation text NOT NULL,
    -- 关系聚合修订号，条件 PATCH／DELETE 以预期修订作强条件写；取值：positive_int，默认 1，必填，旧标签由业务契约以 412001 拒绝。
    revision bigint DEFAULT 1 NOT NULL,
    -- 关系生命周期状态；取值：ACTIVE／UNBOUND，默认 ACTIVE，必填；ACTIVE→UNBOUND 只解除项目关系、不删除资源或历史证据，UNBOUND 不恢复为 ACTIVE。
    state text DEFAULT 'ACTIVE' NOT NULL,
    -- 关系建立时点，用于稳定排序与游标；取值：UTC timestamptz，默认 now()，必填，接口统一 UTC。
    created_at timestamptz DEFAULT now() NOT NULL,
    -- 有效变更更新时点，列的默认值不负责更新；取值：UTC timestamptz，默认 now()，必填，由写入方随有效变更同事务更新。
    updated_at timestamptz DEFAULT now() NOT NULL,
    CONSTRAINT pk_project_service PRIMARY KEY (environment_ref, tenant_id, project_id, binding_id),
    CONSTRAINT uk_project_service_business UNIQUE (environment_ref, tenant_id, project_id, service_ref),
    CONSTRAINT fk_project_service_project FOREIGN KEY (environment_ref, tenant_id, project_id)
        REFERENCES project_management.project_binding (environment_ref, tenant_id, project_id),
    CONSTRAINT ck_project_service_scope CHECK (environment_ref <> '' AND tenant_id <> '' AND project_id <> '' AND binding_id <> ''),
    CONSTRAINT ck_project_service_ref CHECK (service_ref <> ''),
    CONSTRAINT ck_project_service_relation CHECK (relation IN ('PRIMARY', 'DEPENDENCY')),
    CONSTRAINT ck_project_service_revision CHECK (revision >= 1),
    CONSTRAINT ck_project_service_state CHECK (state IN ('ACTIVE', 'UNBOUND'))
);

COMMENT ON TABLE project_management.project_service IS '项目管理域唯一写入的项目与 SERVICE 关系及修订；关系不传递源码或环境权限，主责唯一、解绑只改关系状态，资源可用性由资源中心在线核验';

CREATE UNIQUE INDEX uk_project_service_one_primary
    ON project_management.project_service (environment_ref, tenant_id, project_id)
    WHERE relation = 'PRIMARY' AND state = 'ACTIVE';

CREATE INDEX idx_project_service_by_ref
    ON project_management.project_service (environment_ref, tenant_id, service_ref, state, created_at, binding_id);

-- C · 需求聚合、业务阶段与负责人 ---------------------------------------------

CREATE TABLE project_management.requirement (
    -- 可信部署环境引用，用于环境隔离与作用域组合键；取值：最多 256 字符，必填，由受信服务上下文给出，不接受请求体自报身份。
    environment_ref varchar(256) NOT NULL,
    -- 可信租户标识，与环境构成隔离作用域；取值：最多 160 字符，必填，跨租户引用由作用域组合外键拒绝。
    tenant_id varchar(160) NOT NULL,
    -- 所属项目稳定标识，与作用域列构成组合外键兜底；取值：1–128 ASCII 字符，必填，项目权威仍在 project_binding。
    project_id varchar(128) NOT NULL,
    -- 大树原生需求稳定标识，建档时一次性生成；取值：不透明 id，1–128 ASCII 字符，必填，换版、移交与重开均不改写该标识。
    requirement_id varchar(128) NOT NULL,
    -- 需求聚合修订号，建档为 1、成功分派递增 1，换版／负责人／阶段变化均推进；取值：positive_int，默认 1，必填，与不可变 requirement_version_id 不同，强 ETag／If-Match 由业务契约绑定该修订。
    revision bigint DEFAULT 1 NOT NULL,
    -- 当前不可变需求版本稳定引用；取值：1–128 ASCII 字符，必填，须指向同作用域 requirement_version 行，由同事务条件写与业务契约校验，不建循环外键、不以当前版本改写历史。
    current_version_id varchar(128) NOT NULL,
    -- 需求业务阶段（设计语义，不冻结 API 枚举）；取值：UNASSIGNED／READY／IN_PROGRESS／AWAITING_ACCEPTANCE／PAUSED／CANCELLED／CLOSED，默认 UNASSIGNED，必填；关闭只按当前版本与权威验收决定条件推进，状态迁移与迟到回执由业务契约校验，不复制任务或审批终态。
    business_stage text DEFAULT 'UNASSIGNED' NOT NULL,
    -- 当前需求负责人的可信主体稳定引用；取值：最多 160 字符，可空，UNASSIGNED 时必须为空；成员资格与撤权由项目名册及身份权威在线复核，移交不转授执行凭据。
    assignee_ref varchar(160),
    -- 建档时点，用于稳定排序与游标；取值：UTC timestamptz，默认 now()，必填，接口统一 UTC。
    created_at timestamptz DEFAULT now() NOT NULL,
    -- 有效变更更新时点，列的默认值不负责更新；取值：UTC timestamptz，默认 now()，必填，由写入方随有效变更同事务更新。
    updated_at timestamptz DEFAULT now() NOT NULL,
    CONSTRAINT pk_requirement PRIMARY KEY (environment_ref, tenant_id, project_id, requirement_id),
    CONSTRAINT fk_requirement_project FOREIGN KEY (environment_ref, tenant_id, project_id)
        REFERENCES project_management.project_binding (environment_ref, tenant_id, project_id),
    CONSTRAINT ck_requirement_scope CHECK (environment_ref <> '' AND tenant_id <> '' AND project_id <> '' AND requirement_id <> ''),
    CONSTRAINT ck_requirement_version_ref CHECK (current_version_id <> ''),
    CONSTRAINT ck_requirement_revision CHECK (revision >= 1),
    CONSTRAINT ck_requirement_stage CHECK (business_stage IN ('UNASSIGNED', 'READY', 'IN_PROGRESS', 'AWAITING_ACCEPTANCE', 'PAUSED', 'CANCELLED', 'CLOSED')),
    CONSTRAINT ck_requirement_unassigned CHECK (business_stage <> 'UNASSIGNED' OR assignee_ref IS NULL)
);

COMMENT ON TABLE project_management.requirement IS '项目管理域唯一写入的需求聚合：当前修订、当前不可变版本引用、业务阶段与负责人；建档不派发、关闭需权威验收，项目/需求正文、任务状态、审批决定与成果版本分别归各自权威';

CREATE INDEX idx_requirement_stage
    ON project_management.requirement (environment_ref, tenant_id, project_id, business_stage, updated_at, requirement_id);

-- D · 不可变需求版本与验收标准摘要 -------------------------------------------

CREATE TABLE project_management.requirement_version (
    -- 可信部署环境引用，用于环境隔离与作用域组合键；取值：最多 256 字符，必填，由受信服务上下文给出，不接受请求体自报身份。
    environment_ref varchar(256) NOT NULL,
    -- 可信租户标识，与环境构成隔离作用域；取值：最多 160 字符，必填，跨租户引用由作用域组合外键拒绝。
    tenant_id varchar(160) NOT NULL,
    -- 所属项目稳定标识，与作用域列构成组合外键兜底；取值：1–128 ASCII 字符，必填。
    project_id varchar(128) NOT NULL,
    -- 所属需求稳定标识，与作用域列构成组合外键兜底；取值：1–128 ASCII 字符，必填，换版仍是同一需求与同一研发主任务。
    requirement_id varchar(128) NOT NULL,
    -- 不可变需求版本稳定标识；取值：不透明 id，1–128 ASCII 字符，必填，实质变更生成新版本，不原地更新或复用旧版本。
    requirement_version_id varchar(128) NOT NULL,
    -- 同一需求内版本递增序号，用于换版并发与历史次序；取值：positive_int，默认 1，必填，按需求作用域唯一，不因撤回批准回退。
    version_seq bigint DEFAULT 1 NOT NULL,
    -- 验收标准正文的权威摘要，供验收提交与权威回读比对；取值：sha256: 加 64 位小写十六进制，共 71 字符，必填，不存验收标准或需求正文。
    criteria_digest varchar(71) NOT NULL,
    -- 不可变版本的权威摘要，绑定规范化版本事实；取值：sha256: 加 64 位小写十六进制，共 71 字符，必填，与 criteria_digest 分工不同、不互代。
    digest varchar(71) NOT NULL,
    -- 版本封存时点，追加事实不设 updated_at；取值：UTC timestamptz，默认 now()，必填，接口统一 UTC，历史版本只读。
    created_at timestamptz DEFAULT now() NOT NULL,
    CONSTRAINT pk_requirement_version PRIMARY KEY (environment_ref, tenant_id, project_id, requirement_id, requirement_version_id),
    CONSTRAINT uk_requirement_version_seq UNIQUE (environment_ref, tenant_id, project_id, requirement_id, version_seq),
    CONSTRAINT fk_requirement_version_requirement FOREIGN KEY (environment_ref, tenant_id, project_id, requirement_id)
        REFERENCES project_management.requirement (environment_ref, tenant_id, project_id, requirement_id),
    CONSTRAINT ck_requirement_version_scope CHECK (environment_ref <> '' AND tenant_id <> '' AND project_id <> '' AND requirement_id <> '' AND requirement_version_id <> ''),
    CONSTRAINT ck_requirement_version_seq CHECK (version_seq >= 1),
    CONSTRAINT ck_requirement_version_criteria_digest CHECK (criteria_digest ~ '^sha256:[0-9a-f]{64}$'),
    CONSTRAINT ck_requirement_version_digest CHECK (digest ~ '^sha256:[0-9a-f]{64}$')
);

COMMENT ON TABLE project_management.requirement_version IS '项目管理域唯一写入的不可变需求版本与验收标准摘要；换版生成新行、旧版本只读保留，需求正文、成果引用与验收决定不复制进本表';

-- E · 公共持久命令、幂等回执与最小审计意图 ----------------------------------

CREATE TABLE project_management.project_operation (
    -- 可信部署环境引用，用于环境隔离与作用域组合键；取值：最多 256 字符，必填，由受信服务上下文给出，不接受请求体自报身份。
    environment_ref varchar(256) NOT NULL,
    -- 可信租户标识，与环境构成隔离作用域；取值：最多 160 字符，必填，跨租户引用由作用域组合键拒绝。
    tenant_id varchar(160) NOT NULL,
    -- 本域持久命令稳定标识，也是原键查证坐标；取值：不透明稳定字符串，最多 160 字符，必填，提交未知不换键重做。
    operation_id varchar(160) NOT NULL,
    -- 持久命令类别，决定幂等作用域与状态迁移；取值：PROJECT_CREATE／PROJECT_ARCHIVE／PROJECT_RESTORE／SERVICE_BIND／SERVICE_UPDATE／SERVICE_UNBIND／REQUIREMENT_CREATE／REQUIREMENT_ASSIGN／REQUIREMENT_REVISION／REQUIREMENT_STAGE／RECOVERY_INTENT 之一，必填。
    kind text NOT NULL,
    -- 命令结果状态，区分已确认、待查证与已拒绝；取值：PENDING／CONFIRMED／REJECTED／RECONCILING 之一，默认 PENDING，必填；CONFIRMED 须有持久回执，RECONCILING 不得当作未执行，状态迁移由查证契约校验。
    state text DEFAULT 'PENDING' NOT NULL,
    -- 关联项目稳定引用，与 requirement_id 成对出现；取值：1–128 ASCII 字符，可空，只存稳定引用不建跨表外键，PROJECT_CREATE 建档前允许为空以免命令与聚合次序循环。
    project_id varchar(128),
    -- 关联需求稳定引用，project_id 非空时可空或成对定位；取值：1–128 ASCII 字符，可空，精确版本由条件写与权威 API 复核，不以最新时间推断。
    requirement_id varchar(128),
    -- 可信调用者稳定主体引用，参与幂等键域；取值：最多 160 字符，必填，不存员工令牌、短期委托或凭据明文，每次重放重新验权。
    actor_ref varchar(160) NOT NULL,
    -- 原幂等键，与可信主体、操作共同构成键域；取值：1–128 ASCII 字符，必填，X-Request-ID 不得用作本列取值，同键同参恢复原回执、同键异参由业务契约以 409002 拒绝。
    idempotency_key varchar(128) NOT NULL,
    -- 服务端保护的规范化请求摘要，绑定路径、原键、规范化 Body 与适用强 If-Match 且排除凭据与诊断头；取值：sha256: 加 64 位小写十六进制，共 71 字符，必填，不存请求正文。
    request_digest varchar(71) NOT NULL,
    -- 可重放稳定回执，供同键同参恢复原 200/201 与 Location／ETag；取值：jsonb，可空，CONFIRMED 时必填，不含凭据、令牌或敏感正文，不藏业务唯一键。
    receipt jsonb,
    -- 脱敏最小审计意图，与状态同事务写入；取值：文本，可空，审计结果归审计域 API 消费，技术 Trace 不参与审计生成。
    audit_intent text,
    -- 技术追踪引用，用于排障不影响验权；取值：最多 256 字符，可空，与业务审计分离。
    trace_ref varchar(256),
    -- 创建时点，用于稳定排序与幂等保留窗口复核；取值：UTC timestamptz，默认 now()，必填，接口统一 UTC。
    created_at timestamptz DEFAULT now() NOT NULL,
    -- 查证与状态更新时点，列的默认值不负责更新；取值：UTC timestamptz，默认 now()，必填，由写入方随有效变更同事务更新。
    updated_at timestamptz DEFAULT now() NOT NULL,
    CONSTRAINT pk_project_operation PRIMARY KEY (environment_ref, tenant_id, operation_id),
    CONSTRAINT uk_project_operation_idempotency UNIQUE (environment_ref, tenant_id, actor_ref, kind, idempotency_key),
    CONSTRAINT ck_project_operation_scope CHECK (environment_ref <> '' AND tenant_id <> '' AND operation_id <> ''),
    CONSTRAINT ck_project_operation_kind CHECK (kind IN ('PROJECT_CREATE', 'PROJECT_ARCHIVE', 'PROJECT_RESTORE', 'SERVICE_BIND', 'SERVICE_UPDATE', 'SERVICE_UNBIND', 'REQUIREMENT_CREATE', 'REQUIREMENT_ASSIGN', 'REQUIREMENT_REVISION', 'REQUIREMENT_STAGE', 'RECOVERY_INTENT')),
    CONSTRAINT ck_project_operation_state CHECK (state IN ('PENDING', 'CONFIRMED', 'REJECTED', 'RECONCILING')),
    CONSTRAINT ck_project_operation_actor CHECK (actor_ref <> '' AND idempotency_key <> ''),
    CONSTRAINT ck_project_operation_request_digest CHECK (request_digest ~ '^sha256:[0-9a-f]{64}$'),
    CONSTRAINT ck_project_operation_confirmed_receipt CHECK (state <> 'CONFIRMED' OR receipt IS NOT NULL),
    CONSTRAINT ck_project_operation_target_pair CHECK (project_id IS NOT NULL OR requirement_id IS NULL)
);

COMMENT ON TABLE project_management.project_operation IS '项目管理域公共持久命令、原幂等键、规范化请求摘要、稳定回执与最小审计意图；不是逐接口命令表、全局事件收件箱或跨域镜像，外部调用在事务外且已知未决不清除';

CREATE INDEX idx_project_operation_by_project
    ON project_management.project_operation (environment_ref, tenant_id, project_id, requirement_id, state);

CREATE INDEX idx_project_operation_created
    ON project_management.project_operation (environment_ref, tenant_id, created_at, operation_id);

CREATE INDEX idx_project_operation_retention
    ON project_management.project_operation (created_at, environment_ref, tenant_id, operation_id)
    WHERE state IN ('CONFIRMED', 'REJECTED');
