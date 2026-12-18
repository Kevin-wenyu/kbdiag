---
title: "Your first check"
description: "Connect to KingbaseES, read a verdict and investigate a warning."
weight: 30
---

Use `status` to confirm the instance, then run `check` to find which of ten domains needs attention.

## Prerequisites {#install}

Download the Linux amd64 or arm64 [binary](https://github.com/Kevin-wenyu/kbdiag/releases) and install it as `kbdiag` on your PATH. On Linux or macOS you can also run `CGO_ENABLED=0 go install ./cmd/kbdiag` from the repository root with Go 1.27.1+. Ensure the Go binary directory is on your PATH.

Use a read-only account with `CONNECT` on the target database. Replace `kbdiag_ro` and `test` below with your login and database.

## Step 1 · Connect and check {#connection}

On the database host, use the local socket. For a remote connection, replace `/tmp` with the host name and add `-W` for a password prompt.

### Run both commands {#run-check}

```bash
kbdiag -h /tmp -p 54321 -U kbdiag_ro -d test status
kbdiag -h /tmp -p 54321 -U kbdiag_ro -d test check
echo $?
```

Confirm the role and connection in the header. In `DOMAIN MATRIX` look for alerts and gaps. TCP skips host disk checks.

## Step 2 · Follow the verdict {#exit-codes}

`echo $?` prints the last exit code. `0` OK, `1` WARN, `2` FAIL, `3` UNKNOWN, `64` invalid usage, `69` connection failure.

Review `NEXT` before running a suggested command. For a lock warning, inspect the tree and follow the blocker PID with `session <pid>`.

```bash
kbdiag -h /tmp -p 54321 -U kbdiag_ro -d test lock --tree
```

Each branch leads from a blocker to its waiters.

CLI output can expose SQL and literals. `check --html ./patrol.html` hides SQL by default. Review the file before sharing.

## Choose your next guide {#next-check}

[Read results]({{< relref "/docs/get-started/reading-results" >}}) · [All 12 command cards]({{< relref "/docs/reference" >}}) · [Connection flags]({{< relref "/docs/cli-reference" >}}) · [Queries and privileges](https://github.com/Kevin-wenyu/kbdiag/blob/main/docs/queries.md) · [Security](https://github.com/Kevin-wenyu/kbdiag/blob/main/SECURITY.md)

The primary/standby matrix covers KES V8R6 (V008R006C009B0014) and V9R2 (V009R002C016) in Oracle mode (database_mode=oracle) only.
