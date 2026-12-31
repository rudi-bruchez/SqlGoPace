package tui_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/rudi-bruchez/SqlGoPace/internal/tui"
)

func key(s string) tea.KeyMsg {
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

func send(m tui.Model, msg tea.Msg) (tui.Model, tea.Cmd) {
	updated, cmd := m.Update(msg)
	return updated.(tui.Model), cmd
}

func drain(t *testing.T, actions <-chan tui.Action) (tui.Action, bool) {
	t.Helper()
	select {
	case a := <-actions:
		return a, true
	default:
		return tui.Action{}, false
	}
}

func TestModelUpdatesFromMessages(t *testing.T) {
	m := tui.New("rebuild_index dbo.T.IX", nil)
	m, _ = send(m, tui.ProgressMsg{Percent: 42, ETASeconds: 120})
	m, _ = send(m, tui.BlockersMsg{Blockers: []tui.Blocker{
		{SPID: 58, Login: "app", Host: "web01", WaitType: "LCK_M_SCH_M", WaitMS: 4500},
	}})

	view := m.View()
	for _, want := range []string{"rebuild_index dbo.T.IX", "42%", "SPID 58", "LCK_M_SCH_M"} {
		if !strings.Contains(view, want) {
			t.Errorf("View() missing %q\n%s", want, view)
		}
	}
}

func TestModelShowsBlockedByAndSuspendsStatus(t *testing.T) {
	m := tui.New("shrink DataFile", nil)
	m, _ = send(m, tui.StatusMsg{Status: tui.StatusRunning})

	// Running and not blocked: RUNNING, no blocked line.
	if v := m.View(); !strings.Contains(v, "[RUNNING]") || strings.Contains(v, "BLOCKED by") {
		t.Fatalf("before block: want [RUNNING] and no blocked line\n%s", v)
	}

	// Blocked: status flips to SUSPENDED and the blocker is shown.
	m, _ = send(m, tui.BlockedByMsg{
		Blocked: true, SPID: 104, Login: "SVC_OBS", WaitType: "LCK_M_SCH_M",
		WaitMS: 120162, Query: "SELECT DL.SETTLEMENTDATE",
	})
	v := m.View()
	for _, want := range []string{"[SUSPENDED]", "BLOCKED by SPID 104", "LCK_M_SCH_M", "SVC_OBS", "SELECT DL.SETTLEMENTDATE"} {
		if !strings.Contains(v, want) {
			t.Errorf("while blocked: View() missing %q\n%s", want, v)
		}
	}
	if strings.Contains(v, "[RUNNING]") {
		t.Errorf("while blocked: status should not read RUNNING\n%s", v)
	}

	// Unblocked: reverts to RUNNING and the blocked line clears.
	m, _ = send(m, tui.BlockedByMsg{Blocked: false})
	if v := m.View(); !strings.Contains(v, "[RUNNING]") || strings.Contains(v, "BLOCKED by") {
		t.Errorf("after unblock: want [RUNNING] and no blocked line\n%s", v)
	}
}

func TestModelShowsSuspensionHistory(t *testing.T) {
	m := tui.New("shrink DataFile", nil)
	m, _ = send(m, tui.StatusMsg{Status: tui.StatusRunning})

	// No suspensions yet: no history line.
	if strings.Contains(m.View(), "suspended") {
		t.Fatalf("history line shown before any suspension\n%s", m.View())
	}

	// History persists even when not currently blocked.
	m, _ = send(m, tui.SuspensionMsg{
		Episodes: 4, TotalMS: 145000,
		Blockers: []tui.SuspensionBlocker{
			{SPID: 104, Login: "SVC_OBS", Count: 2, TotalMS: 110000},
			{SPID: 88, Login: "SVC_X", Count: 2, TotalMS: 35000},
		},
	})
	v := m.View()
	for _, want := range []string{"suspended 4×", "SPID 104 SVC_OBS (2×", "SPID 88 SVC_X (2×"} {
		if !strings.Contains(v, want) {
			t.Errorf("View() missing %q\n%s", want, v)
		}
	}
}

func TestModelDrainStatusOutranksBlock(t *testing.T) {
	// A block substitutes SUSPENDED only while RUNNING; a draining operation keeps DRAINING.
	m := tui.New("shrink DataFile", nil)
	m, _ = send(m, tui.StatusMsg{Status: tui.StatusDraining})
	m, _ = send(m, tui.BlockedByMsg{Blocked: true, SPID: 104, WaitType: "LCK_M_SCH_M"})
	v := m.View()
	if !strings.Contains(v, "[DRAINING]") || strings.Contains(v, "SUSPENDED") {
		t.Errorf("draining should outrank the block\n%s", v)
	}
	if !strings.Contains(v, "BLOCKED by SPID 104") {
		t.Errorf("the blocked line should still show while draining\n%s", v)
	}
}

func TestModelRendersWaits(t *testing.T) {
	m := tui.New("rebuild_index dbo.T.IX", nil)
	m, _ = send(m, tui.WaitsMsg{
		TotalMS: 800,
		Categories: []tui.WaitCategory{
			{Name: "Transaction log", WaitMS: 600, Tasks: 45},
			{Name: "Locking", WaitMS: 200, Tasks: 2},
		},
	})

	view := m.View()
	for _, want := range []string{"waits slowing the DDL (total 800ms)", "Transaction log", "Locking", "600ms"} {
		if !strings.Contains(view, want) {
			t.Errorf("View() missing %q\n%s", want, view)
		}
	}
}

func TestModelShowsStepCounter(t *testing.T) {
	m := tui.New("(running)", nil)
	m, _ = send(m, tui.StatusMsg{Status: tui.StatusRunning, Operation: "rebuild_index dbo.T.IX", StepIndex: 12, StepTotal: 74})
	v := m.View()
	for _, want := range []string{"12/74", "rebuild_index dbo.T.IX"} {
		if !strings.Contains(v, want) {
			t.Errorf("View() missing %q:\n%s", want, v)
		}
	}
}

func TestModelShowsBatchProgress(t *testing.T) {
	m := tui.New("batch_update dbo.Orders", nil)
	m, _ = send(m, tui.BatchMsg{
		Verb: "update", Table: "dbo.Orders",
		RowsDone: 1_200_000, EstRows: 5_000_000, Percent: 0.24, BatchRows: 4000, RowsPerSec: 8500,
	})
	v := m.View()
	for _, want := range []string{"batch update dbo.Orders", "24%", "batch=4000", "rows/s"} {
		if !strings.Contains(v, want) {
			t.Errorf("View() missing %q:\n%s", want, v)
		}
	}
}

func TestModelShowsSPID(t *testing.T) {
	m := tui.New("shrink_data all", nil)
	m, _ = send(m, tui.SPIDMsg{SPID: 102})
	if v := m.View(); !strings.Contains(v, "SPID 102") {
		t.Errorf("View() should show the monitored SPID:\n%s", v)
	}
}

func TestModelOperationsPanel(t *testing.T) {
	m := tui.New("(running)", nil)
	m, _ = send(m, tea.WindowSizeMsg{Width: 120, Height: 40})
	m, _ = send(m, tui.OperationsMsg{Ops: []tui.OperationRow{
		{Index: 1, Label: "shrink_data all", Status: "TO RUN"},
		{Index: 2, Label: "rebuild_index dbo.T.IX", Status: "TO RUN"},
	}})

	// Op 1 starts, then finishes; op 2 starts.
	m, _ = send(m, tui.StatusMsg{Status: tui.StatusRunning, StepIndex: 1, StepTotal: 2})
	if v := m.View(); !strings.Contains(v, "1 - shrink_data all") || !strings.Contains(v, "[RUNNING]") {
		t.Fatalf("op 1 should read RUNNING:\n%s", v)
	}
	m, _ = send(m, tui.StepDoneMsg{Index: 1, Outcome: "success"})
	m, _ = send(m, tui.StatusMsg{Status: tui.StatusRunning, StepIndex: 2, StepTotal: 2})
	v := m.View()
	for _, want := range []string{"1 - shrink_data all", "[DONE]", "2 - rebuild_index dbo.T.IX", "[RUNNING]"} {
		if !strings.Contains(v, want) {
			t.Errorf("operations panel missing %q:\n%s", want, v)
		}
	}

	// The running op reads SUSPENDED while we are a victim.
	m, _ = send(m, tui.BlockedByMsg{Blocked: true, SPID: 104})
	if v := m.View(); !strings.Contains(v, "[SUSPENDED]") {
		t.Errorf("running op should read SUSPENDED while blocked:\n%s", v)
	}

	// A failed op shows FAILED.
	m, _ = send(m, tui.StepDoneMsg{Index: 2, Outcome: "failed"})
	if v := m.View(); !strings.Contains(v, "[FAILED]") {
		t.Errorf("op 2 should read FAILED:\n%s", v)
	}
}

func TestModelOperationsRowShowsDraining(t *testing.T) {
	// Regression: once the operations panel is populated, the running row must still reflect
	// the lifecycle status (DRAINING/etc.), not stay stuck on [RUNNING].
	m := tui.New("(running)", nil)
	m, _ = send(m, tea.WindowSizeMsg{Width: 120, Height: 40})
	m, _ = send(m, tui.OperationsMsg{Ops: []tui.OperationRow{{Index: 1, Label: "shrink_data all", Status: "TO RUN"}}})
	m, _ = send(m, tui.StatusMsg{Status: tui.StatusRunning, StepIndex: 1, StepTotal: 1})
	m, _ = send(m, tui.StatusMsg{Status: tui.StatusDraining}) // operator pressed 'd'
	if v := m.View(); !strings.Contains(v, "[DRAINING]") {
		t.Errorf("running row should read DRAINING once the drain is requested:\n%s", v)
	}
}

func TestModelResetsBlockIndicatorOnNewOp(t *testing.T) {
	// Regression: a new operation must not inherit the previous op's block indicator.
	m := tui.New("(running)", nil)
	m, _ = send(m, tea.WindowSizeMsg{Width: 120, Height: 40})
	m, _ = send(m, tui.StatusMsg{Status: tui.StatusRunning, StepIndex: 1, StepTotal: 2, StartedAt: time.Unix(1000, 0)})
	m, _ = send(m, tui.BlockedByMsg{Blocked: true, SPID: 104, WaitType: "LCK_M_SCH_M"})
	if v := m.View(); !strings.Contains(v, "BLOCKED by SPID 104") {
		t.Fatalf("op 1 should show the block:\n%s", v)
	}
	m, _ = send(m, tui.StatusMsg{Status: tui.StatusRunning, StepIndex: 2, StepTotal: 2, StartedAt: time.Unix(1100, 0)})
	if v := m.View(); strings.Contains(v, "BLOCKED by SPID 104") {
		t.Errorf("op 2 must not inherit op 1's stale block indicator:\n%s", v)
	}
}

func TestModelExpandSQLResetsWhenBlockerGone(t *testing.T) {
	const sql = "SELECT * FROM dbo.BIG WHERE REGIONID = 5 AND STATUS = 'ACTIVE_LONG_TAIL'"
	m := tui.New("op", nil)
	m, _ = send(m, tea.WindowSizeMsg{Width: 120, Height: 40})
	m, _ = send(m, tui.BlockersMsg{Blockers: []tui.Blocker{{SPID: 104, Login: "SVC", Query: sql}}})
	m, _ = send(m, key("enter"))
	if v := m.View(); !strings.Contains(v, "ACTIVE_LONG_TAIL") {
		t.Fatalf("SPID 104 SQL should be expanded:\n%s", v)
	}
	// A poll where 104 is gone, replaced by a different session: the expand must reset so the
	// new session's full SQL is not auto-shown.
	const other = "UPDATE dbo.OTHER SET X = 1 WHERE Y = 2 AND Z = 'DIFFERENT_TAIL_MARKER'"
	m, _ = send(m, tui.BlockersMsg{Blockers: []tui.Blocker{{SPID: 200, Login: "SVC2", Query: other}}})
	if v := m.View(); strings.Contains(v, "DIFFERENT_TAIL_MARKER") {
		t.Errorf("expand must reset when the pinned blocker disappears; SPID 200 full SQL leaked:\n%s", v)
	}
}

func TestModelOperationsWindowsToFitViewport(t *testing.T) {
	// A manifest expanded to many ops (index: ALL) must not push the lower panels off the
	// fixed alt-screen: the operations panel windows around the running op with a summary.
	const rows = 40
	m := tui.New("(running)", nil)
	m, _ = send(m, tea.WindowSizeMsg{Width: 120, Height: rows})
	ops := make([]tui.OperationRow, 60)
	for i := range ops {
		ops[i] = tui.OperationRow{Index: i + 1, Label: fmt.Sprintf("rebuild_index dbo.T.IX%03d", i+1), Status: "TO RUN"}
	}
	m, _ = send(m, tui.OperationsMsg{Ops: ops})
	m, _ = send(m, tui.StatusMsg{Status: tui.StatusRunning, StepIndex: 30, StepTotal: 60})
	for i := 1; i <= 29; i++ {
		m, _ = send(m, tui.StepDoneMsg{Index: i, Outcome: "success"})
	}
	m, _ = send(m, tui.BlockersMsg{Blockers: []tui.Blocker{{SPID: 58, Login: "app"}}})
	m, _ = send(m, tui.WaitsMsg{TotalMS: 1000, Categories: []tui.WaitCategory{{Name: "Locking", WaitMS: 1000, Tasks: 3}}})
	// The header's third line (data/log space) makes the header box taller; the operations
	// budget is computed from the other blocks' rendered heights, so this must still fit.
	m, _ = send(m, tui.SpaceMsg{DataMB: 1000, DataFreeMB: 100, LogBytes: 1000 * 1024 * 1024, LogUsedPercent: 95, ReuseWait: "LOG_BACKUP", LogAlert: true})
	v := m.View()

	// The whole dashboard fits the viewport — the lower, actionable panels are not clipped.
	if h := strings.Count(v, "\n") + 1; h > rows {
		t.Fatalf("view is %d lines, exceeds the %d-row terminal (lower panels clip):\n%s", h, rows, v)
	}
	for _, want := range []string{"30 - rebuild_index dbo.T.IX030", "60 ops", "29 done", "blocked sessions", "waits slowing the DDL", "[q] quit"} {
		if !strings.Contains(v, want) {
			t.Errorf("windowed view missing %q:\n%s", want, v)
		}
	}
	// Ops far from the running one are windowed out.
	for _, gone := range []string{"IX001", "IX060"} {
		if strings.Contains(v, gone) {
			t.Errorf("op %q should be windowed out of the operations panel:\n%s", gone, v)
		}
	}
}

func TestModelServerBanner(t *testing.T) {
	m := tui.New("(running)", nil)
	m, _ = send(m, tea.WindowSizeMsg{Width: 120, Height: 40})
	m, _ = send(m, tui.ServerInfoMsg{
		App: "0.3.0", Name: "SQLPROD01", Product: "SQL Server 2022", Database: "PRODDB",
		Edition: "standard", Recovery: "SIMPLE", ADR: false, RCSI: false, SnapshotIso: false,
	})
	v := m.View()
	for _, want := range []string{"SqlGoPace", "0.3.0", "SQLPROD01", "SQL Server 2022", "PRODDB", "ed=standard", "recovery=SIMPLE", "adr=f", "rcsi=f", "si=f"} {
		if !strings.Contains(v, want) {
			t.Errorf("server banner missing %q:\n%s", want, v)
		}
	}
}

func TestModelServerBannerNoSpaceLineBeforeFirstMsg(t *testing.T) {
	// Before any SpaceMsg arrives, the header shows only the two original lines: no
	// stray "data"/"log" line, and no crash reading zero-value fields.
	m := tui.New("(running)", nil)
	m, _ = send(m, tea.WindowSizeMsg{Width: 120, Height: 40})
	m, _ = send(m, tui.ServerInfoMsg{Name: "SQLPROD01", Product: "SQL Server 2022", Database: "PRODDB"})
	v := m.View()
	if strings.Contains(v, "data ") || strings.Contains(v, "log ") {
		t.Errorf("space line should not render before a SpaceMsg arrives:\n%s", v)
	}
}

func TestModelServerBannerSpaceLine(t *testing.T) {
	m := tui.New("(running)", nil)
	m, _ = send(m, tea.WindowSizeMsg{Width: 160, Height: 40})
	m, _ = send(m, tui.ServerInfoMsg{Name: "SQLPROD01", Product: "SQL Server 2022", Database: "PRODDB"})
	m, _ = send(m, tui.SpaceMsg{
		DataMB: 1_000_000, DataFreeMB: 92_000,
		LogBytes: 64 * 1024 * 1024 * 1024, LogUsedPercent: 63,
		ReuseWait: "LOG_BACKUP",
	})
	v := m.View()
	for _, want := range []string{"data 976.6 GB, 9.2% free", "log 64.0 GB, 37% free, reuse=LOG_BACKUP"} {
		if !strings.Contains(v, want) {
			t.Errorf("space line missing %q:\n%s", want, v)
		}
	}
}

// reuse=LOG_BACKUP says why the log cannot truncate, not since when. The age of the last
// log backup and of the oldest open transaction answer the next question, and each segment
// renders only when the server reported it.
func TestModelServerBannerSpaceLineLogHistory(t *testing.T) {
	m := tui.New("(running)", nil)
	m, _ = send(m, tea.WindowSizeMsg{Width: 200, Height: 40})
	m, _ = send(m, tui.SpaceMsg{
		DataMB: 500, DataFreeMB: 100, LogBytes: 200 * 1024 * 1024, LogUsedPercent: 10, ReuseWait: "LOG_BACKUP",
		LogBackupAgeSec: 754, HasLogBackup: true, OldestTxnSec: 185, HasOldestTxn: true,
	})
	if v := m.View(); !strings.Contains(v, "reuse=LOG_BACKUP, last log backup 12m34s ago, oldest txn 3m05s") {
		t.Errorf("space line missing the log history:\n%s", v)
	}
	m, _ = send(m, tui.SpaceMsg{DataMB: 500, DataFreeMB: 100, LogBytes: 200 * 1024 * 1024, LogUsedPercent: 10, ReuseWait: "NOTHING"})
	if v := m.View(); strings.Contains(v, "last log backup") || strings.Contains(v, "oldest txn") {
		t.Errorf("unreported history must not render:\n%s", v)
	}
}

func TestModelServerBannerSpaceLineSmallSizesInMB(t *testing.T) {
	// Below 1024 MB, sizes stay in MB rather than escalating to a fraction of a GB.
	m := tui.New("(running)", nil)
	m, _ = send(m, tea.WindowSizeMsg{Width: 160, Height: 40})
	m, _ = send(m, tui.SpaceMsg{
		DataMB: 500, DataFreeMB: 100,
		LogBytes: 200 * 1024 * 1024, LogUsedPercent: 10,
		ReuseWait: "NOTHING",
	})
	v := m.View()
	for _, want := range []string{"data 500 MB, 20.0% free", "log 200 MB, 90% free, reuse=NOTHING"} {
		if !strings.Contains(v, want) {
			t.Errorf("space line missing %q:\n%s", want, v)
		}
	}
}

func TestModelServerBannerLogAlertLine(t *testing.T) {
	// LogAlert is computed by the sender; the model/view render it as-is, no threshold
	// logic of its own. Regardless of styling (untestable here — lipgloss no-ops
	// outside a real terminal), the alerted line still carries the same facts.
	m := tui.New("(running)", nil)
	m, _ = send(m, tea.WindowSizeMsg{Width: 160, Height: 40})
	m, _ = send(m, tui.SpaceMsg{
		DataMB: 1000, DataFreeMB: 100,
		LogBytes: 1000 * 1024 * 1024, LogUsedPercent: 95,
		ReuseWait: "ACTIVE_TRANSACTION", LogAlert: true,
	})
	v := m.View()
	if !strings.Contains(v, "log 1000 MB, 5% free, reuse=ACTIVE_TRANSACTION") {
		t.Errorf("alerted space line missing expected facts:\n%s", v)
	}
}

func TestModelExpandSQL(t *testing.T) {
	const sql = "SELECT DL.SETTLEMENTDATE, V.VERSION FROM dbo.MEASUREMENT DL JOIN dbo.VERSIONS V ON V.ID = DL.VID WHERE DL.REGIONID = 5"
	m := tui.New("op", nil)
	m, _ = send(m, tea.WindowSizeMsg{Width: 120, Height: 40})
	m, _ = send(m, tui.BlockersMsg{Blockers: []tui.Blocker{{SPID: 104, Login: "SVC_OBS", Query: sql}}})

	// Collapsed: the query is truncated (ends with the ellipsis, full text absent).
	if v := m.View(); strings.Contains(v, sql) {
		t.Fatalf("collapsed: full SQL should be truncated, not shown in full:\n%s", v)
	}
	// Enter expands: the full SQL becomes visible.
	m, _ = send(m, key("enter"))
	if v := m.View(); !strings.Contains(v, "SETTLEMENTDATE") || !strings.Contains(v, "REGIONID = 5") {
		t.Errorf("expanded: full SQL should be shown:\n%s", v)
	}
	// Enter again collapses.
	m, _ = send(m, key("enter"))
	if v := m.View(); strings.Contains(v, "REGIONID = 5") {
		t.Errorf("collapsed again: full SQL tail should be hidden:\n%s", v)
	}
}

func TestModelResponsiveStacksNarrow(t *testing.T) {
	m := tui.New("op", nil)
	m, _ = send(m, tui.BlockersMsg{Blockers: []tui.Blocker{{SPID: 58}}})
	m, _ = send(m, tui.WaitsMsg{TotalMS: 1000, Categories: []tui.WaitCategory{{Name: "Locking", WaitMS: 1000, Tasks: 3}}})

	// Both a wide and a narrow terminal must render both panels (side by side vs stacked).
	for _, w := range []int{140, 50} {
		m, _ = send(m, tea.WindowSizeMsg{Width: w, Height: 40})
		v := m.View()
		if !strings.Contains(v, "blocked sessions") || !strings.Contains(v, "waits slowing the DDL") {
			t.Errorf("width %d: both panels should render:\n%s", w, v)
		}
	}
}

func TestModelHumanizesWaitDurations(t *testing.T) {
	m := tui.New("op", nil)
	m, _ = send(m, tui.WaitsMsg{
		TotalMS: 775170, // 12m55s
		Categories: []tui.WaitCategory{
			{Name: "Data I/O", WaitMS: 395329, Tasks: 496501},     // 6m35s
			{Name: "Transaction log", WaitMS: 2785, Tasks: 1393},  // 2.8s
			{Name: "Page latch (tempdb)", WaitMS: 220, Tasks: 26}, // 220ms
		},
	})
	v := m.View()
	for _, want := range []string{"total 12m55s", "6m35s", "2.8s", "220ms"} {
		if !strings.Contains(v, want) {
			t.Errorf("View() should humanize waits, missing %q:\n%s", want, v)
		}
	}
	if strings.Contains(v, "775170ms") || strings.Contains(v, "395329ms") {
		t.Errorf("raw millisecond values should not appear:\n%s", v)
	}
}

func TestModelShowsShrinkProgress(t *testing.T) {
	m := tui.New("shrink DataFile", nil)
	m, _ = send(m, tui.ShrinkMsg{
		File: "DataFile", Type: "data", CurrentMB: 6_000_000, StartMB: 8_388_608, FinalMB: 900_000,
		StepMB: 512, Percent: 0.32, Chunks: 128, ChunksRemaining: 140, ETASeconds: 2832,
		AvgChunkSeconds: 12,
	})
	v := m.View()
	// Sizes are humanized to GB/TB; chunk count, average cadence, estimate and ETA appear on
	// the detail line.
	for _, want := range []string{"shrink DataFile (data)", "5.72 TB", "878.9 GB target", "32%",
		"step 512 MB", "chunk 128 done", "avg 12.0s/chunk", "~140 left", "ETA 47m12s"} {
		if !strings.Contains(v, want) {
			t.Errorf("View() missing %q:\n%s", want, v)
		}
	}
	if strings.Contains(v, "6000000") {
		t.Errorf("raw megabyte values should be humanized:\n%s", v)
	}
}

func TestHumanizeMBRendersReadableSizes(t *testing.T) {
	// exercised through the shrink render; assert the boundary units directly here.
	m := tui.New("op", nil)
	m, _ = send(m, tui.ShrinkMsg{File: "F", Type: "data", CurrentMB: 500, StartMB: 500, FinalMB: 100, StepMB: 50})
	if v := m.View(); !strings.Contains(v, "500 MB") {
		t.Errorf("sub-GB should stay in MB:\n%s", v)
	}
}

func TestModelResetsShrinkOnNewOperation(t *testing.T) {
	m := tui.New("shrink DataFile", nil)
	m, _ = send(m, tui.ShrinkMsg{File: "DataFile", CurrentMB: 6_000_000, StartMB: 8_388_608, FinalMB: 900_000, Percent: 0.32})
	// A new operation starts (StartedAt set): the stale shrink line must disappear.
	m, _ = send(m, tui.StatusMsg{Status: tui.StatusRunning, Operation: "rebuild_index dbo.T.IX",
		StepIndex: 2, StepTotal: 5, StartedAt: time.Unix(1000, 0)})
	if v := m.View(); strings.Contains(v, "shrink DataFile") {
		t.Errorf("shrink line should clear when a new operation starts:\n%s", v)
	}
}

func TestModelShowsAlertAndKeepsItSticky(t *testing.T) {
	m := tui.New("shrink DataFile", nil)
	m, _ = send(m, tui.AlertMsg{
		Title: "manifest failed: 020_shrink.yaml — preflight failed",
		Lines: []string{"permissions: shrink/check_db require db_owner (in this database) or sysadmin"},
	})
	// A later, unrelated update must not clear the alert (it is sticky, unlike LogMsg).
	m, _ = send(m, tui.BlockersMsg{Blockers: []tui.Blocker{{SPID: 9}}})

	v := m.View()
	for _, want := range []string{"manifest failed: 020_shrink.yaml", "db_owner", "⚠"} {
		if !strings.Contains(v, want) {
			t.Errorf("View() missing alert %q:\n%s", want, v)
		}
	}
}

// TestModelKeepsOnlyLatestLogFullAlert pins H3 (docs/specs/REVIEW-2026-09-15-harm.md):
// repeated log-full alerts must not accumulate — only the latest is ever shown — and
// they must not push failure alerts (the sticky AlertMsg list) out of the way.
func TestModelKeepsOnlyLatestLogFullAlert(t *testing.T) {
	m := tui.New("rebuild_heap dbo.T1", nil)
	m, _ = send(m, tui.AlertMsg{Title: "manifest failed: 020_shrink.yaml — preflight failed"})
	m, _ = send(m, tui.LogFullAlertMsg{Title: "transaction log 91% full (reuse_wait=LOG_BACKUP)"})
	m, _ = send(m, tui.LogFullAlertMsg{Title: "transaction log 96% full (reuse_wait=LOG_BACKUP)"})

	v := m.View()
	if strings.Count(v, "transaction log") != 1 {
		t.Errorf("View() should show exactly one log-full alert (latest only), got:\n%s", v)
	}
	if strings.Contains(v, "91% full") {
		t.Errorf("View() should show only the latest log-full alert, not the superseded one:\n%s", v)
	}
	if !strings.Contains(v, "96% full") {
		t.Errorf("View() missing the latest log-full alert:\n%s", v)
	}
	if !strings.Contains(v, "manifest failed: 020_shrink.yaml") {
		t.Errorf("the log-full alert must not displace the failure alert:\n%s", v)
	}
}

func TestModelShowsConflictingJobsAndReplacesThem(t *testing.T) {
	m := tui.New("reorganize_index dbo.MEASUREMENT", nil)
	m, _ = send(m, tui.ConflictingJobsMsg{Jobs: []string{"IndexOptimize - USER_DATABASES (step 1)"}})
	if got := m.View(); !strings.Contains(got, "IndexOptimize - USER_DATABASES (step 1)") {
		t.Errorf("view does not show the conflicting job\n---\n%s", got)
	}

	// Replace semantics, not append: a second message supersedes the first.
	m, _ = send(m, tui.ConflictingJobsMsg{Jobs: []string{"Nightly stats (step 2)"}})
	got := m.View()
	if strings.Contains(got, "IndexOptimize") {
		t.Errorf("view still shows the superseded job\n---\n%s", got)
	}
	if !strings.Contains(got, "Nightly stats (step 2)") {
		t.Errorf("view does not show the replacement job\n---\n%s", got)
	}

	// An empty set clears the line at the end of a manifest.
	m, _ = send(m, tui.ConflictingJobsMsg{Jobs: nil})
	if got := m.View(); strings.Contains(got, "Nightly stats") {
		t.Errorf("view still shows a job after the set was cleared\n---\n%s", got)
	}
}

func TestModelShowsHeapScopesAndReplacesThem(t *testing.T) {
	m := tui.New("rebuild_heap dbo.T1", nil)
	m, _ = send(m, tui.HeapScopeMsg{Lines: []string{"operation 1 dbo.T1: +2 nonclustered, 5.0 GB rewritten"}})
	got := m.View()
	if !strings.Contains(got, "heap rebuild scope") || !strings.Contains(got, "dbo.T1") {
		t.Errorf("view does not show the heap scope\n---\n%s", got)
	}

	// Replace semantics, not append: a second message supersedes the first.
	m, _ = send(m, tui.HeapScopeMsg{Lines: []string{"operation 2 dbo.T2: +1 nonclustered, 10.0 GB rewritten"}})
	got = m.View()
	if strings.Contains(got, "dbo.T1") && strings.Contains(got, "2 nonclustered") {
		// T1 might still appear in the operations panel, but the scope line should be gone
		// Check that the specific scope (with the nonclustered count) is gone from the alerts
		alertSection := got[:strings.Index(got, "operations")+1]
		if strings.Contains(alertSection, "dbo.T1") {
			t.Errorf("view still shows the superseded scope in alerts\n---\n%s", got)
		}
	}
	if !strings.Contains(got, "dbo.T2") || !strings.Contains(got, "heap rebuild scope") {
		t.Errorf("view does not show the replacement scope\n---\n%s", got)
	}

	// An empty set clears the block at the end of a manifest.
	m, _ = send(m, tui.HeapScopeMsg{Lines: nil})
	if got := m.View(); strings.Contains(got, "heap rebuild scope") {
		t.Errorf("view still shows heap scope after the set was cleared\n---\n%s", got)
	}
}

func TestModelHeapScopesDoNotDisplaceAlerts(t *testing.T) {
	m := tui.New("op", nil)
	m, _ = send(m, tui.AlertMsg{Title: "manifest failed: 010_rebuild.yaml", Lines: []string{"permission denied"}})
	m, _ = send(m, tui.HeapScopeMsg{Lines: []string{"operation 1 dbo.T: +1 nonclustered, 2.0 GB rewritten"}})
	got := m.View()
	if !strings.Contains(got, "manifest failed") {
		t.Errorf("view lost the failure alert when adding heap scope\n---\n%s", got)
	}
	if !strings.Contains(got, "permission denied") {
		t.Errorf("view lost the failure detail when adding heap scope\n---\n%s", got)
	}
	if !strings.Contains(got, "+1 nonclustered") {
		t.Errorf("view does not show the heap scope\n---\n%s", got)
	}
}

func TestModelHeapScopesCappedAtFive(t *testing.T) {
	// Seven scope lines: should show 5 + 1 "+2 more" line.
	lines := []string{
		"operation 1 dbo.T1: +1 nonclustered",
		"operation 2 dbo.T2: +2 nonclustered",
		"operation 3 dbo.T3: +3 nonclustered",
		"operation 4 dbo.T4: +4 nonclustered",
		"operation 5 dbo.T5: +5 nonclustered",
		"operation 6 dbo.T6: +6 nonclustered",
		"operation 7 dbo.T7: +7 nonclustered",
	}
	m := tui.New("op", nil)
	m, _ = send(m, tui.HeapScopeMsg{Lines: lines})
	got := m.View()
	// Check first 5 are shown.
	for i := 1; i <= 5; i++ {
		if !strings.Contains(got, fmt.Sprintf("dbo.T%d", i)) {
			t.Errorf("view missing scope line for T%d\n---\n%s", i, got)
		}
	}
	// Check "more" line is shown.
	if !strings.Contains(got, "+2 more") {
		t.Errorf("view missing '+2 more' indicator\n---\n%s", got)
	}
	// Check last 2 are NOT shown (they're beyond the cap).
	for i := 6; i <= 7; i++ {
		if strings.Contains(got, fmt.Sprintf("dbo.T%d", i)) {
			t.Errorf("view should not show scope line for T%d (beyond cap)\n---\n%s", i, got)
		}
	}
}

func TestModelHeapScopesEmptyDoesNotAffectAlerts(t *testing.T) {
	m := tui.New("op", nil)
	m, _ = send(m, tui.AlertMsg{Title: "manifest failed", Lines: []string{"error"}})
	m, _ = send(m, tui.HeapScopeMsg{Lines: []string{}})
	got := m.View()
	if !strings.Contains(got, "manifest failed") {
		t.Errorf("view lost the failure alert when sending empty heap scope\n---\n%s", got)
	}
}

func TestModelKillBlockerAction(t *testing.T) {
	actions := make(chan tui.Action, 4)
	m := tui.New("op", actions)
	m, _ = send(m, tui.BlockersMsg{Blockers: []tui.Blocker{{SPID: 58}, {SPID: 61}}})
	m, _ = send(m, key("x")) // opens the confirmation
	_, _ = send(m, key("y"))

	a, ok := drain(t, actions)
	if !ok {
		t.Fatalf("no action emitted")
	}
	if a.Kind != tui.ActionKillBlocker || a.SPID != 58 {
		t.Errorf("action = %+v, want KillBlocker SPID 58", a)
	}
}

func TestModelKillTracksSPIDNotIndex(t *testing.T) {
	actions := make(chan tui.Action, 4)
	m := tui.New("op", actions)
	m, _ = send(m, tui.BlockersMsg{Blockers: []tui.Blocker{{SPID: 51}, {SPID: 52}, {SPID: 53}}})
	m, _ = send(m, key("down")) // select SPID 52 (index 1)
	// A poll drops SPID 51 and reorders: SPID 52 is now at index 0. The cursor must follow
	// the identity, so `x` still targets 52 — not whatever now sits at the old index 1.
	m, _ = send(m, tui.BlockersMsg{Blockers: []tui.Blocker{{SPID: 52}, {SPID: 53}}})
	m, _ = send(m, key("x"))
	_, _ = send(m, key("y"))
	a, ok := drain(t, actions)
	if !ok || a.Kind != tui.ActionKillBlocker || a.SPID != 52 {
		t.Errorf("kill = %+v ok=%t, want KillBlocker SPID 52 (selection tracked by identity)", a, ok)
	}
}

// TestKillDDLNeedsConfirmation pins the gate on `k`. It terminates OUR running DDL: on a
// non-resumable operation that discards every hour of work and starts a rollback holding
// the same locks, which cannot be stopped. It used to fire on one keystroke, while the
// neighboring `x` — strictly less damaging, since it only loses a foreign session's
// transaction — was given a confirmation in 0.24.0.
func TestKillDDLNeedsConfirmation(t *testing.T) {
	actions := make(chan tui.Action, 4)
	m := tui.New("rebuild_index dbo.MEASUREMENT", actions)
	m, _ = send(m, tui.ServerInfoMsg{Edition: "standard", ADR: false})
	m, _ = send(m, tui.StatusMsg{Status: tui.StatusRunning, StartedAt: time.Now().Add(-4 * time.Hour)})
	m, _ = send(m, tui.ProgressMsg{Percent: 63})

	m, _ = send(m, key("k"))
	if a, ok := drain(t, actions); ok {
		t.Fatalf("k emitted %+v without confirmation", a)
	}

	view := m.View()
	// Assert on text only the prompt produces. The operation label and the percentage
	// also appear in the normal panels, so matching those would pass with no prompt at
	// all; TestKillDDLConfirmShowsElapsedWork checks the cost figures against the
	// prompt body itself, where they can only come from the prompt.
	if !strings.Contains(view, "kill our own running DDL") {
		t.Errorf("k did not open a confirmation prompt:\n%s", view)
	}
	// On a tier without RESUMABLE the rollback is total and uninterruptible. Saying so is
	// the whole reason this prompt exists rather than a bare "are you sure?".
	if !strings.Contains(strings.ToLower(view), "cannot be stopped") {
		t.Errorf("confirmation does not say the rollback cannot be stopped:\n%s", view)
	}

	_, _ = send(m, key("y"))
	if a, ok := drain(t, actions); !ok || a.Kind != tui.ActionKillDDL {
		t.Errorf("after confirming, action = %+v ok=%t, want KillDDL", a, ok)
	}
}

// Only "y" confirms, so a stray keystroke at the prompt cannot destroy hours of work.
func TestKillDDLConfirmationCancels(t *testing.T) {
	actions := make(chan tui.Action, 4)
	m := tui.New("rebuild_index dbo.MEASUREMENT", actions)

	m, _ = send(m, key("k"))
	m, _ = send(m, key("n"))
	if a, ok := drain(t, actions); ok {
		t.Fatalf("a key other than y emitted %+v; the prompt must cancel", a)
	}
	// And the console is usable again rather than stuck in the prompt.
	_, _ = send(m, key("d"))
	if a, ok := drain(t, actions); !ok || a.Kind != tui.ActionDrain {
		t.Errorf("after canceling, d = %+v ok=%t, want Drain (prompt should have closed)", a, ok)
	}
}

// Accelerated Database Recovery makes the rollback cheap, so the prompt must not tell an
// operator on an ADR database that it will hold locks for hours.
func TestKillDDLConfirmationMentionsADR(t *testing.T) {
	actions := make(chan tui.Action, 4)
	m := tui.New("rebuild_index dbo.MEASUREMENT", actions)
	m, _ = send(m, tui.ServerInfoMsg{Edition: "enterprise", ADR: true})

	m, _ = send(m, key("k"))
	if !strings.Contains(m.View(), "ADR") {
		t.Errorf("confirmation does not mention ADR on a database that has it:\n%s", m.View())
	}
}

func TestModelDrainAction(t *testing.T) {
	actions := make(chan tui.Action, 4)
	m := tui.New("op", actions)
	m, _ = send(m, key("d"))

	a, ok := drain(t, actions)
	if !ok || a.Kind != tui.ActionDrain {
		t.Errorf("d = %+v ok=%t, want ActionDrain", a, ok)
	}
	if v := m.View(); !strings.Contains(v, "DRAINING") {
		t.Errorf("View() should show DRAINING after 'd':\n%s", v)
	}
}

func TestModelQuit(t *testing.T) {
	actions := make(chan tui.Action, 4)
	m := tui.New("op", actions)
	_, cmd := send(m, key("q"))
	if cmd == nil {
		t.Errorf("q should return a quit command")
	}
	if a, ok := drain(t, actions); !ok || a.Kind != tui.ActionQuit {
		t.Errorf("q action = %+v ok=%t, want Quit", a, ok)
	}
}

func TestModelIgnoreFlowEmitsAction(t *testing.T) {
	actions := make(chan tui.Action, 4)
	m := tui.New("op", actions)
	m, _ = send(m, tui.BlockersMsg{Blockers: []tui.Blocker{
		{SPID: 53, Program: "ReportingService", Login: "svc", Host: "BATCH01"},
	}})
	m, _ = send(m, key("i")) // open the ignore-criterion prompt
	_, _ = send(m, key("a")) // ignore by app_name

	a, ok := drain(t, actions)
	if !ok {
		t.Fatal("no action emitted")
	}
	if a.Kind != tui.ActionIgnoreBlocker || a.Criterion != "app_name" || a.Value != "ReportingService" || a.SPID != 53 {
		t.Errorf("emitted %+v, want app_name ignore for SPID 53 ReportingService", a)
	}
}

func TestModelIgnorePromptCancel(t *testing.T) {
	actions := make(chan tui.Action, 4)
	m := tui.New("op", actions)
	m, _ = send(m, tui.BlockersMsg{Blockers: []tui.Blocker{{SPID: 53, Program: "X"}}})
	m, _ = send(m, key("i"))
	m, _ = send(m, tea.KeyMsg{Type: tea.KeyEsc}) // cancel the prompt

	if a, ok := drain(t, actions); ok {
		t.Errorf("cancel should emit nothing, got %+v", a)
	}
	if v := m.View(); !strings.Contains(v, "[i] ignore") {
		t.Errorf("after cancel the normal help (with [i] ignore) should show:\n%s", v)
	}
}

func TestModelIgnorePromptShowsCriteria(t *testing.T) {
	m := tui.New("op", make(chan tui.Action, 1))
	m, _ = send(m, tui.BlockersMsg{Blockers: []tui.Blocker{{SPID: 7, Program: "Rep", Login: "svc", Host: "h1"}}})
	m, _ = send(m, key("i"))
	v := m.View()
	for _, want := range []string{"ignore SPID 7 as:", "[a] app=Rep", "[l] login=svc", "[h] host=h1"} {
		if !strings.Contains(v, want) {
			t.Errorf("criterion prompt missing %q:\n%s", want, v)
		}
	}
}

func TestModelLogMsgShownAsNotice(t *testing.T) {
	m := tui.New("op", nil)
	m, _ = send(m, tui.LogMsg{Line: "ignoring SPID 53 by app_name"})
	if v := m.View(); !strings.Contains(v, "ignoring SPID 53 by app_name") {
		t.Errorf("LogMsg should appear in the view:\n%s", v)
	}
}

// TestKillNeedsConfirmation pins the gate on `x`. The list it acts on is the sessions
// our DDL is *blocking* — our victims, not our aggressors — so killing one frees
// nothing and simply destroys a user's work. It used to fire on one keystroke, with
// no confirmation and no information beyond a SPID.
func TestKillNeedsConfirmation(t *testing.T) {
	actions := make(chan tui.Action, 4)
	m := tui.New("op", actions)
	m, _ = send(m, tui.BlockersMsg{Blockers: []tui.Blocker{
		{SPID: 58, Login: "APP_USER", Host: "APP01", Program: "OrderEntry",
			Query: "SELECT * FROM dbo.MEASUREMENT", OpenTransactions: 2},
	}})

	m, _ = send(m, key("x"))
	if a, ok := drain(t, actions); ok {
		t.Fatalf("x emitted %+v without confirmation", a)
	}

	view := m.View()
	for _, want := range []string{"58", "APP_USER", "OrderEntry", "2"} {
		if !strings.Contains(view, want) {
			t.Errorf("confirmation prompt does not show %q; the operator cannot judge the kill:\n%s", want, view)
		}
	}
	// The direction has to be stated. "blocked" is what this session is, not what it does.
	if !strings.Contains(strings.ToLower(view), "waiting on") {
		t.Errorf("confirmation prompt does not say the session is waiting on us:\n%s", view)
	}

	_, _ = send(m, key("y"))
	a, ok := drain(t, actions)
	if !ok || a.Kind != tui.ActionKillBlocker || a.SPID != 58 {
		t.Errorf("after confirming, action = %+v ok=%t, want KillBlocker SPID 58", a, ok)
	}
}

// TestKillConfirmationCancels: any key but the confirmation dismisses the prompt.
func TestKillConfirmationCancels(t *testing.T) {
	for _, k := range []string{"n", "esc", "q"} {
		t.Run(k, func(t *testing.T) {
			actions := make(chan tui.Action, 4)
			m := tui.New("op", actions)
			m, _ = send(m, tui.BlockersMsg{Blockers: []tui.Blocker{{SPID: 58}}})
			m, _ = send(m, key("x"))
			m, _ = send(m, key(k))
			if a, ok := drain(t, actions); ok {
				t.Errorf("%q after the prompt emitted %+v, want nothing", k, a)
			}
			if strings.Contains(m.View(), "kill SPID") {
				t.Errorf("prompt still open after %q:\n%s", k, m.View())
			}
		})
	}
}

// TestKillConfirmationKeepsItsTarget: the session list is replaced on every poll, including
// while the prompt is open. "y" must act on the session the operator pressed "x" on, with
// the login_time seen then, so the kill's own re-check can refuse it if it has left. Reading
// the list at "y" would hand the re-check the newcomer's login_time, which always matches.
func TestKillConfirmationKeepsItsTarget(t *testing.T) {
	target := tui.Blocker{SPID: 104, LoginTime: "2026-12-31T14:00:00.000", Login: "APP_USER"}
	cases := map[string][]tui.Blocker{
		"SPID reused":    {{SPID: 104, LoginTime: "2026-12-31T14:01:30.000", Login: "NEWCOMER"}},
		"session gone":   {{SPID: 200, LoginTime: "2026-12-31T13:00:00.000", Login: "NEWCOMER"}},
		"nobody left":    nil,
		"list reordered": {{SPID: 200, Login: "NEWCOMER"}, target},
	}
	for name, refreshed := range cases {
		t.Run(name, func(t *testing.T) {
			actions := make(chan tui.Action, 4)
			m := tui.New("op", actions)
			m, _ = send(m, tui.BlockersMsg{Blockers: []tui.Blocker{target}})
			m, _ = send(m, key("x"))
			m, _ = send(m, tui.BlockersMsg{Blockers: refreshed})

			if v := m.View(); !strings.Contains(v, "kill SPID 104") {
				t.Errorf("the prompt no longer names the session it was opened on:\n%s", v)
			}
			_, _ = send(m, key("y"))
			a, ok := drain(t, actions)
			if !ok || a.Kind != tui.ActionKillBlocker || a.SPID != target.SPID || a.LoginTime != target.LoginTime {
				t.Errorf("action = %+v ok=%t, want KillBlocker SPID %d login_time %s", a, ok, target.SPID, target.LoginTime)
			}
		})
	}
}

// TestKillAndRememberIsGone: `X` wrote its rule into kill_blocking_sessions, which
// BlockerKiller only ever matches against the session blocking *us*. A session we are
// blocking can never be that, so the rule was inert by construction and left the
// operator believing recurrences were handled. The roster (`b`) is the working path
// for arming a rule against a real blocker.
func TestKillAndRememberIsGone(t *testing.T) {
	actions := make(chan tui.Action, 4)
	m := tui.New("op", actions)
	m, _ = send(m, tui.BlockersMsg{Blockers: []tui.Blocker{{SPID: 104, Login: "SVC_RPT"}}})
	m, _ = send(m, key("X"))

	if a, ok := drain(t, actions); ok {
		t.Errorf("X emitted %+v, want nothing", a)
	}
	if strings.Contains(m.View(), "kill+auto-kill") {
		t.Errorf("the kill+remember prompt is still reachable:\n%s", m.View())
	}
	if strings.Contains(m.View(), "[X]") {
		t.Errorf("the footer still offers [X]:\n%s", m.View())
	}
}

// TestOperationRowKeepsItsDetail: the row is the only per-operation line the console keeps
// for the whole run. A LogMsg — a kill, an ignore answer — must not disturb it, which is
// exactly how the 0.34.0 rollback-on-cancel notice got erased (single notice slot).
func TestOperationRowKeepsItsDetail(t *testing.T) {
	m := tui.New("rebuild_heap dbo.MEASUREMENT", nil)
	m, _ = send(m, tui.OperationsMsg{Ops: []tui.OperationRow{
		{Index: 1, Label: "rebuild_heap dbo.MEASUREMENT", Status: "TO RUN", Detail: "cancel only · +2 nonclustered, 8.1 GB rewritten"},
	}})
	m, _ = send(m, tui.LogMsg{Line: "killed blocker SPID 53"})
	if v := m.View(); !strings.Contains(v, "cancel only · +2 nonclustered, 8.1 GB rewritten") {
		t.Errorf("row detail lost after a LogMsg:\n%s", v)
	}

	m, _ = send(m, tui.StepDoneMsg{Index: 1, Outcome: "success", Detail: "8.1 GB -> 5.4 GB (-33.3%)"})
	v := m.View()
	if !strings.Contains(v, "8.1 GB -> 5.4 GB (-33.3%)") {
		t.Errorf("finished row missing the size result:\n%s", v)
	}
	if strings.Contains(v, "cancel only") {
		t.Errorf("finished row still shows the start detail:\n%s", v)
	}
}

func TestFinishedOperationRowShowsItsTotalDuration(t *testing.T) {
	// A finished row must carry its own total duration: the live "elapsed" counter tracks the
	// running operation only and is reset when the next one starts, so without this the row
	// loses its timing the moment the manifest moves on.
	m := tui.New("(running)", nil)
	m, _ = send(m, tea.WindowSizeMsg{Width: 120, Height: 40})
	m, _ = send(m, tui.OperationsMsg{Ops: []tui.OperationRow{
		{Index: 1, Label: "shrink_data all", Status: "TO RUN"},
		{Index: 2, Label: "rebuild_index dbo.T.IX", Status: "TO RUN"},
		{Index: 3, Label: "update_stats dbo.T", Status: "TO RUN"},
	}})

	m, _ = send(m, tui.StatusMsg{Status: tui.StatusRunning, StepIndex: 1, StepTotal: 3, StartedAt: time.Now()})
	m, _ = send(m, tui.StepDoneMsg{Index: 1, Outcome: "success", Duration: 83 * time.Second})
	m, _ = send(m, tui.StatusMsg{Status: tui.StatusRunning, StepIndex: 2, StepTotal: 3, StartedAt: time.Now()})
	m, _ = send(m, tui.StepDoneMsg{Index: 2, Outcome: "failed", Duration: 2 * time.Hour})
	m, _ = send(m, tui.StatusMsg{Status: tui.StatusRunning, StepIndex: 3, StepTotal: 3, StartedAt: time.Now()})

	v := m.View()
	if !strings.Contains(v, "(01:23)") {
		t.Errorf("finished row should keep its total duration after the next op starts:\n%s", v)
	}
	if !strings.Contains(v, "(2:00:00)") {
		t.Errorf("failed row should carry its total duration too:\n%s", v)
	}
}

func TestOperationRowWithoutDurationShowsNoParentheses(t *testing.T) {
	// A duration the engine never reported must render as nothing, not "(00:00)".
	m := tui.New("(running)", nil)
	m, _ = send(m, tea.WindowSizeMsg{Width: 120, Height: 40})
	m, _ = send(m, tui.OperationsMsg{Ops: []tui.OperationRow{{Index: 1, Label: "shrink_data all", Status: "TO RUN"}}})
	m, _ = send(m, tui.StepDoneMsg{Index: 1, Outcome: "skipped"})
	if v := m.View(); strings.Contains(v, "(00:00)") {
		t.Errorf("row with no reported duration should show no timing:\n%s", v)
	}
}

func TestOperationsPanelNamesTheRunningManifest(t *testing.T) {
	// A campaign queues several manifests, and the console's only manifest-level cue was the
	// "op i/N" counter — which restarts at 1 for each one, so it says where you are inside a
	// manifest and never which manifest that is.
	m := tui.New("(running)", nil)
	m, _ = send(m, tea.WindowSizeMsg{Width: 120, Height: 40})
	m, _ = send(m, tui.OperationsMsg{
		Manifest: "030_compress_indexes.yaml",
		Ops:      []tui.OperationRow{{Index: 1, Label: "rebuild_index dbo.T.IX", Status: "TO RUN"}},
	})
	if v := m.View(); !strings.Contains(v, "operations — 030_compress_indexes.yaml") {
		t.Errorf("operations panel should name the running manifest:\n%s", v)
	}
}

func TestOperationsPanelTitleWithoutAManifestName(t *testing.T) {
	// The panel predates the name and is fed by tests and by any caller that has none; a
	// missing name leaves the title bare rather than trailing a separator.
	m := tui.New("(running)", nil)
	m, _ = send(m, tea.WindowSizeMsg{Width: 120, Height: 40})
	m, _ = send(m, tui.OperationsMsg{Ops: []tui.OperationRow{{Index: 1, Label: "shrink_data all", Status: "TO RUN"}}})
	v := m.View()
	if !strings.Contains(v, "operations") || strings.Contains(v, "operations —") {
		t.Errorf("a nameless manifest should leave the title bare:\n%s", v)
	}
}

func TestModelServerBannerNoLoadLineBeforeFirstMsg(t *testing.T) {
	// Before any load message arrives the header shows no load line at all, rather than
	// an idle-looking "cpu 0%" on a server nobody has read yet.
	m := tui.New("(running)", nil)
	m, _ = send(m, tea.WindowSizeMsg{Width: 160, Height: 40})
	m, _ = send(m, tui.ServerInfoMsg{Name: "SQLPROD01", Product: "SQL Server 2022", Database: "PRODDB"})
	v := m.View()
	if strings.Contains(v, "cpu ") || strings.Contains(v, "active request") || strings.Contains(v, "runnable ") {
		t.Errorf("load line should not render before a load message arrives:\n%s", v)
	}
}

func TestModelServerBannerLoadLine(t *testing.T) {
	m := tui.New("(running)", nil)
	m, _ = send(m, tea.WindowSizeMsg{Width: 160, Height: 40})
	m, _ = send(m, tui.ServerLoadMsg{
		CPUKnown: true, BusyPercent: 45, SQLPercent: 32,
		RunnableTasks: 24, Schedulers: 16, RunnableAlert: true,
	})
	m, _ = send(m, tui.ActiveRequestsMsg{Count: 18})
	v := m.View()
	for _, want := range []string{"cpu 45% (sql 32, other 13)", "runnable 24/16", "18 active requests"} {
		if !strings.Contains(v, want) {
			t.Errorf("load line missing %q:\n%s", want, v)
		}
	}
}

func TestModelServerBannerLoadLineWithoutCPU(t *testing.T) {
	// The scheduler-monitor ring buffer can be unreadable (Azure SQL Database service
	// objectives, a permission the login lacks). The rest of the line must still render,
	// and no fabricated percentage may appear.
	m := tui.New("(running)", nil)
	m, _ = send(m, tea.WindowSizeMsg{Width: 160, Height: 40})
	m, _ = send(m, tui.ServerLoadMsg{RunnableTasks: 2, Schedulers: 8})
	m, _ = send(m, tui.ActiveRequestsMsg{Count: 1})
	v := m.View()
	if strings.Contains(v, "cpu ") {
		t.Errorf("CPU shown although the sender reported it unknown:\n%s", v)
	}
	for _, want := range []string{"runnable 2/8", "1 active request"} {
		if !strings.Contains(v, want) {
			t.Errorf("load line missing %q:\n%s", want, v)
		}
	}
	if strings.Contains(v, "1 active requests") {
		t.Errorf("singular request count rendered as a plural:\n%s", v)
	}
}

func TestModelServerBannerActiveRequestsAlone(t *testing.T) {
	// The two halves arrive on different cadences (requests on the blocking poll, CPU on
	// the coarser progress poll), so the first one to arrive must render on its own.
	m := tui.New("(running)", nil)
	m, _ = send(m, tea.WindowSizeMsg{Width: 160, Height: 40})
	m, _ = send(m, tui.ActiveRequestsMsg{Count: 7})
	v := m.View()
	if !strings.Contains(v, "7 active requests") {
		t.Errorf("active requests alone did not render:\n%s", v)
	}
	if strings.Contains(v, "runnable ") {
		t.Errorf("runnable rendered although no ServerLoadMsg arrived:\n%s", v)
	}
}

// TestProgressETARendersInMinutes: a raw second count past a few minutes is unreadable
// ("ETA: 395s"). The console already humanizes every other duration; the generic
// progress line must too.
func TestProgressETARendersInMinutes(t *testing.T) {
	m := tui.New("rebuild_index dbo.T.IX", nil)
	m, _ = send(m, tui.ProgressMsg{Percent: 42, ETASeconds: 395})
	view := m.View()
	if !strings.Contains(view, "6m35s") {
		t.Errorf("View() should render a 395s ETA as 6m35s\n%s", view)
	}
	if strings.Contains(view, "395s") {
		t.Errorf("View() still shows the raw second count\n%s", view)
	}
}

// TestProgressETAOmittedWhenUnknown: no measurement yet means no ETA, not "ETA: 0s".
func TestProgressETAOmittedWhenUnknown(t *testing.T) {
	m := tui.New("rebuild_index dbo.T.IX", nil)
	m, _ = send(m, tui.ProgressMsg{Percent: 0, ETASeconds: 0})
	if view := m.View(); strings.Contains(view, "ETA") {
		t.Errorf("View() announces an ETA it has not measured\n%s", view)
	}
}

// Some statements never feed sys.dm_exec_requests.percent_complete (an ALTER COLUMN, an
// offline CREATE INDEX on older versions). The console read "progress: 0%" for their whole
// run, which says "stuck at the start", not "not reported". Until the server reports a
// figure, say so.
func TestProgressUnreportedReadsNA(t *testing.T) {
	m := tui.New("alter_column dbo.T.C", nil)
	m, _ = send(m, tui.ProgressMsg{Percent: 0})
	v := m.View()
	if strings.Contains(v, "progress: 0%") || !strings.Contains(v, "progress: n/a") {
		t.Errorf("an unreported percentage must read n/a, not 0%%\n%s", v)
	}
	m, _ = send(m, tui.ProgressMsg{Percent: 12})
	if v := m.View(); !strings.Contains(v, "progress: 12%") {
		t.Errorf("a reported percentage must be shown\n%s", v)
	}
}

// A resumable operation held by transaction-log pressure is stopped, not running. The
// console said RUNNING for the whole pause and kept the last ETA on screen, which is
// indistinguishable from a hung rebuild — the reaction that explains it only ever reached
// the .log sidecar, because in console mode the engine's narration goes to io.Discard.
func TestPausedShowsReasonAndHidesStaleETA(t *testing.T) {
	m := tui.New("rebuild_index dbo.T.IX", nil)
	m, _ = send(m, tui.ProgressMsg{Percent: 97, ETASeconds: 120})
	m, _ = send(m, tui.PausedMsg{Paused: true, Reason: "transaction log over cap (reuse_wait=LOG_BACKUP)"})
	v := m.View()
	if !strings.Contains(v, "[PAUSED]") {
		t.Errorf("a paused operation must not read RUNNING\n%s", v)
	}
	if !strings.Contains(v, "LOG_BACKUP") {
		t.Errorf("the operator must see WHY it is paused\n%s", v)
	}
	if strings.Contains(v, "ETA") {
		t.Errorf("the ETA is frozen while paused and must not be shown\n%s", v)
	}
	if !strings.Contains(v, "97%") {
		t.Errorf("the percentage reached is still worth showing\n%s", v)
	}
}

// Resuming returns to RUNNING and drops the reason.
func TestResumeClearsThePausedState(t *testing.T) {
	m := tui.New("rebuild_index dbo.T.IX", nil)
	m, _ = send(m, tui.PausedMsg{Paused: true, Reason: "transaction log over cap"})
	m, _ = send(m, tui.PausedMsg{Paused: false})
	if v := m.View(); !strings.Contains(v, "[RUNNING]") || strings.Contains(v, "transaction log over cap") {
		t.Errorf("resume should clear the pause and its reason\n%s", v)
	}
}

// A pause during a requested drain must not erase the drain: the drain is a decision the
// operator made and it is still pending, while the pause is the reaction loop narrating the
// current operation. Same precedence the block substitution already obeys.
func TestDrainOutranksPaused(t *testing.T) {
	m := tui.New("rebuild_index dbo.T.IX", nil)
	m, _ = send(m, tui.StatusMsg{Status: tui.StatusDraining})
	m, _ = send(m, tui.PausedMsg{Paused: true, Reason: "transaction log over cap"})
	if v := m.View(); !strings.Contains(v, "[DRAINING]") {
		t.Errorf("draining should outrank the pause\n%s", v)
	}
}

// Text outside the bordered panels (the alerts above the dashboard, the notice line below
// it) sat flush against the terminal's left edge while every panel's text is inset by its
// border and padding. It now carries a one-column margin.
func TestUnboxedTextIsIndented(t *testing.T) {
	m := tui.New("rebuild_index dbo.T.IX", nil)
	m, _ = send(m, tui.AlertMsg{Title: "manifest failed: 010_rebuild.yaml", Lines: []string{"permission denied"}})
	v := m.View()
	for _, line := range strings.Split(v, "\n") {
		plain := line
		if strings.Contains(plain, "manifest failed") && !strings.HasPrefix(plain, " ") {
			t.Errorf("alert line not indented: %q", plain)
		}
	}
}

// A chunk can run for minutes, and the shrink block only changed between chunks. The
// server's own movement counter says whether pages are moving right now.
func TestShrinkBlockShowsTheMovementRate(t *testing.T) {
	m := tui.New("shrink", nil)
	m, _ = send(m, tea.WindowSizeMsg{Width: 200, Height: 40})
	m, _ = send(m, tui.ShrinkMsg{File: "Data", Type: "data", CurrentMB: 2000, FinalMB: 1000, StartMB: 3000})
	if strings.Contains(m.View(), "moving") {
		t.Fatal("no rate received yet: nothing to show")
	}
	m, _ = send(m, tui.MovementMsg{BytesPerSec: 85 * 1024 * 1024})
	if v := m.View(); !strings.Contains(v, "moving 85 MB/s") {
		t.Errorf("shrink block missing the movement rate:\n%s", v)
	}
}
