# v2.0.2 L4 / L5 实测基线

日期：2026-12-04。被测产品代码基线：`v2.0.1` / `103d5b5`，未合入 W1 / W2；仅测试与计划变更。

本目录 `*-accept.log` 是下述选择器的完整实跑输出，`*-scale.log` 是锁规模测试的原始输出节选。它们共同构成本批次证据，不能只看 accept 的 PASS。完整选择器 `TestV202|TestNonMonitorUser/status|TestTopObjects` 当前因 W1 的锁覆盖问题失败，不能宣称全绿。

| 场景 | V8 主库 | V8 备库 | V9 主库 | V9 备库 |
|---|---|---|---|---|
| 默认目录估算 / 显式 exact、普通账号 TCP status | PASS | PASS | PASS | PASS |
| 克隆数据库同 OID / 不同表名锁诱饵 | PASS | 主库注入 | PASS | 主库注入 |
| 55 等待者、50 PID 之外 lock / session 钻取 | FAIL，依赖 W1 | FAIL，依赖 W1 | FAIL，依赖 W1 | FAIL，依赖 W1 |
| V9 waitstart 与 state_change 相差至少 3.5s，等待时间与独立 SQL 前后界一致 | 不支持此列 | 不支持此列 | 无该断言失败 | 无该断言失败 |
| check 连接耗尽 FAIL + TCP 磁盘域缺失 | PASS | 专用管理角色 DDL 只在主库注入 | PASS | 专用管理角色 DDL 只在主库注入 |
| 1ns 连接前预算、活跃查询零残留 | PASS | PASS | PASS | PASS |
| 200ms 采集预算、SIGINT 时先观察到数据库端活跃等锁查询，再核验零残留 | PASS | 主库注入 | PASS | 主库注入 |
| SQL top 排序 / 库和用户过滤 → show → 活跃 PID，含真实登录身份诱饵 | PASS；无 activity.queryid 时明确 skipped | 主库构造统计负载 | PASS | 主库构造统计负载 |
| 只读普通 / sys_monitor / system × check / object / sql show | 9 个子用例 PASS | 9 个子用例 PASS | 9 个子用例 PASS | 9 个子用例 PASS |

权限矩阵的普通账号和 sys_monitor 走 TCP，system 走 Unix socket，不依赖实验环境的 system TCP 密码。普通账号 check 必须报告遮蔽，目录权限缺失必须 skipped；sys_monitor 的目录函数在当前 KES 可用，不错误地要求它也 skipped。备库 2PC 必须 not_applicable，TCP check 磁盘的两个输入均 not_applicable。缺统计或缺 activity.queryid 能力时必须报告 skipped 和 UNKNOWN，不能捏造 redacted；所有报告的 Nagios 退出码逐一校验。

## 复现

前置：barn 四节点已运行，test 库存在 sys_stat_statements，预加载库可用；不要求全局 track=all。脚本只为会话或专用角色启用统计，不清空全局统计。每个测试先清理同名夹具，且通过 t.Cleanup 注册退出清理；不要同时在同一个节点运行两个 E2E 进程。

```bash
go vet ./...
go test -tags vm -c ./e2e -o /dev/null
go test ./...
git diff --check
for node in kes8-node1 kes8-node2 kes9-node1 kes9-node2; do
  KB_TEST_NODE="$node" go test -tags vm ./e2e \
    -run 'TestV202|TestNonMonitorUser/status|TestTopObjects' -v -count=1
done
```

本包的测试文件均有 `vm` build tag，因此无 tag 的 `go test -c ./e2e` 会报告所有文件被 build constraints 排除；编译验收使用上面的带 tag 命令。`go vet ./...`、带 tag 编译、`go test ./...`、所有注入脚本 `bash -n` 与 `git diff --check` 已通过。

独立观察已经修复的断言和其他新增场景（不含已知失败的 scale）：

```bash
KB_TEST_NODE=kes9-node1 go test -tags vm ./e2e \
  -run 'TestV202LockIdentity|TestV202Check|TestV202SQLIdentity|TestV202PermissionMatrix|TestNonMonitorUser/status|TestTopObjects' \
  -v -count=1
```

注入影响：lock_scale 要求至少 65 个空闲连接；check_fault 会占满实验实例普通连接槽，保留管理连接；取消夹具会短时锁实验主库 sys_stat_archiver 视图。只应对可中断的实验集群运行，不对生产运行这些注入。

## 合入后待重跑

- **W1 (`v202-scale-security`)：已知失败。** 超过 50 等待 PID 的尾部阻塞边为空；目标 `lock <pid>` 和 `session <pid>` 都没有独立补采。总览在预算遗漏阻塞边时仍 OK。保留这三个失败断言，合入后在四节点重跑 `TestV202LockScale`；V9 同时重验 waitstart。
- **W2 (`v202-conn-cli`)：当前未发现必须靠 W2 才通过的断言。** 连接前 1ns 预算允许无报告的 69/3；已连接后的 200ms 预算必须保留部分报告和 missing coverage。SIGINT 后允许保留已确认 WARN/FAIL，但报告和退出码必须一致且不能 OK，数据库端活跃诊断查询必须归零。W2 修改连接与 CLI 生命周期，合入后仍需重跑 `TestV202CheckBudget|TestV202CheckCancel|TestV202PermissionMatrix`，不能把基线 PASS 当作合入验证。
- 完整历史 E2E 套件、实际生产环境与 L6 人工验收未执行；此处只覆盖本任务指定的修正和新增场景。
