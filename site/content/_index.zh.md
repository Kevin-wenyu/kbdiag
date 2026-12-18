---
title: "kbdiag · KingbaseES 只读诊断"
description: "KES V8R6 + V9R2，12 个规范命令与离线巡检报告。"
weight: 0
---

单个静态二进制自适应 **KES V8R6 + V9R2**。先用 `status` 看现场，再运行有界九域 `check`，沿证据使用 12 个规范顶层命令深钻。

```bash
kbdiag status
kbdiag check --html ./patrol.html
kbdiag lock --tree
```

报告同时展示结论、作用域和缺失证据。HTML 报告为静态离线文件，默认隐藏原始 SQL；建议的修复动作不会自动执行。

[开始第一次检查]({{< relref "/docs/get-started" >}}) · [查看全部 12 个命令]({{< relref "/docs/reference" >}})
