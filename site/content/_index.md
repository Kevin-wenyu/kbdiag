---
title: "kbdiag · KingbaseES diagnostics"
description: "KES V8R6 + V9R2, 12 canonical commands and offline health reports."
weight: 0
---

One static binary adapts to **KES V8R6 + V9R2**. Start with `status`, run the bounded nine-domain `check`, then follow the evidence through 12 canonical top-level commands.

```bash
kbdiag status
kbdiag check --html ./patrol.html
kbdiag lock --tree
```

Reports keep verdict, scope and missing evidence together. The HTML report is static, offline and private by default. Suggested fixes are never executed.

[Start your first check]({{< relref "/docs/get-started" >}}) · [Browse all 12 commands]({{< relref "/docs/reference" >}})
