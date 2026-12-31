#!/usr/bin/env python3
"""研发协作开发线可重复联调入口（8.2、RDHA-08、04 §3.1）。

固定顺序：自动隔离环境 → 正式管理接口注册并回读 → 补齐前置流程等待真实回执 →
实际业务调用 → 断言状态与副作用 → 同条件复测 → 收尾。报告按
「模拟／真实组件集成／隔离端到端／正式验收」四级标注，缺条件时精确登记阻塞、
已完成步骤与所需条件，不伪造回执、不直写业务表、不把静态校验或隔离测试
写成联签、契约冻结、真实联验或生产放行。密钥只按环境变量名在运行时引用，
明文、令牌与敏感正文不进入文档、代码、日志或测试报告。

用法：
    python3 scripts/joint_validation_entry.py --check
    python3 scripts/joint_validation_entry.py --run
"""

from __future__ import annotations

import argparse
import os
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
BLOCKED_EXIT = 2
STAGES = [
    "自动隔离环境", "正式管理接口注册并回读", "补齐前置流程等待真实回执",
    "实际业务调用", "断言状态与副作用", "同条件复测", "收尾",
]
EVIDENCE_LEVELS = {
    "模拟": "静态计划、机制层不变量与无外部依赖自检",
    "真实组件集成": "真实协议与已声明依赖的组件回执",
    "隔离端到端": "隔离环境内完整业务闭环与真实回执",
    "正式验收": "仅由责任域签认方给出，入口不自动提级",
}
BOUNDARY_CASES = ["正常", "无权", "撤权", "过期", "重复", "失败边界"]
FORMAL_CONDITIONS = [
    ("RD_JOINT_SCOPE_ID", "正式租户与环境作用域标识"),
    ("RD_JOINT_BASE_URL", "统一私有监听的正式入口"),
    ("RD_JOINT_READY", "责任域给出的正式联验就绪回执"),
    ("RD_JOINT_PROJECT_ROLE_REF", "project_management 最小权限运行角色引用"),
    ("RD_JOINT_RD_ROLE_REF", "rd_collaboration 最小权限运行角色引用"),
    ("RD_JOINT_SECRET_REF", "秘密引用（只登记名称，不读取明文）"),
]
ISOLATED_TESTS = ["go", "test", "./...", "-count=1"]


def plan() -> int:
    """输出静态计划与四级证据标注，不触碰外部组件。"""
    print("证据级别：模拟；本步骤只输出顺序与所需条件，不声称联验。")
    for index, stage in enumerate(STAGES, 1):
        print(f"  {index}. {stage}")
    print("边界覆盖：" + "／".join(BOUNDARY_CASES))
    print("正式验收所需条件（只登记环境变量名）：")
    for name, meaning in FORMAL_CONDITIONS:
        print(f"  {name}：{meaning}")
    print("报告级别：" + "；".join(f"{k}＝{v}" for k, v in EVIDENCE_LEVELS.items()))
    return 0


def run() -> int:
    """执行隔离端到端入口并精确登记正式验收阻塞，不以隔离结果提级。"""
    try:
        completed = subprocess.run(ISOLATED_TESTS, cwd=ROOT, capture_output=True,
                                   text=True, check=False)
    except OSError as exc:
        print(f"阻塞：隔离环境命令不可用（{type(exc).__name__}），需本机 Go 工具链。")
        return BLOCKED_EXIT
    print("自动隔离环境：由 internal/integration/harness.go 显式注入 Fake，无进程全局状态。")
    print("注册回读／前置流程／业务调用／断言／复测／收尾：由")
    print("  internal/integration/harness_test.go 的 TestIsolated* 覆盖，")
    print("  报告只有真实测试回执，不生成固定成功响应或直写业务表。")
    for index, stage in enumerate(STAGES[1:], 2):
        print(f"  {index}. {stage}：证据来源为上述隔离测试，不写成真实组件集成。")
    print("边界覆盖：" + "／".join(BOUNDARY_CASES))
    print(f"隔离端到端命令：{' '.join(ISOLATED_TESTS)}，退出码 {completed.returncode}")
    if completed.returncode != 0:
        for line in completed.stdout.splitlines() + completed.stderr.splitlines():
            if "FAIL" in line or "---" in line:
                print("  " + line.strip())
        print("阻塞：隔离端到端未通过，见上方失败摘要；不以跳过用例充当通过。")
        return 1
    missing = [f"{name}（{meaning}）" for name, meaning in FORMAL_CONDITIONS
               if not os.environ.get(name)]
    print("证据级别：隔离端到端；真实组件集成与正式验收未取得。")
    print("阻塞项（精确条件与责任域见 docs/fixture-blockers.md）：")
    for condition in missing:
        print("  缺 " + condition)
    print("  P0-12／全产品验收清单 §12.1 真实联验与责任域联签未开始，GATE_PENDING 不提级。")
    return 0


def main() -> int:
    """选择静态计划或隔离端到端入口，两者都不解除门禁。"""
    parser = argparse.ArgumentParser(description="研发协作开发线可重复联调入口")
    group = parser.add_mutually_exclusive_group(required=True)
    group.add_argument("--check", action="store_true", help="只输出静态计划与所需条件")
    group.add_argument("--run", action="store_true", help="运行隔离端到端并登记阻塞")
    args = parser.parse_args()
    return run() if args.run else plan()


if __name__ == "__main__":
    sys.exit(main())
