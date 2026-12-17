package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/report"
	"github.com/jackc/pgx/v5/pgproto3"
)

type licenseFakeResponse struct {
	validDays string
	info      string
	errResp   *pgproto3.ErrorResponse
}

func startExtendedLicenseFakeServer(t *testing.T, resp licenseFakeResponse) (port string, waitErr func() error) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })

	errCh := make(chan error, 1)
	go func() {
		c, err := ln.Accept()
		if err != nil {
			errCh <- err
			return
		}
		defer c.Close()

		b := pgproto3.NewBackend(c, c)
		startup, err := b.ReceiveStartupMessage()
		if err != nil {
			errCh <- err
			return
		}
		if _, ok := startup.(*pgproto3.StartupMessage); !ok {
			errCh <- fmt.Errorf("expected StartupMessage, got %T", startup)
			return
		}
		b.Send(&pgproto3.AuthenticationOk{})
		b.Send(&pgproto3.ReadyForQuery{TxStatus: 'I'})
		if err := b.Flush(); err != nil {
			errCh <- err
			return
		}

		prepared := map[string]string{}
		portals := map[string]string{}
		portalFormats := map[string][]int16{}
		identifyFields := []pgproto3.FieldDescription{
			{Name: []byte("version"), DataTypeOID: 25, DataTypeSize: -1},
			{Name: []byte("in_recovery"), DataTypeOID: 16, DataTypeSize: 1},
			{Name: []byte("current_user"), DataTypeOID: 25, DataTypeSize: -1},
			{Name: []byte("current_database"), DataTypeOID: 25, DataTypeSize: -1},
			{Name: []byte("server_version_num"), DataTypeOID: 23, DataTypeSize: 4},
			{Name: []byte("database_mode"), DataTypeOID: 25, DataTypeSize: -1},
			{Name: []byte("xid_bytes"), DataTypeOID: 23, DataTypeSize: 4},
			{Name: []byte("has_waitstart"), DataTypeOID: 16, DataTypeSize: 1},
			{Name: []byte("has_queryid"), DataTypeOID: 16, DataTypeSize: 1},
		}
		licenseFields := []pgproto3.FieldDescription{
			{Name: []byte("valid_days"), DataTypeOID: 20, DataTypeSize: 8},
			{Name: []byte("info"), DataTypeOID: 25, DataTypeSize: -1},
		}

		encodeCell := func(oid uint32, textVal string, binaryFmt bool) []byte {
			if !binaryFmt {
				return []byte(textVal)
			}
			switch oid {
			case 16: // bool
				if textVal == "t" || textVal == "true" {
					return []byte{1}
				}
				return []byte{0}
			case 23: // int4
				n, _ := strconv.ParseInt(textVal, 10, 32)
				buf := make([]byte, 4)
				binary.BigEndian.PutUint32(buf, uint32(int32(n)))
				return buf
			case 20: // int8
				n, _ := strconv.ParseInt(textVal, 10, 64)
				buf := make([]byte, 8)
				binary.BigEndian.PutUint64(buf, uint64(n))
				return buf
			default:
				return []byte(textVal)
			}
		}

		isBinaryCol := func(formats []int16, col int) bool {
			if len(formats) == 1 {
				return formats[0] == 1
			}
			if col < len(formats) {
				return formats[col] == 1
			}
			return false
		}

		fieldsFor := func(q string) ([]pgproto3.FieldDescription, error) {
			switch {
			case strings.Contains(q, "sys_is_in_recovery()"):
				return identifyFields, nil
			case strings.Contains(q, "get_license_validdays()"):
				return licenseFields, nil
			default:
				return nil, fmt.Errorf("unexpected SQL in fake server: %s", q)
			}
		}

		for {
			msg, err := b.Receive()
			if err != nil {
				errCh <- nil
				return
			}
			switch m := msg.(type) {
			case *pgproto3.Parse:
				if _, err := fieldsFor(m.Query); err != nil {
					errCh <- err
					return
				}
				prepared[m.Name] = m.Query
				b.Send(&pgproto3.ParseComplete{})
			case *pgproto3.Describe:
				q := prepared[m.Name]
				if m.ObjectType == 'P' {
					q = portals[m.Name]
				}
				fields, err := fieldsFor(q)
				if err != nil {
					errCh <- err
					return
				}
				if m.ObjectType == 'S' {
					b.Send(&pgproto3.ParameterDescription{})
				}
				b.Send(&pgproto3.RowDescription{Fields: fields})
			case *pgproto3.Bind:
				portals[m.DestinationPortal] = prepared[m.PreparedStatement]
				portalFormats[m.DestinationPortal] = append([]int16(nil), m.ResultFormatCodes...)
				b.Send(&pgproto3.BindComplete{})
			case *pgproto3.Execute:
				q := portals[m.Portal]
				fmts := portalFormats[m.Portal]
				switch {
				case strings.Contains(q, "sys_is_in_recovery()"):
					raw := []string{"KingbaseES V009R002C016B0014", "f", "system", "test", "120001", "pg", "8", "t", "t"}
					vals := make([][]byte, len(raw))
					for i, s := range raw {
						vals[i] = encodeCell(identifyFields[i].DataTypeOID, s, isBinaryCol(fmts, i))
					}
					b.Send(&pgproto3.DataRow{Values: vals})
					b.Send(&pgproto3.CommandComplete{CommandTag: []byte("SELECT 1")})
				case strings.Contains(q, "get_license_validdays()"):
					if resp.errResp != nil {
						b.Send(resp.errResp)
					} else {
						vals := [][]byte{
							encodeCell(licenseFields[0].DataTypeOID, resp.validDays, isBinaryCol(fmts, 0)),
							encodeCell(licenseFields[1].DataTypeOID, resp.info, isBinaryCol(fmts, 1)),
						}
						b.Send(&pgproto3.DataRow{Values: vals})
						b.Send(&pgproto3.CommandComplete{CommandTag: []byte("SELECT 1")})
					}
				default:
					errCh <- fmt.Errorf("unexpected execute query: %s", q)
					return
				}
			case *pgproto3.Close:
				b.Send(&pgproto3.CloseComplete{})
			case *pgproto3.Sync:
				b.Send(&pgproto3.ReadyForQuery{TxStatus: 'I'})
				if err := b.Flush(); err != nil {
					errCh <- err
					return
				}
			case *pgproto3.Flush:
				if err := b.Flush(); err != nil {
					errCh <- err
					return
				}
			case *pgproto3.Terminate:
				errCh <- nil
				return
			default:
				errCh <- fmt.Errorf("unexpected wire message %T", msg)
				return
			}
		}
	}()

	_, p, err := net.SplitHostPort(ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	return p, func() error { return <-errCh }
}

func TestCLIExitCodesAllSix(t *testing.T) {
	cases := []struct {
		name        string
		resp        *licenseFakeResponse
		extraArgs   []string
		host        string
		wantCode    int
		wantVerdict string
		wantStatus  facts.Status
		wantFinding string
	}{
		{
			name:        "exit 0 OK",
			resp:        &licenseFakeResponse{validDays: "-2", info: "License Type --- /opt/license.dat\n细分版本模板名 --- 启用 --- Enterprise"},
			wantCode:    0,
			wantVerdict: "OK",
			wantStatus:  facts.StatusOK,
		},
		{
			name:        "exit 1 WARN",
			resp:        &licenseFakeResponse{validDays: "10", info: "License Type --- /opt/license.dat\n细分版本模板名 --- 启用 --- Enterprise"},
			wantCode:    1,
			wantVerdict: "WARN",
			wantStatus:  facts.StatusOK,
			wantFinding: "license.expiring",
		},
		{
			name:        "exit 2 FAIL",
			resp:        &licenseFakeResponse{validDays: "-1", info: "License Type --- /opt/license.dat\n细分版本模板名 --- 启用 --- Enterprise"},
			wantCode:    2,
			wantVerdict: "FAIL",
			wantStatus:  facts.StatusOK,
			wantFinding: "license.expired",
		},
		{
			name:        "exit 3 UNKNOWN",
			resp:        &licenseFakeResponse{errResp: &pgproto3.ErrorResponse{Severity: "ERROR", Code: "42501", Message: "permission denied for function get_license_validdays"}},
			wantCode:    3,
			wantVerdict: "UNKNOWN",
			wantStatus:  facts.StatusSkipped,
		},
		{
			name:      "exit 64 usage error",
			extraArgs: []string{"--timeout=0s"},
			host:      "127.0.0.1",
			wantCode:  64,
		},
		{
			name:     "exit 69 unavailable",
			host:     t.TempDir(),
			wantCode: 69,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			host := tc.host
			port := "54321"
			var waitErr func() error
			if tc.resp != nil {
				port, waitErr = startExtendedLicenseFakeServer(t, *tc.resp)
				host = "127.0.0.1"
			}

			args := []string{"server", "license", "--json", "--sslmode=disable", "-h", host, "-p", port, "-U", "system", "-d", "test"}
			args = append(args, tc.extraArgs...)
			var stdout, stderr bytes.Buffer
			code := run(args, &stdout, &stderr)
			if waitErr != nil {
				if srvErr := waitErr(); srvErr != nil {
					t.Fatalf("fake server error: %v", srvErr)
				}
			}
			if code != tc.wantCode {
				t.Fatalf("exit code = %d, want %d\nstdout=%s\nstderr=%s", code, tc.wantCode, stdout.String(), stderr.String())
			}
			if tc.resp == nil {
				return
			}

			if err := report.ValidateJSONContract(stdout.Bytes()); err != nil {
				t.Fatalf("invalid JSON contract: %v\n%s", err, stdout.String())
			}
			var rep report.Report
			if err := json.Unmarshal(stdout.Bytes(), &rep); err != nil {
				t.Fatalf("unmarshal report: %v", err)
			}
			if string(rep.Verdict) != tc.wantVerdict {
				t.Errorf("verdict = %s, want %s", rep.Verdict, tc.wantVerdict)
			}
			p, ok := rep.Data[facts.LicenseInfoID]
			if !ok {
				t.Fatalf("missing probe %s in %+v", facts.LicenseInfoID, rep.Data)
			}
			if p.Status != tc.wantStatus {
				t.Errorf("probe status = %s, want %s", p.Status, tc.wantStatus)
			}
			if tc.wantFinding != "" {
				found := false
				for _, f := range rep.Findings {
					if f.ID == tc.wantFinding {
						found = true
					}
				}
				if !found {
					t.Errorf("missing expected finding %q in %+v", tc.wantFinding, rep.Findings)
				}
			}
		})
	}
}

func socketFixture(t *testing.T, ports ...string) string {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "kbdiag-")
	if err != nil {
		t.Fatal(err)
	}
	old := defaultSocketDir
	defaultSocketDir = dir
	t.Cleanup(func() {
		defaultSocketDir = old
		if err := os.RemoveAll(dir); err != nil {
			t.Error(err)
		}
	})
	for _, port := range ports {
		ln, err := net.Listen("unix", filepath.Join(dir, ".s.KINGBASE."+port))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { ln.Close() })
	}
	return dir
}

func TestSocketPortHintExit(t *testing.T) {
	dir := socketFixture(t, "54322")
	for _, key := range []string{"KINGBASE_PORT", "PGPORT", "PGSSLMODE"} {
		t.Setenv(key, "")
		if err := os.Unsetenv(key); err != nil {
			t.Fatal(err)
		}
	}
	check := func(want int, args ...string) {
		t.Helper()
		var out, stderr bytes.Buffer
		code := run(append([]string{"--json", "-h", dir + "/."}, args...), &out, &stderr)
		if code != 69 || out.Len() != 0 || strings.Count(stderr.String(), "Hint:") != want || (want == 1 && !strings.Contains(stderr.String(), "54322")) {
			t.Fatalf("%v code=%d stdout=%q stderr=%q", args, code, out.String(), stderr.String())
		}
	}
	check(1, "status")
	check(1, "ha", "cluster")
	check(0, "status", "-p", "54321")
	check(0, "status", "--port=54321")
	for _, key := range []string{"KINGBASE_PORT", "PGPORT"} {
		t.Run(key, func(t *testing.T) { t.Setenv(key, "54321"); check(0, "status"); t.Setenv(key, ""); check(0, "status") })
	}
}
