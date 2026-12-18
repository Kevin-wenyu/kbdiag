---
title: "check：十域健康巡检与离线 HTML 报告"
linkTitle: "check"
description: "单次有界只读巡检十个健康域，并可原子导出无脚本静态 HTML 报告。"
weight: 20
---

日常巡检或交付离线 HTML 报告时，用一条命令检查十个健康域，无需扫描业务表体积。

## 常用命令

```bash
kbdiag check
kbdiag check --json
kbdiag check --html ./patrol.html
```

## 典型输出

回归测试夹具节选 · `internal/scenario/testdata/check_ok.txt.golden`

```text
check OK  primary  system@local  2026-09-27 21:20:09+08

SUMMARY
  version  : KingbaseES V008R006C009B0014
  findings : 0 FAIL, 0 WARN
  recovery : unverified (coverage measures evidence only)
  coverage : 10/10 covered, 0 missing
```

## 关键信号与下一步

- 按 `NEXT` 顺序排查，先处理已确认的 FAIL 和 WARN，再补缺失证据。
- 遇到 UNKNOWN，先读顶部原因，再从 `DOMAIN MATRIX` 找到缺失探针和排查命令。
- 即使 `coverage` 达到 10/10，也只表示证据齐全，仍需单独验证恢复能力。
- `--html` 原子写入权限为 `0600` 的静态文件，只有指定 `--html-raw-sql` 才保留原始 SQL。权限遮蔽另查 JSON 的 `redacted[]`。

[读懂结果]({{< relref "/docs/get-started/reading-results" >}}) · [查询与权限](https://github.com/Kevin-wenyu/kbdiag/blob/main/docs/queries.md)
