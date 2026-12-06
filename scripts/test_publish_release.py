import unittest

import publish_release


SHA40 = "a" * 40
SHA64 = "b" * 64

VALID_REPORT = f"""# kbdiag MECE Full Regression Report (80.0s)

- Generated at (UTC): `2026-12-06T22:00:00Z`
- Git revision: `{SHA40}`
- Remote binary (`linux/arm64` SHA-256): `{SHA64}`
- Cases fingerprint (`cases.json` SHA-256): `{'c'*64}`
- Total executions: **226**
- Passed: **226**
- Failed: **0**
- Missing expected pairs: **0** | Duplicates: **0** | Unexpected: **0**

## Target Summary

| Target | Passed | Failed |
|---|---|---|
| `host` | 22 | 0 |
| `v8-primary` | 86 | 0 |
| `v8-standby` | 16 | 0 |
| `v9-primary` | 86 | 0 |
| `v9-standby` | 16 | 0 |

## NOT RUN

- `linux/amd64` runtime execution
"""


class PublishReleaseTests(unittest.TestCase):
    def test_valid_report_passes(self):
        self.assertEqual(publish_release.validate_report_for_release(VALID_REPORT, SHA40, SHA64), [])

    def test_dirty_or_mismatched_sha_rejected(self):
        dirty = VALID_REPORT.replace(SHA40, SHA40 + " (dirty)")
        errs = publish_release.validate_report_for_release(dirty, SHA40, SHA64)
        self.assertTrue(any("dirty" in e for e in errs))

        bad_bin = VALID_REPORT.replace(SHA64, "f" * 64)
        errs = publish_release.validate_report_for_release(bad_bin, SHA40, SHA64)
        self.assertTrue(any("SHA-256" in e for e in errs))

    def test_missing_target_or_not_run_rejected(self):
        no_standby = VALID_REPORT.replace("| `v9-standby` | 16 | 0 |", "| `v9-standby` | 0 | 0 |")
        errs = publish_release.validate_report_for_release(no_standby, SHA40, SHA64)
        self.assertTrue(any("v9-standby" in e for e in errs))

        no_not_run = VALID_REPORT.replace("## NOT RUN", "## OTHER")
        errs = publish_release.validate_report_for_release(no_not_run, SHA40, SHA64)
        self.assertTrue(any("NOT RUN" in e for e in errs))


if __name__ == "__main__":
    unittest.main()
