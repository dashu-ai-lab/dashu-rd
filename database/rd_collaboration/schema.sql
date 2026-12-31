-- 大树研发协作宿主研发协作域独立库空库结构（评审稿，非冻结）：逻辑库与 Schema 均为 rd_collaboration，由 dashu-rd 的研发协作域唯一写入。
-- 唯一现行口径：./database/{库名}/schema.sql（相对模块代码根），本文件即 dashu-rd/database/rd_collaboration/schema.sql；一库一目录、文件名统一 schema.sql、所有环境共用同一套结构口径，环境差异只限连接、账号、凭据与授权。
-- `dashu-ai-services` 仓、统一 `database/` 根 `<库名>.sql` 正式入口、13 份基线名与 `check_layout.py` 登记／跨仓改造清单均已废弃；本文件不冒充正式空库初始化入口、不参与通配执行、不启用任何候选、不写成第 15 个已登记逻辑库。
-- 依据：大树总体技术方案-正式版-V3.5 §2/§2.0.1/§11（数据所有权及库表设计规范，含「如果已有服务能够满足…不再创建同义库表」）、大树研发协作服务技术方案-正式版-V1.0 §1/§2/§3/§4/§4.1/§4.2/§6.1、大树研发协作服务 API 接口详细设计-正式版-V1.0 §2.2、大树研发协作域模块 API 接口详细设计 V1.0（评审稿）§1–§3、02 - 数据库设计规范 V1.1（评审稿）§1–§7，以及 openspec/changes/2026-12-29-dashu-rd-db/design.md 的两库归属与首版表清单裁决。
-- 本库为 DCG Q3／Q6 登记的 `_review/standalone/rd`（目标 Schema rd_collaboration）独立候选库的送审口径候选升格，只作设计侧评审稿；不改 13 库／7 工程标识与 12 部署单元计数，通用平台路径不依赖两域。
-- 只含首版 5 张目标表（spec_binding／trace_relation／project_code／analysis_evidence_ref／rd_operation）；方案 §3 其余候选实体与「不建表清单」全部条目默认关闭、不进入基线。
-- 严格不建：集中源码/索引数据库、向量索引库、index_run／index_generation 中心表、Git ACL/MR/提交副本、CI 运行记录、项目/需求正文副本、资源域 SERVICE/CODE 权威事实、任务/身份/审批/计量/成果跨域镜像、全局事件收件箱、逐接口命令表与第二套基线；不保存源码索引、工作区临时索引或凭据。
-- 本库与 project_management 各自独立数据库、所有者、连接、最小权限运行角色与本地事务；不设跨库外键、JOIN、共享写账号或跨领域事务，研发单向依赖项目权威且只经接口／稳定引用，域外事实由权威 API 在线校验，读取与重放重新验权。
-- 每个字段正上方紧贴一行中文 -- 注释「含义和用途；取值：范围、单位、是否可空等」；COMMENT ON TABLE 保留但不替代行上注释，不以 COMMENT ON COLUMN 替代；状态枚举与迁移、不可变需求版本与修订序号、sha256: 摘要格式、UTC 时点、条件必填与由业务契约校验的部分均在行上写明。
-- 每个逻辑库独立执行；角色授权由责任域按需白名单配置。仅用于全新空库，不执行历史迁移、不回填、不重授正式角色、不冻结结构；RDDB-Q1–RDDB-Q5 与 RDDB-G1–RDDB-G3 仍为待决／GATE_PENDING。
-- 本文件内全部对象限于 rd_collaboration 单库 Schema。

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

CREATE SCHEMA rd_collaboration;

SET default_tablespace = '';
SET default_table_access_method = heap;

-- A · 确切需求版本的研发规格绑定 ---------------------------------------------

CREATE TABLE rd_collaboration.spec_binding (
    -- 可信部署环境引用，用于环境隔离与作用域组合键；取值：最多 256 字符，必填，由受信服务上下文给出，不接受请求体自报身份。
    environment_ref varchar(256) NOT NULL,
    -- 可信租户标识，与环境构成隔离作用域；取值：最多 160 字符，必填，跨租户引用由作用域组合键拒绝。
    tenant_id varchar(160) NOT NULL,
    -- 项目域权威需求稳定标识，只存稳定引用；取值：1–128 ASCII 字符，必填，由项目管理域权威 API 在线校验，不建项目/需求正文副本或跨库外键。
    requirement_id varchar(128) NOT NULL,
    -- 不可变规格绑定稳定标识；取值：不透明 id，1–128 ASCII 字符，必填，创建不批准、不启动执行，禁止按规格名、最新时间或单独 spec Ref 猜测。
    binding_id varchar(128) NOT NULL,
    -- 锁定的不可变需求版本稳定引用；取值：1–128 ASCII 字符，必填，换版须建立新绑定而不覆盖旧批准，由项目权威回读当前版本后条件写。
    requirement_version_id varchar(128) NOT NULL,
    -- 绑定时刻的需求聚合修订；取值：positive_int，必填，与 requirement_version_id 分开记录，修订变化使旧批准失效并由业务契约复核，不作权限证明。
    requirement_revision bigint NOT NULL,
    -- 原研发主线主任务稳定引用；取值：1–128 ASCII 字符，必填，任务状态归任务中心，域外只存稳定引用，不代写任务或签发执行凭据。
    task_id varchar(128) NOT NULL,
    -- 规格不可变成果 Ref 的规范化稳定引用（id, version_id, digest 三元组）；取值：最多 256 字符，必填，digest 为 sha256: 加 64 位小写十六进制，由成果权威在线读回，不存规格正文。
    spec_ref varchar(256) NOT NULL,
    -- 方案不可变成果 Ref 的规范化稳定引用；取值：最多 256 字符，必填，与 spec_ref 分工不同，正文归成果权威。
    design_ref varchar(256) NOT NULL,
    -- 实施计划不可变成果 Ref 的规范化稳定引用；取值：最多 256 字符，必填，tasks 不是执行子任务，不投影为任务中心对象。
    tasks_ref varchar(256) NOT NULL,
    -- 当前主责 SERVICE 稳定引用；取值：1–128 ASCII 字符，必填，由项目域关系与资源权威在线核验，不授予源码或环境权限。
    primary_service_ref varchar(128) NOT NULL,
    -- 获准 CODE 对应的 Git 仓库稳定标识；取值：1–128 ASCII 字符，必填，须核对资源登记映射，Git 源码、ACL 与 MR 归原始远端。
    repository_id varchar(128) NOT NULL,
    -- 仓库确切基准提交；取值：40 或 64 位小写十六进制完整对象 ID，必填，由 Git 权威回读，不接受分支名替代，不以正则代替权限复核。
    baseline_commit varchar(64) NOT NULL,
    -- 明确拟修改路径范围，服务端按业务契约排序去重后写入；取值：jsonb 字符串数组，必填且至少一个元素，数组形状与非空由 CHECK 兜底，元素格式与源权限由业务契约校验，不藏业务唯一键或凭据。
    paths jsonb NOT NULL,
    -- 影响与实际责任范围的不可变清单 Ref；取值：最多 256 字符，必填，责任范围审批归审批权威，不凭本列认定通过。
    review_scope_ref varchar(256) NOT NULL,
    -- 影响证据 Ref 数组，可为空但不能代替责任范围；取值：jsonb 数组，可空，形状由 CHECK 兜底、元素 Ref 由业务契约校验，不复制证据正文。
    evidence_refs jsonb,
    -- 权威计算的完整绑定摘要，规范化字段、路径排序去重与 Ref 后由服务端生成；取值：sha256: 加 64 位小写十六进制，共 71 字符，必填，任务中心按不可变 binding_id 与摘要核验，不替代 Ref.digest。
    binding_digest varchar(71) NOT NULL,
    -- 绑定生命周期状态；取值：ACTIVE／SUPERSEDED，默认 ACTIVE，必填；换版、基准、范围或规格变更时旧绑定在同事务条件写转为 SUPERSEDED 只作历史，SUPERSEDED 不恢复为 ACTIVE，状态迁移由绑定与换版并发裁决契约校验。
    state text DEFAULT 'ACTIVE' NOT NULL,
    -- 绑定封存时点，用于稳定排序与历史读取；取值：UTC timestamptz，默认 now()，必填，接口统一 UTC，不作为当前对象推断依据。
    created_at timestamptz DEFAULT now() NOT NULL,
    CONSTRAINT pk_spec_binding PRIMARY KEY (environment_ref, tenant_id, requirement_id, binding_id),
    CONSTRAINT uk_spec_binding_business UNIQUE (environment_ref, tenant_id, requirement_id, requirement_version_id, task_id, binding_digest),
    CONSTRAINT ck_spec_binding_scope CHECK (environment_ref <> '' AND tenant_id <> '' AND requirement_id <> '' AND binding_id <> ''),
    CONSTRAINT ck_spec_binding_version CHECK (requirement_version_id <> '' AND requirement_revision >= 1),
    CONSTRAINT ck_spec_binding_mainline CHECK (task_id <> '' AND primary_service_ref <> '' AND repository_id <> ''),
    CONSTRAINT ck_spec_binding_refs CHECK (spec_ref <> '' AND design_ref <> '' AND tasks_ref <> '' AND review_scope_ref <> ''),
    CONSTRAINT ck_spec_binding_commit CHECK (baseline_commit ~ '^([0-9a-f]{40}|[0-9a-f]{64})$'),
    CONSTRAINT ck_spec_binding_paths CHECK (jsonb_typeof(paths) = 'array' AND jsonb_array_length(paths) > 0),
    CONSTRAINT ck_spec_binding_evidence CHECK (evidence_refs IS NULL OR jsonb_typeof(evidence_refs) = 'array'),
    CONSTRAINT ck_spec_binding_digest CHECK (binding_digest ~ '^sha256:[0-9a-f]{64}$'),
    CONSTRAINT ck_spec_binding_state CHECK (state IN ('ACTIVE', 'SUPERSEDED'))
);

COMMENT ON TABLE rd_collaboration.spec_binding IS '研发协作域唯一写入的确切需求版本与关系修订、Spec/Design/Tasks 不可变成果引用、主责服务、获准仓库、基准提交、拟修改范围与绑定摘要；不复制项目/需求正文，不批准、不启动执行、不签发执行凭据';

CREATE UNIQUE INDEX uk_spec_binding_one_active
    ON rd_collaboration.spec_binding (environment_ref, tenant_id, requirement_id, requirement_version_id, task_id)
    WHERE state = 'ACTIVE';

CREATE INDEX idx_spec_binding_by_version
    ON rd_collaboration.spec_binding (environment_ref, tenant_id, requirement_id, requirement_version_id, state, created_at, binding_id);

-- B · 源事件去重与交付追溯关系 -----------------------------------------------

CREATE TABLE rd_collaboration.trace_relation (
    -- 可信部署环境引用，用于环境隔离与作用域组合键；取值：最多 256 字符，必填，由受信服务上下文给出，不接受请求体自报身份。
    environment_ref varchar(256) NOT NULL,
    -- 可信租户标识，与环境构成隔离作用域；取值：最多 160 字符，必填，源事件来源从认证取得，来源不可用则拒绝。
    tenant_id varchar(160) NOT NULL,
    -- 可信源事件稳定标识，源事件去重坐标；取值：不透明 id，最多 160 字符，必填，按可信源、租户、环境唯一，同源同内容返回原关系、异内容由业务契约以 409002 拒绝。
    source_event_id varchar(160) NOT NULL,
    -- 项目域权威需求稳定标识，只存稳定引用；取值：1–128 ASCII 字符，必填，由项目管理域权威 API 在线校验。
    requirement_id varchar(128) NOT NULL,
    -- 精确规格绑定稳定标识，与作用域列构成组合外键兜底；取值：1–128 ASCII 字符，必填，旧绑定只作获准历史读取，不放行当前动作。
    binding_id varchar(128) NOT NULL,
    -- 精确绑定的不可变需求版本稳定引用；取值：1–128 ASCII 字符，必填，错版本、错绑与撤权不推进当前阶段。
    requirement_version_id varchar(128) NOT NULL,
    -- 原研发主线主任务稳定引用；取值：1–128 ASCII 字符，必填，任务与尝试状态归任务中心，本表不写任务或审批状态。
    task_id varchar(128) NOT NULL,
    -- 交付轮次序号；取值：positive_int，可空，交付类事件必填、评审前事件为空，不按最新时间推断轮次，条件必填由业务契约与 CHECK 兜底。
    delivery_round bigint,
    -- 执行尝试稳定引用；取值：1–128 ASCII 字符，可空，执行事件必填、非执行事件为空，旧执行代次回执只留历史。
    attempt_id varchar(128),
    -- 追溯关系种类；取值：TASK／APPROVAL／COMMIT／PR／CHECK／TEST／ARTIFACT／ACCEPTANCE 之一，必填，PR 证据投影 REVIEW、CHECK 测试类投影 TEST 由业务契约处理，不新增正式 API 枚举。
    relation_kind text NOT NULL,
    -- 源权威对象稳定引用；取值：最多 256 字符，必填，不复制 Git MR／提交、审批决议或成果字节，源对象由对应权威在线读回。
    relation_ref varchar(256) NOT NULL,
    -- 证据类关系的可读不可变 Ref；取值：最多 256 字符，可空，证据类（COMMIT／PR／CHECK／TEST／ARTIFACT／ACCEPTANCE）必填，不能凭摘要认定检查通过。
    evidence_ref varchar(256),
    -- 规范化关系内容摘要，用于同源同参判定；取值：sha256: 加 64 位小写十六进制，共 71 字符，必填，不存关系报文正文。
    relation_digest varchar(71) NOT NULL,
    -- 源事件发生 UTC 时点，不作为排序裁决依据；取值：UTC timestamptz，必填，接口统一 UTC，乱序与迟到事件只入历史。
    occurred_at timestamptz NOT NULL,
    -- 本域事实登记时点，用于稳定排序与历史分页；取值：UTC timestamptz，默认 now()，必填，不按最新时间选当前对象。
    recorded_at timestamptz DEFAULT now() NOT NULL,
    CONSTRAINT pk_trace_relation PRIMARY KEY (environment_ref, tenant_id, source_event_id),
    CONSTRAINT fk_trace_relation_binding FOREIGN KEY (environment_ref, tenant_id, requirement_id, binding_id)
        REFERENCES rd_collaboration.spec_binding (environment_ref, tenant_id, requirement_id, binding_id),
    CONSTRAINT ck_trace_relation_scope CHECK (environment_ref <> '' AND tenant_id <> '' AND source_event_id <> '' AND requirement_id <> '' AND binding_id <> ''),
    CONSTRAINT ck_trace_relation_mainline CHECK (requirement_version_id <> '' AND task_id <> '' AND relation_ref <> ''),
    CONSTRAINT ck_trace_relation_kind CHECK (relation_kind IN ('TASK', 'APPROVAL', 'COMMIT', 'PR', 'CHECK', 'TEST', 'ARTIFACT', 'ACCEPTANCE')),
    CONSTRAINT ck_trace_relation_round CHECK (delivery_round IS NULL OR delivery_round >= 1),
    CONSTRAINT ck_trace_relation_delivery CHECK (relation_kind NOT IN ('COMMIT', 'PR', 'CHECK', 'TEST', 'ARTIFACT', 'ACCEPTANCE') OR delivery_round IS NOT NULL),
    CONSTRAINT ck_trace_relation_evidence CHECK (relation_kind NOT IN ('COMMIT', 'PR', 'CHECK', 'TEST', 'ARTIFACT', 'ACCEPTANCE') OR evidence_ref IS NOT NULL),
    CONSTRAINT ck_trace_relation_digest CHECK (relation_digest ~ '^sha256:[0-9a-f]{64}$')
);

COMMENT ON TABLE rd_collaboration.trace_relation IS '研发协作域唯一写入的源事件去重与交付追溯关系引用；同源事件同内容返回原关系，历史迟到事件只入历史、不推进当前阶段，不写任务、审批、Git 或成果状态';

CREATE INDEX idx_trace_relation_by_binding
    ON rd_collaboration.trace_relation (environment_ref, tenant_id, requirement_id, binding_id, delivery_round, recorded_at, source_event_id);

CREATE INDEX idx_trace_relation_by_kind
    ON rd_collaboration.trace_relation (environment_ref, tenant_id, relation_kind, recorded_at, source_event_id);

-- C · 获准 CODE 关系引用与允许范围（非权威） ---------------------------------

CREATE TABLE rd_collaboration.project_code (
    -- 可信部署环境引用，用于环境隔离与作用域组合键；取值：最多 256 字符，必填，由受信服务上下文给出，不接受请求体自报身份。
    environment_ref varchar(256) NOT NULL,
    -- 可信租户标识，与环境构成隔离作用域；取值：最多 160 字符，必填，跨租户引用由作用域组合键拒绝。
    tenant_id varchar(160) NOT NULL,
    -- 项目域权威项目稳定标识，只存稳定引用；取值：1–128 ASCII 字符，必填，项目与 CODE 的权威关系仍归项目管理域，本表不代写、不建跨库外键。
    project_id varchar(128) NOT NULL,
    -- 资源域已登记 CODE 稳定引用；取值：1–128 ASCII 字符，必填，与 resource SERVICE/CODE 权威事实独立，不复制登记正文、不授予源 ACL 或环境权限。
    code_resource_id varchar(128) NOT NULL,
    -- 项目域权威 project↔CODE 关系的稳定引用，供按关系修订回读验权；取值：最多 256 字符，必填，由项目管理域权威 API 在线校验，域名外事实不落本库。
    relation_ref varchar(256) NOT NULL,
    -- 锁定时的项目关系修订；取值：positive_int，必填，解绑或修订变化后旧引用不得沿用，撤权回读由业务契约校验，不以缓存命中代替源权限。
    relation_revision bigint NOT NULL,
    -- 本轮获准仓库与路径允许范围，逐仓逐证据验权；取值：jsonb 字符串数组，必填且至少一个元素，数组形状与非空由 CHECK 兜底，元素格式与源权限由业务契约校验，不作为 Git 路径过滤安全边界。
    allowed_paths jsonb NOT NULL,
    -- 关系引用与允许范围的权威摘要，用于精确版本证明；取值：sha256: 加 64 位小写十六进制，共 71 字符，必填，不替代 Ref.digest 或源码权限。
    binding_digest varchar(71) NOT NULL,
    -- 关系引用生命周期状态；取值：ACTIVE／UNBOUND，默认 ACTIVE，必填；项目解绑后转 UNBOUND 阻止新任务选用并暂停在途受控动作，保留历史引用且回读验权，UNBOUND 不自动恢复。
    state text DEFAULT 'ACTIVE' NOT NULL,
    -- 引用登记时点，用于稳定排序与撤权对账；取值：UTC timestamptz，默认 now()，必填，接口统一 UTC。
    recorded_at timestamptz DEFAULT now() NOT NULL,
    CONSTRAINT pk_project_code PRIMARY KEY (environment_ref, tenant_id, project_id, code_resource_id),
    CONSTRAINT ck_project_code_scope CHECK (environment_ref <> '' AND tenant_id <> '' AND project_id <> '' AND code_resource_id <> ''),
    CONSTRAINT ck_project_code_relation CHECK (relation_ref <> '' AND relation_revision >= 1),
    CONSTRAINT ck_project_code_paths CHECK (jsonb_typeof(allowed_paths) = 'array' AND jsonb_array_length(allowed_paths) > 0),
    CONSTRAINT ck_project_code_digest CHECK (binding_digest ~ '^sha256:[0-9a-f]{64}$'),
    CONSTRAINT ck_project_code_state CHECK (state IN ('ACTIVE', 'UNBOUND'))
);

COMMENT ON TABLE rd_collaboration.project_code IS '研发协作域持有的获准 CODE 关系引用、允许范围与关系修订；不是项目管理域关系权威、不是资源域 SERVICE/CODE 事实，不授予源 ACL，不建跨库外键，域外只存稳定引用由权威 API 校验';

CREATE INDEX idx_project_code_by_relation
    ON rd_collaboration.project_code (environment_ref, tenant_id, relation_ref, state, recorded_at);

-- D · 工作区按需代码理解的证据引用 -------------------------------------------

CREATE TABLE rd_collaboration.analysis_evidence_ref (
    -- 可信部署环境引用，用于环境隔离与作用域组合键；取值：最多 256 字符，必填，由受信服务上下文给出，不接受请求体自报身份。
    environment_ref varchar(256) NOT NULL,
    -- 可信租户标识，与环境构成隔离作用域；取值：最多 160 字符，必填，跨租户引用由作用域组合键与组合外键拒绝。
    tenant_id varchar(160) NOT NULL,
    -- 可信源事件稳定标识，只保存必要引用并按源事件去重；取值：不透明 id，最多 160 字符，必填，来源从认证取得，不建集中索引运行中心表。
    source_event_id varchar(160) NOT NULL,
    -- 证据引用稳定标识，供成果与追溯按原键回读；取值：不透明 id，1–128 ASCII 字符，必填，不保存源码、索引或工作区临时文件。
    evidence_id varchar(128) NOT NULL,
    -- 项目域权威需求稳定标识，只存稳定引用；取值：1–128 ASCII 字符，必填，与 binding_id 构成组合外键兜底，需求正文不落本库。
    requirement_id varchar(128) NOT NULL,
    -- 精确规格绑定稳定标识；取值：1–128 ASCII 字符，必填，绑定确切需求版本与关系修订，错绑或缺证不放行。
    binding_id varchar(128) NOT NULL,
    -- 受管后台主任务稳定引用；取值：1–128 ASCII 字符，可空，与 attempt_id 成对出现，桌面轮次时可空，任务终态归任务中心。
    task_id varchar(128),
    -- 执行尝试稳定引用；取值：1–128 ASCII 字符，可空，与 task_id 成对出现，旧执行代次证据只作历史。
    attempt_id varchar(128),
    -- 桌面获准轮次稳定引用；取值：1–128 ASCII 字符，可空，后台 task_id／attempt_id 与桌面轮次至少一组必填，run_key 四元组隔离由执行侧契约校验，不以本地引用代替工作区隔离。
    desktop_round varchar(128),
    -- 逐仓验权的获准仓库稳定标识；取值：1–128 ASCII 字符，必填，Git 源码、ACL、MR 与提交归原始远端，本列不授予权限。
    repository_id varchar(128) NOT NULL,
    -- 确切检出提交，绑定 commit/path/profile；取值：40 或 64 位小写十六进制完整对象 ID，必填，由 Git 权威回读，解析失败不回退其他提交。
    commit_sha varchar(64) NOT NULL,
    -- 本证据的路径范围，逐路径验权且不能把 Git 路径过滤当安全边界；取值：jsonb 字符串数组，必填且至少一个元素，数组形状与非空由 CHECK 兜底，元素格式与源权限由业务契约校验。
    path_scope jsonb NOT NULL,
    -- 解析器或受控 LSP 配置的稳定引用；取值：最多 256 字符，必填，只读分析不运行仓库脚本或任意网络命令，子进程继承同等隔离。
    profile_ref varchar(256) NOT NULL,
    -- 未提交修改的工作树快照稳定引用；取值：最多 256 字符，可空，仅未提交修改分支必填，由业务契约校验，不存差异正文或密钥。
    worktree_snapshot_ref varchar(256),
    -- 版本化成果 Ref 的规范化稳定引用；取值：最多 256 字符，必填，成果字节与访问票据归统一成果服务，证据提交后统一回收临时工作区与索引。
    artifact_ref varchar(256) NOT NULL,
    -- 影响分类；取值：MODIFY／REGRESSION／UNCONFIRMED 之一，必填，权限不足、解析失败或影响未知一律 UNCONFIRMED，不表示无影响，不能安全分割内容时整段拒绝。
    impact_class text NOT NULL,
    -- 证据引用的权威摘要；取值：sha256: 加 64 位小写十六进制，共 71 字符，必填，不替代成果 Ref.digest，不凭摘要认定 Git 检查通过。
    digest varchar(71) NOT NULL,
    -- 证据发生 UTC 时点；取值：UTC timestamptz，必填，接口统一 UTC，不作为需求阶段裁决依据。
    occurred_at timestamptz NOT NULL,
    -- 引用登记时点，用于稳定排序与保留复核；取值：UTC timestamptz，默认 now()，必填。
    recorded_at timestamptz DEFAULT now() NOT NULL,
    CONSTRAINT pk_analysis_evidence_ref PRIMARY KEY (environment_ref, tenant_id, evidence_id),
    CONSTRAINT uk_analysis_evidence_ref_source UNIQUE (environment_ref, tenant_id, source_event_id),
    CONSTRAINT fk_analysis_evidence_ref_binding FOREIGN KEY (environment_ref, tenant_id, requirement_id, binding_id)
        REFERENCES rd_collaboration.spec_binding (environment_ref, tenant_id, requirement_id, binding_id),
    CONSTRAINT ck_analysis_evidence_ref_scope CHECK (environment_ref <> '' AND tenant_id <> '' AND evidence_id <> '' AND source_event_id <> ''),
    CONSTRAINT ck_analysis_evidence_ref_binding CHECK (requirement_id <> '' AND binding_id <> ''),
    CONSTRAINT ck_analysis_evidence_ref_run CHECK ((task_id IS NULL AND attempt_id IS NULL AND desktop_round IS NOT NULL) OR (task_id IS NOT NULL AND attempt_id IS NOT NULL)),
    CONSTRAINT ck_analysis_evidence_ref_repo CHECK (repository_id <> '' AND profile_ref <> '' AND artifact_ref <> ''),
    CONSTRAINT ck_analysis_evidence_ref_commit CHECK (commit_sha ~ '^([0-9a-f]{40}|[0-9a-f]{64})$'),
    CONSTRAINT ck_analysis_evidence_ref_paths CHECK (jsonb_typeof(path_scope) = 'array' AND jsonb_array_length(path_scope) > 0),
    CONSTRAINT ck_analysis_evidence_ref_impact CHECK (impact_class IN ('MODIFY', 'REGRESSION', 'UNCONFIRMED')),
    CONSTRAINT ck_analysis_evidence_ref_digest CHECK (digest ~ '^sha256:[0-9a-f]{64}$')
);

COMMENT ON TABLE rd_collaboration.analysis_evidence_ref IS '研发协作域持有的工作区按需代码理解证据引用：task/attempt 或桌面轮次、确切 commit/path/profile、工作树快照与成果 Ref、影响分类与摘要；不建集中源码索引或 index_run/index_generation 中心表，不读独立 CI 运行';

CREATE INDEX idx_analysis_evidence_ref_by_binding
    ON rd_collaboration.analysis_evidence_ref (environment_ref, tenant_id, requirement_id, binding_id, impact_class, recorded_at, evidence_id);

CREATE INDEX idx_analysis_evidence_ref_by_commit
    ON rd_collaboration.analysis_evidence_ref (environment_ref, tenant_id, repository_id, commit_sha, recorded_at, evidence_id);

-- E · 公共持久命令、幂等回执与最小审计意图 ----------------------------------

CREATE TABLE rd_collaboration.rd_operation (
    -- 可信部署环境引用，用于环境隔离与作用域组合键；取值：最多 256 字符，必填，由受信服务上下文给出，不接受请求体自报身份。
    environment_ref varchar(256) NOT NULL,
    -- 可信租户标识，与环境构成隔离作用域；取值：最多 160 字符，必填，跨租户引用由作用域组合键拒绝。
    tenant_id varchar(160) NOT NULL,
    -- 本域持久命令稳定标识，也是原键查证坐标；取值：不透明稳定字符串，最多 160 字符，必填，提交未知不换键重做。
    operation_id varchar(160) NOT NULL,
    -- 持久命令类别，决定幂等作用域与状态迁移；取值：SPEC_BINDING_CREATE／TRACE_RELATION_RECORD／PROJECT_CODE_REF／EVIDENCE_REF_RECORD／RECOVERY_INTENT 之一，必填，不按 12 项宿主目录或 15 项逐接口线规扩表。
    kind text NOT NULL,
    -- 命令结果状态；取值：PENDING／CONFIRMED／REJECTED／RECONCILING 之一，默认 PENDING，必填；CONFIRMED 须有持久回执，RECONCILING 不得当作未发送或已清理。
    state text DEFAULT 'PENDING' NOT NULL,
    -- 关联需求稳定引用，只存稳定引用；取值：1–128 ASCII 字符，可空，由项目管理域权威 API 在线校验，不建跨库外键。
    requirement_id varchar(128),
    -- 可信调用者稳定服务主体引用，参与幂等键域；取值：最多 160 字符，必填，不存员工令牌、短期委托或凭据明文，每次重放重新验权。
    actor_ref varchar(160) NOT NULL,
    -- 原幂等键，与可信主体、操作共同构成键域；取值：1–128 ASCII 字符，必填，同源事件去重仍以 trace_relation.source_event_id 为准，同键异参由业务契约以 409002 拒绝。
    idempotency_key varchar(128) NOT NULL,
    -- 服务端保护的规范化请求摘要，绑定路径、原键与规范化 Body 且排除凭据与诊断头；取值：sha256: 加 64 位小写十六进制，共 71 字符，必填，不存请求正文。
    request_digest varchar(71) NOT NULL,
    -- 可重放稳定回执，供同键同参恢复原 200/201 与 Location；取值：jsonb，可空，CONFIRMED 时必填，不含凭据、令牌或敏感正文，不藏业务唯一键。
    receipt jsonb,
    -- 脱敏最小审计意图，与状态同事务写入；取值：文本，可空，审计结果归审计域 API 消费，技术 Trace 不参与审计生成。
    audit_intent text,
    -- 技术追踪引用，用于排障不影响验权；取值：最多 256 字符，可空，与业务审计分离。
    trace_ref varchar(256),
    -- 创建时点，用于稳定排序与幂等保留窗口复核；取值：UTC timestamptz，默认 now()，必填，接口统一 UTC。
    created_at timestamptz DEFAULT now() NOT NULL,
    -- 查证与状态更新时点，列的默认值不负责更新；取值：UTC timestamptz，默认 now()，必填，由写入方随有效变更同事务更新。
    updated_at timestamptz DEFAULT now() NOT NULL,
    CONSTRAINT pk_rd_operation PRIMARY KEY (environment_ref, tenant_id, operation_id),
    CONSTRAINT uk_rd_operation_idempotency UNIQUE (environment_ref, tenant_id, actor_ref, kind, idempotency_key),
    CONSTRAINT ck_rd_operation_scope CHECK (environment_ref <> '' AND tenant_id <> '' AND operation_id <> ''),
    CONSTRAINT ck_rd_operation_kind CHECK (kind IN ('SPEC_BINDING_CREATE', 'TRACE_RELATION_RECORD', 'PROJECT_CODE_REF', 'EVIDENCE_REF_RECORD', 'RECOVERY_INTENT')),
    CONSTRAINT ck_rd_operation_state CHECK (state IN ('PENDING', 'CONFIRMED', 'REJECTED', 'RECONCILING')),
    CONSTRAINT ck_rd_operation_actor CHECK (actor_ref <> '' AND idempotency_key <> ''),
    CONSTRAINT ck_rd_operation_request_digest CHECK (request_digest ~ '^sha256:[0-9a-f]{64}$'),
    CONSTRAINT ck_rd_operation_confirmed_receipt CHECK (state <> 'CONFIRMED' OR receipt IS NOT NULL)
);

COMMENT ON TABLE rd_collaboration.rd_operation IS '研发协作域公共持久命令、原幂等键、规范化请求摘要、稳定回执与最小审计意图；不是全局事件收件箱、逐接口命令表或跨域镜像，外部调用在事务外且已知未决不清除';

CREATE INDEX idx_rd_operation_by_requirement
    ON rd_collaboration.rd_operation (environment_ref, tenant_id, requirement_id, state, created_at, operation_id);

CREATE INDEX idx_rd_operation_retention
    ON rd_collaboration.rd_operation (created_at, environment_ref, tenant_id, operation_id)
    WHERE state IN ('CONFIRMED', 'REJECTED');
