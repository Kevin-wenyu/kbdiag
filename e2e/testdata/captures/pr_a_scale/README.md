# PR-A 改前 vs 改后规模对比实测与 3,000 序列授权补测（`barn` V8 + V9）

- **基线 Git HEAD SHA**: `fcb06c6be801e844c71e4b5cd8c78aba083b0d1a`
- **改前二进制 (`linux/arm64`) SHA-256**: `408cd2769f737f0525e5f4e71591469bd5956b6b013cab110328056f9d818170`
- **改后二进制 (`linux/arm64`, PR-A) SHA-256**: `41cc97c3712f92dc1ff965fdace12e4df45391375f7c999c0df6f897c2780bf5`
- **测试规模**: 10 个 schema、22,100 张表、102,200 个索引、3,000 个序列（同 `object_scale_bench`）
- **采集时间**: `2026-12-07T16:23:13+08:00` (`08:23:13 UTC`)
- **清理状态**: 两节点测试库 `kbdiag_scale_bench`、临时角色 `kbdiag_scale_mon` 与临时二进制均已清理（`0|0`），全部 4 台 VM 已关机。

## 关键实测结论

1. **`object index <name>` 改前 vs 改后**：
   - V8：`scale_s01.t_0001_pkey` 耗时 **5.459s → 0.992s**（Peak RSS **50.5 MB → 13.6 MB**）；未限定 `t_0001_pkey`（10 匹配、`obj.index_ambiguous`）耗时 **4.599s → 0.235s**（Peak RSS **56.7 MB → 13.6 MB**）。
   - V9：`scale_s01.t_0001_pkey` 耗时 **7.934s → 1.839s**（Peak RSS **58.6 MB → 16.1 MB**）；未限定 `t_0001_pkey` 耗时 **6.860s → 0.417s**（Peak RSS **65.6 MB → 13.8 MB**）。
2. **`object seq` 改前 vs 改后**：
   - 点查 `scale_s01.seq_0001`：V8 **0.708s → 0.211s**（17.3 MB → 13.6 MB）；V9 **0.991s → 0.259s**（16.5 MB → 13.7 MB）。
   - `--schema scale_s01`：V8 **0.546s → 0.236s**（17.6 MB → 14.1 MB）；V9 **0.808s → 0.300s**（16.8 MB → 13.7 MB）。
3. **3,000 序列授权正常路径补测**：授予 `SELECT, USAGE` 后，`system`、`kbdiag_scale_mon`、`kbdiag_ro` 在 V8/V9 均返回 `verdict=OK`（`exit_code=0`, `redacted=[]`）。

## 文件清单

| 文件 | 节点 | KES 版本 | 内容 |
|---|---|---|---|
| `kes8-node1.txt` | `kes8-node1` | KES V8R6 | V8 改前 vs 改后对比 + 3,000 序列授权补测 |
| `kes9-node1.txt` | `kes9-node1` | KES V9R2 | V9 改前 vs 改后对比 + 3,000 序列授权补测 |
