# Security policy

## Supported versions

| Version | Security updates |
| --- | --- |
| v2.x | Supported; fixes are delivered in the latest v2.x release. |
| v1.x | Frozen; upgrade to v2.x for security fixes. |

## Safety commitments

kbdiag diagnostics are read-only. They do not execute writes, DDL, or repair
operations. Diagnostic connections enforce read-only transactions and bounded
timeouts, including `lock_timeout=500ms`. Explicit exact measurements and
single-object queries can still acquire locks on user objects.

Ordinary terminal and JSON reports (including session, txn and sql) can
contain SQL visible to the connected account, including sensitive literals.
Credential filtering protects recognized secrets. Database privileges determine
which fields are visible. Neither mechanism removes all SQL from reports.

Offline `check --html` reports mask SQL by default. Only use `--html-raw-sql`
when the report recipients are authorized to see that SQL. Review every report
before sharing it. Debug output is limited to metadata and must exclude
passwords, DSNs, bound parameters and result rows.

## Reporting a vulnerability

Use GitHub Private Vulnerability Reporting from this repository's **Security**
tab (**Report a vulnerability**) when available. If that option is unavailable,
consult the Security tab for a private contact route. A public issue may request
a private reporting channel, but must not include vulnerability details,
production credentials, DSNs, raw SQL, or sensitive reports.

Include the affected version, impact, and minimal reproduction with synthetic
or sanitized data in the private report. We aim to acknowledge reports within
7 days and provide an initial assessment within 14 days. These are best-effort
targets; remediation timing depends on severity and reproducibility. Please
coordinate public disclosure with the maintainers after a fix is available.
