# Changelog

Notable changes to SqlGoPace. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the project uses
[semantic versioning](https://semver.org/spec/v2.0.0.html) with the caveat that
it is pre-1.0: the minor version moves for features and for behaviour changes
alike.

This file starts at 0.16.0. Earlier work is recorded in the git history, which is
the honest record of it; reconstructing per-release entries after the fact would
mean inventing boundaries the repository never had, since no release was tagged.

The version a run used, and the config file it loaded, are written into its `.log`
sidecar since 0.47.0; earlier versions of this paragraph said so before it was true. The
SQLite history does not record either yet.

## [0.51.0] - 2026-12-31

SqlGoPace no longer kills a session on its number alone. SQL Server reuses session ids, so a
`KILL` decided a moment earlier could reach a connection that had nothing to do with the run.
This matters if you arm `kill_blockers` or `kill_amplifying_maintenance`, or kill sessions from
the `--tui` console. No configuration change.

### Fixed

- The automatic kills (`kill_blocking_sessions`, `kill_amplifying_maintenance`) and the console's
  `x` re-read the session's `login_time` just before the `KILL`, and kill nothing if the id now
  belongs to another session. They used to send the `KILL` on the bare SPID, which could roll back
  an unrelated transaction.
- The console's `x` confirmation keeps the session it was opened on. It used to read the list again
  at `y`, so a refresh in between could kill a session the operator had not selected.

## [0.50.0] - 2026-11-02

The SQL Server driver moves to go-mssqldb 1.11.2, which renders server errors differently.
SqlGoPace now writes them in one fixed form, so a failed statement reads the same in the
console, the `.log` and the webhook whatever the driver prints.

### Changed

- `github.com/microsoft/go-mssqldb` moves from v1.10.0 to v1.11.2. Its error text now lists
  every error of the batch, one per line, where 1.10 printed only the last message.
- A failed statement's error reads `mssql: Msg 1505, Level 16, State 1: <text>`, one entry
  per server error of the batch, joined by `; `. It used to read
  `mssql: <text> (Msg 1505, Level 16, State 1)` with only the last error. A script or alert
  that matches on the old wording needs updating; the numbers themselves are unchanged.
- The `error:` lines of the `.log` stay on one line: a multi-line error from any other path
  has its line breaks replaced by `; `.

## [0.49.1] - 2026-11-02

A dependency update with no change in behavior. `govulncheck -mode binary` on the 0.49.0
release binary flagged 19 known vulnerabilities in `golang.org/x/crypto` v0.50.0 and
`golang.org/x/text` v0.36.0, both pulled in by `go-mssqldb`; a source scan found none of them
reachable from SqlGoPace's code.

### Changed

- `golang.org/x/crypto` moves to v0.58.0, `golang.org/x/text` to v0.43.0, and
  `golang.org/x/sys` to v0.49.0, which the first requires. The rebuilt binary has no
  module vulnerability left in `govulncheck`; the one remaining source-mode entry,
  `x/crypto/openpgp` (GO-2026-5932, no fix), is a package SqlGoPace does not import.

## [0.49.0] - 2026-11-02

A stalled shrink is more patient and says why it stopped. The give-up defaults move from 3
attempts and 5 minutes to 15 attempts and 30 minutes: an operator whose `config.yaml` sets
`max_no_progress: 3` or `self_wait_timeout_minutes: 5` keeps the short behavior and should
revisit both, and a `max_no_progress` of 2 or less now fails to load because
`no_progress_before_flush` is 2.

### Changed

- `shrink.max_no_progress` defaults to 15 (was 3) and `shrink.self_wait_timeout_minutes` to 30
  (was 5). At the default backoff (30 s doubling to 300 s) the time bound trips first, at the
  10th stall after 32 minutes 30 seconds of waiting. Both YAML copies carry the new comment.
- While the step is above `min_step_mb`, a shrink chunk the supervisor stopped under pressure
  halves the step and retries after the pressure clears and one `no_progress_backoff_seconds`
  pause (not doubled, not counted in the no-progress budget), so the session it yielded to can
  finish. At the floor it counts as a stall. A chunk that returned an error but still shrank
  the file counts as progress.
- A no-gain chunk while a `BACKUP DATABASE` runs on the same database waits for the backup to
  end instead of stalling: no ceiling, polled every `no_progress_backoff_seconds`, stopped by
  a graceful stop with the work preserved, one `pause` and one `resume` reaction. Log backups
  and `shrink_tempdb` are excluded. Measured on SQL Server 2022 CU26: a chunk that meets a
  backup usually ends without error and without gain, and a plain chunk can fail with Msg 3140
  State 5 even after reaching its target, so the backup is identified in
  `sys.dm_exec_requests`, not by the error number.
- The give-up reason of a data shrink names the yields it kept hitting (`yielded 3 times
  (blocking login=...)`), the step floor when reached, and the tail object read at give-up
  (`tail object at give-up: <schema>.<table> index_id=<id>, <n> pages from end`).
- The GitHub release page carries this file's section for the version, followed by how to
  verify a download against the checksums file, instead of a generated list of commits. A
  tag whose section is missing or empty fails before anything is built.

## [0.48.0] - 2026-10-05

A `key_range` batch resumed after a crash changes no row twice, and a resume state that cannot
be read or written is reported. Manifests are checked more strictly: a `data_compression`
value or a column `type` outside the accepted forms now refuses to load, so check yours before
upgrading. The console adds the log backup age, the oldest open transaction and the shrink's
movement rate.

### Fixed

- A `key_range` resume changes no row twice. The range `UPDATE` commits before its watermark
  is saved, so a crash replays the boundary batch, and the statement carried no
  self-limiting clause: measured on SQL Server 2022, a 5-row batch replayed once showed an
  `AFTER UPDATE` trigger 10 rows. Every `key_range` statement now excludes rows already at the
  target. A statement-level trigger still fires on the replay, with an empty `inserted`. A
  watermark saved by 0.47.0 stays valid. The whole-table guard does not credit the clause: a
  `key_range` filter that excludes nothing still fails preflight. "At the target" is equality
  under the column's collation, so under a case-insensitive one `ARCHIVED` counts as
  `archived` and is left as it is, as the `predicate` strategy always did.
- A `.state.json` that cannot be read or written is reported (output and console) instead of
  silently stopping resume bookkeeping.

### Changed

- `data_compression` must be `NONE`, `ROW`, `PAGE`, `COLUMNSTORE` or `COLUMNSTORE_ARCHIVE`, and
  an `add_column`/`alter_column` `type` must be a type name with an optional `(length)`,
  `(max)` or `(precision, scale)`. Migration: a manifest writing a `COLLATE` (or anything else)
  after the type no longer loads, naming `type`.
- New `intent: relocation` for a `rebuild_index` that moves an index off the end of a data
  file. It always runs, like `fragmentation`, and says why.
- The console's space line adds the age of the last log backup and of the oldest open
  transaction; the shrink block adds `moving N MB/s` from the server's movement counter.

### Documentation

- The planner's analysis and the run's dry run no longer claim to take no locks:
  `sp_estimate_data_compression_savings` takes an IS lock, scans under read committed and
  loads a sample into tempdb, and a connected dry run expands `index: ALL` from `sys.indexes`,
  which takes Sch-S and waits behind a schema change.
- The whole-table guard's table states that a filter excluding nothing is only a warning for a
  `predicate` walk once some rows already hold the target (the behavior since 0.29.0), and
  stays a failure for `key_range`.
- `operations.md` names the `key_range` guarantee, and states that `on_failure: continue`
  freezes the resume point at the first failure.

## [0.47.0] - 2026-10-04

### Fixed

- A failed statement's error names its SQL Server number. A fatal error reached the report
  as the driver's fixed `SQL Server had internal error`, the real number and text reachable
  only through `Unwrap`; it now reads `… : Msg 1105, Level 17, State 2: <text>`, and an
  ordinary error gains `(Msg n, Level l, State s)`. 1105, 1205 and 9002 call for different
  reactions and could not be told apart.
- A graceful stop requested while an operation is paused under pressure is honored at the
  next poll, without resuming. It used to wait out the pressure, resume, and only then stop:
  measured fifteen minutes late, one resume cycle wasted. Applies to shrink and batch DML too.
- Manifest-level failure messages number operations from 1, as the report does
  (`[10] rebuild_index` above `operation 9` before).
- The console ETA is the rate measured between two progress readings. `elapsed / percent`
  mixed two clocks on a resumed rebuild (percent cumulative, elapsed restarted at RESUME) and
  read 158 s for a real 12.6 minutes. The ETA now appears one poll later.
- A DBCC error in the `TRUNCATEONLY` pass (data and tempdb) no longer fails the shrink: it is
  narrated and the chunk loop runs, as for a chunk error. A Msg 3140 there lost a production
  run with no chunk tried and no tail walk.
- A shrink give-up walks the tail again instead of re-emitting the walk taken at loop entry
  with `identify_tail_object: true`, and says whether the object changed. The stale reading
  was written as `confirmed_by: tail_position` and fed `plan --confirmed`.
- The console reads `progress: n/a` when the server reports no percentage, instead of 0%.
  A kill (`k` or `x`) re-polls the sessions at once.

### Changed

- A log-pressure reaction names the measurement and the cap it crossed:
  `transaction log over cap: used 52.0 GB, 20% of a 260.0 GB file, over the 50.0 GB cap
  (monitoring.log_max_size_bytes) (reuse_wait=LOG_BACKUP)`. The reuse wait is now read in the
  same query as the log space.
- Each operation in the `.log` records its peak transaction-log use and the reuse wait at
  that moment (`peak log:` line, `peak_log` in the JSON). No extra query.
- The banner prints the absolute `--config` path, and each `.log` records it with the
  sqlgopace version.
- A shrink give-up reason names the bound that tripped and its key (`shrink.max_no_progress`
  or `shrink.self_wait_timeout_minutes`). The defaults are unchanged; `config.yaml` now says
  that the second caps the cumulative wait, so raising the first alone changes little.
- A `maxdop` above 1 on `rebuild_index`, `create_index` or `check_db` outside Enterprise and
  Azure is still emitted, and its decision now says the engine ignores it on this edition.

## [0.46.0] - 2026-09-20

### Changed

- The failing transaction-log preflight now reports sizes at a readable unit and names the
  key that set the cap: `log already uses 217.6 GB, over the 150.0 GB cap
  (monitoring.log_max_size_bytes)` instead of `log already uses 233606274710 bytes (cap
  161061273600)`. The percent branch names `monitoring.log_max_percent` the same way. Two
  12-digit numbers are not compared by eye, and the message named no knob to turn. The
  existing test asserted only the severity, which is how the text drifted.

## [0.45.0] - 2026-09-20

### Fixed

- Every `ALTER INDEX … RESUME` now carries the operation's `WAIT_AT_LOW_PRIORITY` options.
  A bare RESUME is documented as `MAX_DURATION = 0, ABORT_AFTER_WAIT = NONE`, which waits at
  *normal* priority, so from its first pause onward a rebuild stopped yielding to the traffic
  its manifest told it to yield to — and the pressure loop pauses once per transaction-log
  episode (four times in one hour on one production rebuild). It affected all three resume
  paths: the pressure loop, sidecar-recognized ownership, and recovery. Operators who lowered
  `max_block_minutes` to work around it can revisit that value. New `ddl.ResumeSQL` renders
  the clause; `ddl.ResumableControlSQL` remains for PAUSE and ABORT.
- The console says `PAUSED` and why, instead of `RUNNING` with a frozen ETA. A paused
  operation has no row in `sys.dm_exec_requests`, so the progress poll sent nothing and the
  last reading stayed on screen; the reaction that explains the pause reached only the `.log`,
  because in `--tui` mode the engine's narration goes to `io.Discard`. Pauses of 12 to 17
  minutes were indistinguishable from a hung rebuild. Reactions are now forwarded to the
  console (new `run.WithReactionSink`), and the status line shows the pause and its cause.

## [0.44.0] - 2026-09-20

A run no longer refuses to continue its own interrupted work, and says what resumable
rebuilds a database is already holding before it starts.

### Fixed

- A manifest re-armed from scratch resumes the rebuild it left paused, instead of calling
  it foreign. Ownership was known only from the `.state.json` sidecar, so a manifest
  re-queued by hand — the sidecar gone — met its own paused rebuild as an obstacle and was
  told to `abort-resumable`, which discards the work for good. It now also recognizes the
  work by the statement the server kept: SQL Server resumes a paused rebuild when the
  original statement is re-executed (ALTER INDEX, *Online index operations*), so a paused
  rebuild of the same index built from the same statement is the same work. A different
  statement on that index — a manifest since changed from ROW to PAGE — is still refused,
  because resuming it would silently apply the old compression.
- The paused-resumable check is table-scoped, as SQL Server is. It asked
  `sys.index_resumable_operations` about one index, but Msg 10637 is "Cannot perform this
  operation on '<object>' … as **one or more indexes** are currently in resumable index
  rebuild state": a pause on any index of a table blocks a rebuild of every other index on
  it. A sibling's pause was therefore invisible, and the operation started only to be
  refused by the server with an error naming an index the operator had not asked about. The
  refusal now names the index actually holding the table and gives its `RESUME`. A pause
  held by a sibling is never auto-aborted: `abort_blocking_resumable` licenses discarding a
  stale rebuild of the index the operation names, not another index's work.

### Added

- A run reports, before the first manifest, every paused resumable rebuild the database
  holds and whether the queue will continue it — to stdout and to the `--tui` console. A
  paused rebuild keeps both the old and the new structure allocated, is maintained by every
  DML, and blocks its table; nothing surfaced it until something tripped over it. An
  operation targeting that index is reported as covered; anything else is named with the
  `ALTER INDEX … RESUME` that would finish it.

- An unreadable `sys.index_resumable_operations` no longer reads as "nothing is paused". The
  probe's error was discarded, so a transient DMV failure let a fresh `REBUILD` go out on a
  guess and be refused by the server mid-run. The operation now stops before it runs and the
  manifest stays in `02.processing/` for the next run — the same treatment the window check
  gives a clock it cannot read.
- A rebuild recognized by its statement is continued by re-executing that statement, not by
  a bare `ALTER INDEX … RESUME`. Microsoft documents that omitting `WAIT_AT_LOW_PRIORITY` on
  `RESUME` means `MAX_DURATION = 0` with `ABORT_AFTER_WAIT = NONE`: the resumed rebuild would
  have waited at normal priority, against the traffic the manifest told it to yield to.
  Re-executing keeps every option the manifest chose. (The sidecar-recognized path still
  emits a bare `RESUME` — see `docs/specs/TODO.md`.)
- The statement comparison no longer case-folds. Identifiers compare under the database's
  collation, which may be case-sensitive, and string literals are data: folding either could
  make a rebuild of `[T]` and one of `[t]` compare equal. It now ignores layout only —
  whitespace runs and one trailing semicolon. A hand-typed statement spaced differently no
  longer matches, which is the safe direction to fail.

**Migration.** Nothing to change. Three behaviour differences to expect: a re-queued manifest
that previously failed with "a paused resumable operation blocks this rebuild" now continues
that rebuild; an operation whose table is held by another index's paused rebuild now fails
before it runs rather than at the server; and an operation whose paused-rebuild state cannot
be read is left for the next run instead of proceeding. All three are reported in the run log.

Reviewed by two external code reviews and an external harm review before release; what was
found and deliberately left undone is in `docs/specs/TODO.md`.

## [0.43.0] - 2026-09-20

### Fixed

- The console's ETA is measured instead of forwarded. It printed
  `sys.dm_exec_requests.estimated_completion_time`, a column whose own documentation reads
  "Internal only", which is why a rebuild 72% done after 27 minutes announced `ETA: 5s`.
  The estimate now comes from the request's own elapsed time and percentage — the time
  taken to reach *n*% is what the remaining `100-n`% is expected to cost — and is omitted
  entirely when nothing has been measured yet, rather than shown as `ETA: 0s`. It is also
  suppressed during a rollback, where `percent_complete` tracks the undo and not the work.
- The ETA on that line is humanized like every other duration in the console (`6m35s`,
  `1h04m`) instead of a raw second count. The shrink panel already did this; the generic
  progress line did not.

## [0.42.0] - 2026-09-17

Six findings from a second external code review of this branch
(`docs/specs/REVIEW-2026-09-17-codex-branch.md`), each verified against the code before being
acted on. Four change what the tool does to a server it is pointed at.

### Fixed

- A tempdb shrink no longer kills blockers. Both killers were attached to its sampler, so with
  `kill_blocking_sessions` armed a `shrink_tempdb` terminated application sessions that
  `docs/shrink.md` promises, under a heading saying so, are always waited out. The wiring
  arrived in 0.13.0 and the promise was written in 0.16.0 without checking it.
- The fallback `KILL` proves the session is still ours before issuing. It aimed at a session
  number, and a number is the one thing that does not survive: a canceled statement can poison
  the pinned connection, which is re-pinned onto a new session, and SQL Server hands the freed
  number to the next login. `Conn.KillSelf` re-reads the session and compares `login_time`,
  as `stopOrphan` already did. Anything but a match declines, nothing is killed, and the run
  keeps waiting for the statement and says so. The console's `k` key takes the same path.
- A `shrink_tempdb` watches tempdb's transaction log instead of the user database's.
  `sys.dm_db_log_space_usage` and the reuse-wait read both report the connected database, so
  probing them through the primary connection meant reacting to pressure from elsewhere and
  missing the pressure the operation was causing.
- A transaction log measured over cap stays over cap when `log_reuse_wait_desc` cannot be read.
  The sampler discarded both the breach and its attribution, so a log known to be over cap was
  reported healthy because the engine could not say why.
- Releasing the queue lock no longer deletes the lock file. On Unix the unlink reopens the
  flock race the lock exists to close: two runs can end up holding independent locks on the
  same path, and the recovery sweep in one requeues the other's in-flight manifest. The file
  now stays in `02.processing/` — do not delete it.
- A `key_range` watermark is bound to the statement that produced it. Editing `set`, `where`,
  the key column or the batch options between an interruption and a re-run left the watermark
  believed, so the walk resumed behind a position recorded against different SQL and skipped
  every row below it.

**Migration.** Four things to check.

`.sqlgopace.lock` now stays in the processing directory after a run. It is not stale and must
not be deleted: exclusion is an OS lock on the open file, not the file's existence.

The log thresholds in `config.yaml` now apply to tempdb's log while a `shrink_tempdb` runs. If
`log_max_size_bytes` was tuned against a user database, check it is still the number you want.

A `key_range` walk interrupted before this version resumes from the beginning: its watermark
carries no statement hash and unverifiable is not the same as matching. `key_range` requires an
idempotent literal `SET`, so that costs the rows already walked and skips none.

If you relied on `kill_blocking_sessions` clearing blockers out of a tempdb shrink, it no longer
does. That operation waits them out, with `WAIT_AT_LOW_PRIORITY` on 2022+ and a clean give-up
otherwise.

## [0.41.0] - 2026-09-17

The last two open findings of the 2026-09-17 harm review, both of which were waiting on a
decision rather than on work. Each changes when an operation stops.

### Fixed

- A shrink that sets no `max_block_minutes` now yields after two minutes instead of never.
  The key is the only reaction the log shrink and the `TRUNCATEONLY` pass have — there is no
  chunk boundary for `blocking_timeout_minutes` to pause at — and it was absent on every
  manifest `sqlgopace plan` generates, because the shipped `maintenance_profile.yaml` has no
  `shrink` block. An explicit `max_block_minutes: 0` still means no cap, and `--explain`
  names which of the two you have. Index DDL and batch DML are unchanged.
- An operation whose monitoring stops answering is now stopped rather than left running
  unobserved. The blocking and log polls each get their own goroutine (they shared one, so a
  hung poll stopped the other channel too), and a channel that produces no reading for two
  minutes — or for twice its own poll interval, whichever is longer — cancels the statement
  with `monitoring stopped answering` in the run report. A resumable keeps its work, a shrink
  keeps the space it released, and the run does not retry. Reported by an external reader as
  F02, and half of the review's own finding 2.

**Migration.** Two things to check.

If you run a shrink that is expected to block for more than two minutes and you want it to,
say so with `options.max_block_minutes` — leaving the key out no longer means "no cap". A
planned manifest inherits the new default, so the first sign is a shrink reporting
`max_block_minutes (2) reached` where earlier versions ran on.

An operation can now end with `monitoring stopped answering; operation stopped rather than
run unwatched`. That is not a SqlGoPace failure to retry past: the instance stopped answering
`sys.dm_exec_requests`, most often because its worker threads were exhausted, and the
operation that was running is a candidate for having caused it. Look at the server first.

## [0.40.0] - 2026-09-17

Five fixes from the 2026-09-17 harm review (`docs/specs/REVIEW-2026-09-17-harm.md`), two of
them found by an external reader and verified against the code. Nothing here changes what the
engine does to a database; three change what it ships, writes, or says.

### Fixed

- The scaffolded `config.yaml` no longer carries `trustServerCertificate=true`. Encryption
  without certificate validation means the client encrypts to whatever answers, so anyone on the
  path can read the SQL login and its password out of the login packet. Found independently by
  two reviewers.
- A planned manifest is written as `.<name>.staged` and renamed into place. Written directly, it
  could be claimed by a concurrent run mid-write, and a truncation landing on an operation
  boundary is still valid YAML — the run would execute a prefix of the plan and report success.
- A monitoring poll that fails now says so, once per outage, through the same sink as every other
  reaction (`warn` on the first failure, `info` on recovery with the count of lost polls). It was
  dropped by an `if err == nil` with no else, leaving the reaction hierarchy running on the last
  state it had read, under a statement that kept going.
- The run report `.log` is written `0600`, like the capture sidecars beside it. `docs/running.md`
  now lists what each run artifact holds — the capture sidecars carry verbatim SQL from other
  people's sessions, the `.log` carries names and counts.
- `docs/manifests.md` claimed `max_block_minutes` cannot cover a log shrink or a `TRUNCATEONLY`
  pass, which stopped being true in 0.30.0 and contradicted the page it cited. Both pages now
  also say what that coverage is worth: those two statements react to that key and to nothing
  else, so an operation that does not set it has no yield at all.

**Migration.** Three things to check.

An instance whose certificate is not in the client's trust store will now refuse to connect
instead of connecting blind: add `trustServerCertificate=true` back to your own `config.yaml`
knowingly, or put the certificate in the store. A `config.yaml` scaffolded before 0.40.0 is
unchanged on disk and still trusts anything.

If anything reads a run's `.log` as a different local user, it will stop being able to on Unix.

If you rely on `max_block_minutes` to bound a shrink, set it on the operation: the shipped
`maintenance_profile.yaml` has no `shrink:` block, so the manifests `sqlgopace plan` generates
carry no cap and their log-shrink and `TRUNCATEONLY` phases have no yield.

## [0.39.0] - 2026-09-17

### Added

- The `--tui` header carries a fourth line: how busy the whole machine is, how many tasks are
  waiting for a CPU, and how many requests are running —
  `cpu 45% (sql 32, other 13)   runnable 24/16   18 active requests`. It is ambiance only: no
  reaction reads it, and no threshold in it changes what the engine does.
- The console narrates `CPU pressure: N tasks runnable across M schedulers` once per episode,
  when runnable tasks reach one per online scheduler, and styles the `runnable` segment as an
  alert while it stays there. It re-arms below 0.5 per scheduler, the same hysteresis shape as
  the transaction-log alarm. Both thresholds are constants, not config keys: they change nothing
  the engine does, they only say why everything on the server is slow.

### Notes

- The CPU figures come from the scheduler-monitor ring buffer, which emits one record a minute,
  and the console asks for that record at most once a minute: `sys.dm_os_ring_buffers` has no
  index, so the server materializes every ring buffer it holds to answer. Read them as a minute
  or so old — the console can only ask on a poll, so a `progress_poll_seconds` that does not
  divide 60 stretches the gap (45 s polls re-read it every 90 s). The runnable and request counts
  are live and cost a scan of `sys.dm_os_schedulers` (tens of rows) per poll.
- The request count includes SqlGoPace's own sessions — the monitoring read always, the operation
  while it runs — so a quiet server reads 1 or 2, not 0.
- No new grant: `sys.dm_os_ring_buffers` and `sys.dm_os_schedulers` are covered by the
  `VIEW SERVER STATE` every run already needs (on SQL Server 2022 and later that permission
  implies `VIEW SERVER PERFORMANCE STATE`). Where the ring buffer is unreadable — Azure SQL
  Database Basic/S0/S1 and elastic pools — the line drops the `cpu` segment and keeps the rest
  rather than reporting a percentage nobody measured.

## [0.38.0] - 2026-09-16

### Changed

- The console shows a session this run is blocking on the poll that sees it, instead of hiding
  it until it had blocked continuously for `blocking_timeout_minutes`. With the shipped
  defaults a blocker was invisible for 60 to 90 seconds, and the timer reset per session id, so
  every kill bought another minute of blindness on the next link of the chain. No reaction
  timer changes: the debounce had exactly one consumer, the console feed, and the engine
  samples separately. See `docs/specs/BLOCKER-VISIBILITY.md`.
- The console's blocked-sessions panel now refreshes on `blocking_poll_seconds` (10 s) rather
  than `progress_poll_seconds` (30 s), which had been driving it. Progress, session waits and
  data/log space stay on `progress_poll_seconds`.
- The blocker roster's episode counts and per-login counts are sampled at that same faster
  cadence, so the same server behaviour reports more episodes than it did before 0.38.0. They
  are not comparable with earlier runs — read them as a shape, not as a measurement, before
  arming a kill rule from them.

**Migration.** No key changes value, but one changes meaning. If you raised
`blocking_timeout_minutes` to keep the console from listing short-lived blockers, it was not
the console you were configuring: that key delayed the display *and* the reaction, and only the
reaction was intended. It now governs the reaction alone — revisit the value you chose, because
its real cost was a minute of blindness after each kill.

## [0.37.0] - 2026-09-16

### Added

- The console's operations panel is titled with the manifest it is running. On a queue of
  several manifests the `op i/N` counter restarts at 1 for each one, so it said where the run
  was inside a manifest and never which manifest that was.

## [0.36.0] - 2026-09-16

### Added

- The console's operations panel shows each finished operation's total run time in parentheses
  on its row, for every terminal outcome. The live `elapsed` counter follows the running
  operation and is reset when the next one starts, so on a manifest with several operations the
  timing of the one that just ended was gone the moment the next began.

## [0.35.0] - 2026-09-16

### Added

- Every `rebuild_index`, `rebuild_heap` and `reorganize_index` reports the used size of each
  structure it rewrites, before and after, in the `.log` and on the console's operation row. A
  heap rebuild gets one line per structure plus a total; the manifest ends with its own total, and
  `runs.size_before_kb` / `runs.size_after_kb` in the history make a campaign one `SUM`. The figure
  is a net change between two reads: an `ONLINE` rebuild measured under a live workload includes
  that workload's writes. A structure measured on only one side is left out of the total, which
  then reads `total (2 of 3 measured)` rather than silently understating the change.
- A manifest holding a `rebuild_heap` says before it runs what the statement really covers — how
  many nonclustered indexes it rebuilds with the heap, and how much that is — in the `.log`, on
  stdout, on the row in the console, and in a connected `--dry-run`. `--tui` shows the set in its
  own block above the dashboard, replaced at each manifest and capped at five lines, so it cannot
  push a failure alert off the screen. When the structures cannot be read at all, the tool says the
  scope is unknown rather than staying silent, which would have read as "nothing else to rewrite".
- A run says `preflight: checking N operation(s)` before it starts. Preflight reads metadata for
  every operation, before the monitoring loop exists, so on a manifest expanded to hundreds of
  operations it was a pause with nothing on screen. The same expanded list is now read once rather
  than twice: the preflight report carries its structure reads on to the manifest-start scope
  check, which no longer repeats them seconds later.

### Fixed

- The preflight data-free-space check sized a heap rebuild from the heap alone. `ALTER TABLE …
  REBUILD` rewrites every nonclustered index of the table in the same statement, so a 5 GB heap
  carrying 20 GB of indexes was checked against 5 GB. It now counts the whole rewrite, as
  `MAINTENANCE.md` §9 had required since the planner shipped. A size it cannot read warns instead
  of passing quietly, so a check configured as required is never reported as satisfied unchecked.
- A `rebuild_heap` on a table holding a **disabled** nonclustered index now fails preflight. The
  rebuild re-enables that index and rebuilds it without its compression (measured; see
  `docs/specs/OBJECT-SIZES-ANALYSIS.md`), silently undoing a deliberate decision. Migration: set
  `allow_reenable_disabled_indexes: true` on the operation to accept it, or drop the index. The
  check fails closed: a login that cannot read index metadata sees zero rows rather than an error,
  so an unreadable state is refused with both remedies named — grant `VIEW DEFINITION`, or set the
  key. The maintenance planner never emits such a rebuild, and its analysis trail says why it
  skipped the heap.
- The maintenance planner weighed a heap by its **first partition** and ignored its nonclustered
  indexes. `heap.min_size_mb` now compares the heap alone, summed over partitions; `heap.max_size_mb`
  compares heap plus indexes, which is what the statement rewrites. Migration: revisit
  `heap.max_size_mb` in `maintenance_profile.yaml` if heaps you expect disappear from the plan — the
  skip line names both figures. `maintenance_analysis.size_mb` keeps its meaning (the heap alone)
  but, for a partitioned heap, now holds the sum rather than partition 1.
- The console kept one notice line that thirteen senders overwrote, so the rollback-on-cancel notice
  added in 0.34.0 was erased by the first blocker kill. Each operation's note now lives on its own
  row for the whole run, and is replaced by the size result when the operation finishes.

## [0.34.0] - 2026-09-15

### Added

- The `--tui` header has a third line under the database and recovery model: data file size
  and percent free, then log size, percent free and `log_reuse_wait_desc`. At 90 % log used the
  console raises an alert and the manifest `.log` records a warning; neither repeats until the
  log drops back under 85 %. The console keeps only the latest log alert, so it never pushes a
  manifest-failure alert off the screen.
- Operations a cancel rolls back entirely are named before they run: a non-resumable
  `rebuild_index`, `rebuild_heap`, `create_index`, `alter_column` or `add_constraint`.
  `--dry-run` prints the cause on each one, the run counts them at manifest start (in the `.log`
  and on the console), and the report says how many were canceled under pressure and how many
  the retry saved, pointing at the recovery manifest when some failed. The retry is unchanged;
  `docs/configuration.md` says when `max_retry_attempts: 0` is the better setting.

### Fixed

- A monitored statement read the transaction log only on its first `log_poll_seconds` tick
  (60 s by default). A retry issued right after a log-pressure cancel could write into an
  over-cap log for that whole interval. The log is now sampled as the statement starts. Found
  by the harm review in [docs/specs/REVIEW-2026-09-15-harm.md](docs/specs/REVIEW-2026-09-15-harm.md),
  finding H1.

## [0.33.0] - 2026-09-03

### Fixed

- A canceled operation no longer takes the rest of the manifest with it. Aborting a
  statement — how the cancel reaction and a resumable pause both stop the DDL — sends an
  attention, and an attention the driver cannot complete leaves the pinned execution
  connection poisoned. Nothing re-established it, so every later operation died on it in
  milliseconds: `execute ddl: driver: bad connection`, then `execute ddl: sql: connection
  is already closed`. Observed on a 827-operation compression manifest where one rebuild
  was canceled for blocking a loader and the twelve operations behind it failed in 2-30 ms
  each. The connection is now checked before the next statement and re-pinned when it is
  unusable, hardened and re-stamped with the run marker before anything executes on it.
- Re-pinning no longer starts the next operation beside an abandoned one. The driver gives
  up on a connection when SQL Server does not confirm the attention within ~10 s
  (go-mssqldb `cancelDrainTimeout`, twice) — well inside `kill_grace_seconds`, so the
  runner's fallback `KILL` never fires and the request can still be running server-side.
  A repair now identifies that session by `login_time`, `KILL`s it (best effort; a login
  without `ALTER ANY CONNECTION` just waits), and waits up to two minutes for it to stop.
  If it will not stop, the operation fails naming the session rather than issuing DDL
  against a second one. A session id that has been reassigned is never killed. Found by the
  harm review in [docs/specs/REVIEW-2026-09-03-harm.md](docs/specs/REVIEW-2026-09-03-harm.md),
  finding 1.
- The console's `k` key (kill our own DDL) read the session id captured when the run
  started. After a re-pin that id names a different session, and SQL Server reuses session
  ids, so the kill could have terminated somebody else's work. It reads the live id now.
  The blocking monitor did the same and would have reported no blocking at all.
- The `--tui` header follows the execution session instead of naming the one the run
  started with. It was sent once, so after a re-pin the operator read one session id on
  screen and `k` ended another — and the id on screen might by then belong to an unrelated
  connection they were about to check in SSMS. Same review, finding 3.

- A manifest another run claimed first is no longer counted as a failure. The queue lock is
  per processing directory, so two runs can share one `01.to_run`; the claim is an atomic
  rename, so the manifest still runs exactly once, but the loser recorded `failed` and the
  process exited non-zero — an alert for work the other run was doing correctly. It is now
  reported as `skipped`, with a `skipped` column in the run summary, and only when the source
  manifest is really gone (a rename that fails because the *destination* is missing is still
  a failure). `docs/running.md` claimed two runs on different processing directories "never
  interfere"; it now says what the lock actually guarantees, which is that they never sweep
  each other. Same review, finding 2.

- Re-pinning the execution connection now uses `monitoring.reconnect_timeout_minutes`
  instead of a hardcoded 30 seconds. The key already existed and is documented as how long
  to wait for the server to come back, but only the resumable probe read it, so a failover
  longer than 30 s failed the repair and charged each failed attempt to a different
  operation. Same review, finding 4.
  **Migration:** the default budget for a repair moves from 30 s to two minutes (the key's
  default). An operator who wants the old behaviour sets `reconnect_timeout_minutes: 1` —
  but note the key also governs how an interruption is classified, so it is not free to
  lower. The bounded wait for an *abandoned* session to stop is deliberately **not** this
  key: it asks whether our own statement has finished rolling back, not whether the server
  is reachable, and stays a fixed two minutes.

### Changed

- The execution session id is no longer fixed for the life of a run. It is written into
  the `.state.json` sidecar when a manifest starts and is not rewritten after a re-pin, so
  a crash in that window leaves an orphan recovery cannot adopt and requeues the manifest
  instead — conservative, and the same outcome as any unmatched orphan. Nothing to change
  in a config or a manifest.
- A re-pin is reported in the `.log` as `warn: execution connection re-pinned: SPID a -> b`
  for a DDL operation, so a session id in a report can be matched to the right session.

## [0.32.0] - 2026-09-02

### Changed

- Arming a kill rule from the console's blocker roster (`b`, then enter/space) now asks
  for confirmation. It fired on one keystroke, while `x` (kills one named session) has
  confirmed since 0.24.0 and `k` (kills our own DDL) since 0.28.0 — and arming is the more
  destructive of the three: it terminates every session that later blocks the run and
  matches the group's `app_name`, `login_name` or `host_name`, until the run ends.
  Disarming stays ungated; it can only reduce what the run terminates.
  `docs/running.md` said `k` was the most destructive key in the console. It was not.

### Added

- `internal/tui/harm_audit_test.go`: a ledger of every operator action with its harm rank
  and the gate the key handler actually imposes, and a pairwise check that no action is
  reachable with a weaker gesture than a less harmful one. The gate is measured by driving
  `Model.Update`, and every `ActionKind` in `model.go` must be ranked, so neither a removed
  confirmation nor a new unranked action can pass. It found the arming defect above on its
  first run.

  This is the class the project had already paid for four times, one instance per release,
  each looking like a one-off: 0.23.0, 0.24.0 and two in 0.28.0. The asymmetry is invisible
  in a diff — each handler is correct on its own terms — and invisible to TDD, which asserts
  that a key does what it was meant to do. `TestRosterArmThenDisarm` had pinned the ungated
  behaviour green since the roster shipped.

## [0.31.0] - 2026-09-02

### Changed

- Five config keys now default to what the shipped `config.yaml` advertises. Each was
  documented only by that file, so deleting the key silently turned the feature off:
  `monitoring.max_retry_attempts` (was 0, now 1), `preflight.require_data_free_space`
  (was off, now on), `history.enabled` (was off, now on), `history.destination` (was
  empty, now `sqlite://./sqlgopace_history.db`), and `notifications.on_events` (was
  empty — a configured webhook fired nothing — now `[cancel, fail, pause, abort,
  run_failure]`). The three whose zero value is a setting became tri-state, so an
  explicit `0`, `false` or `on_events: []` is still honoured; only an absent key takes
  the default.

  Migration: a `config.yaml` that omits any of these five now behaves as the file's own
  comments describe. If you relied on the old silence — no history file, no free-space
  guard, no retry, no notifications — state the old value explicitly.

### Added

- `internal/config/audit_test.go`: two reflection-based audits of the config surface.
  `TestNoInertConfigKey` fails on a key nothing outside `internal/config` reads, directly
  or through an accessor, which is how `checkpoint_between_operations` once shipped
  parsed, documented and dead. `TestShippedConfigStatesTheRealDefaults` compares the
  shipped `config.yaml` against a minimal one, so a key the file presents as documentation
  cannot quietly mean something else when an operator deletes it. Both walk the `Config`
  type rather than a diff, because both defect classes survived TDD and diff-scoped review.

## [0.30.0] - 2026-09-02

Six backlog items from `docs/specs/TODO.md`, taken together because each was
deferred with the same reason: known, small, and not yet worth its own session.

### Added

- `.github/dependabot.yml`, weekly, for the GitHub Actions ecosystem. A pinned SHA that
  nobody moves is a pin to a version whose vulnerabilities are published.

### Changed

- `max_block_minutes` now applies to the two shrink statements that run outside the chunk
  loop: `shrink_log` and the `TRUNCATEONLY` pass of a data shrink. `resolveShrink` has
  resolved the cap since 0.18.0, but `runWatchedStatement` drained its samples without a
  supervisor, so the value was read from the manifest and never used — a log shrink held its
  lock for as long as the server took. A capped `TRUNCATEONLY` hands over to the page-moving
  loop, which applies the cap per chunk; a capped log shrink ends the operation cleanly and a
  re-run continues from the smaller size.
- An unquoted `true` / `false` in a manifest scalar generates `1` / `0`, the values a `BIT`
  is compared to, instead of a bare `true` that SQL Server cannot parse.
- The four `key_range` preconditions (a clustered key, single-column, integer, unique) are
  checked in preflight, so a table the walk cannot bound is a rejected plan rather than a
  failed run in `04.failed/`. The driver reaches the same verdict from the read it performs
  anyway, so a clustered index that changes between the two is still caught.
- `sqlgopace init` writes `.env.example` mode `0600`. `getting-started.md` says to
  `cp .env.example .env` and fill in `DB_PASSWORD`, and `cp` carries the source mode, so a
  0644 template handed the operator a world-readable credentials file. Migration: if you
  already have a `.env`, run `chmod 600 .env` — no existing file is changed. Windows ignores
  file modes apart from the read-only bit.
- The GitHub Actions are pinned to commit SHAs (`actions/checkout` v7.0.1,
  `actions/setup-go` v7.0.0, `golangci/golangci-lint-action` v9.3.0). A mutable tag runs
  whatever it points at on the day the workflow runs.

### Removed

- The `data_compression` entry in `ddl_compatibility.yaml`, for `rebuild_index`,
  `create_index` and `rebuild_heap`. It gated nothing — `data_compression` is a manifest
  field written into the `WITH` clause by `generate.go`, and `Resolve` never read the
  matrix — and the fact it stated was wrong: SQL Server 2016 SP1 brought data compression to
  Standard, Web and Express, which `editions: [enterprise, azure]` denied. No behaviour
  changes; `docs/llm-operator-guide.md`'s option table said the same thing and no longer
  does. Restoring a real gate means wiring the field through `Resolve` and expressing
  "2016 SP1", which `min_major` cannot say.

### Fixed

- `internal/preflight/preflight_test.go` is gofmt-clean, so CI's `Format` step passes again.
  It was the only unformatted file in the tree and had been failing that job.
- Number spellings YAML accepts and T-SQL does not are refused when the manifest is parsed,
  naming the value: `1_000`, `0x1F`, `0o17`, `.inf`, `.nan`. A leading zero (`017`) is
  refused for a different reason — both languages accept it and disagree about the value,
  octal 15 against decimal 17. Migration: a manifest using one of these stops loading, and
  the error names the key; write plain decimal, or quote the value to send a string.

## [0.29.1] - 2026-09-01

Findings from an XHIGH review of the four 0.26.0–0.29.0 commits. The first is a
regression 0.29.0 introduced.

### Fixed

- The whole-table guard no longer passes a whole-table rewrite once a previous run has
  touched rows. 0.29.0 made it probe the effective predicate (filter **and** the
  idempotence clause) to stop it failing a safe `batch_update`; because the verdict turns
  on zero-versus-non-zero spared rows, that made it a function of table state — the same
  manifest failed on an untouched table and passed once 1000 rows already held the target
  value. `where_raw: "1=1"` excludes nothing however the data looks. The filter now decides
  the verdict, and the idempotence clause downgrades a `Fail` to a `Warn` that names it,
  instead of clearing it. The second probe is only issued when the filter spares nothing.
- The `checkpoint_between_operations` startup warning is emitted per target database, not
  once from the startup connection. The checkpoint itself was already gated per database,
  so a connection to a SIMPLE utility database silently vouched for FULL production targets.
- A `CHECKPOINT` is no longer issued after a *skipped* operation. `runStep` carries on from
  three places — the resume cursor, an `intent: compression` skip, and a completed
  operation — and only the last wrote any log. A resumed 200-operation manifest opened with
  ~190 round trips before doing any work.
- The `--tui` confirmation prompts are rendered even with the help footer hidden (`?`). The
  footer was drawn only when help was on, so an operator who had toggled it off entered a
  modal kill confirmation they could not see, and their next keystroke answered a question
  never asked.
- A `KILL` issued from the console reports a failure instead of discarding it. With `k` now
  costing a deliberate confirmation, a kill the server refuses (no `ALTER ANY CONNECTION`)
  must not look like it worked.

### Changed

- `docs/specs/TODO.md` corrects a claim this session put there: the deferral of the
  remaining `0644` writes said the run report holds no third-party data beyond the capture
  sidecars. It does — `internal/run/victim.go` writes a blocked session's login and host
  into a reaction line stored in the `.log`. The deferral stands, on the honest ground that
  the `.log` is meant to be read; the reasoning no longer misstates the exposure. Also
  noted there and in 0.29.0: file modes are ignored on Windows apart from the read-only bit.

## [0.29.0] - 2026-09-01

### Added

- `monitoring.checkpoint_between_operations` now does what it has always claimed. The field
  was parsed, documented in four places, and read by nothing — its struct declaration was its
  only appearance in the tree — so an operator under SIMPLE recovery who set it believed the
  log was being released between the operations of a long manifest. The engine now issues a
  `CHECKPOINT` after each operation that has another behind it. It is applied only under
  SIMPLE recovery, where a `CHECKPOINT` frees log space; under FULL or BULK_LOGGED the run
  warns at startup that the key will do nothing rather than ignoring it silently. A failed
  `CHECKPOINT` is reported and does not fail the manifest.

### Fixed

- Closing the `--tui` console no longer leaves the run invisible. `q` (and Ctrl+C, which
  bubbletea reads as a key, not a signal) tore down the alternate screen and left the process
  blocked on a DDL that was still executing, with engine output going to `io.Discard`: the
  operator got a blank prompt and no indication anything was running. It now says the run
  continues, and the interrupt messages — suppressed for the whole run under `--tui` to keep
  them off the console — are suppressed only while the console is actually on screen, which
  is when they were needed most.
- `kill_amplifying_maintenance.commands` rejects an entry shorter than four characters. The
  list is prefix-matched, and the empty-entry trap was already closed for that reason, but a
  typo does the same damage: `commands: ["S"]` matches `SELECT`, turning a narrowly-scoped
  maintenance killer into "kill any session we block". The shortest verb in the built-in list
  is `DBCC`.
- The whole-table guard no longer fails an idempotent `batch_update`. It counted rows spared
  by the operator's filter alone, so `where_raw: "1=1"` with `set: {Archived: 1}` — which
  only touches rows not already at the target — was reported as a whole-table rewrite. The
  remedy that failure names is `confirm_full_table: true`, which disables the guard, so a
  false positive taught operators to disarm a real protection. The probe now uses the
  predicate the operation actually runs, except under `key_range`, whose statement carries no
  self-limiting clause.
- Blocked-session, contended-tail and amplifier capture sidecars are written `0600` instead of
  `0644`. They name other people's sessions — login, host, application, and the text of the
  statement they were running — which on a shared administrative host was readable by every
  local user. This affects POSIX deployments: Windows ignores the mode apart from the
  read-only bit. The run report (`.log`) still carries the same class of data at `0644` and
  is deliberately left readable; see `docs/specs/TODO.md`.
- The `go` directive moves to 1.26.6, clearing four reachable standard-library
  vulnerabilities that `govulncheck` reported against 1.26.5 (GO-2026-6090, GO-2026-5972,
  GO-2026-5026, and one in `net/url`). **Migration:** building from source now needs Go
  1.26.6; released binaries were already built on the latest 1.26.x.
- `release.yml` binds the release tag through `env:` instead of interpolating
  `${{ github.event.inputs.tag }}` into a shell script, where the runner expands it before
  bash parses the line.

### Changed

- `kill_blockers.enabled` is documented as what it is: the arm for the **automatic** killer,
  not a lock on the `KILL` statement. The shipped config called it a "master arm" and said
  "kills only happen when true", which was never true of the console — the `--tui` `x` key
  has always killed by hand. The confirmation now says when the automatic killer is disarmed,
  so a manual kill reads as the manual override it is. To stop the tool killing at all on an
  instance, revoke `ALTER ANY CONNECTION` from its login.
- The operator-facing pages now carry the `max_block_minutes` exception. The cap does not
  apply to a log shrink or a `TRUNCATEONLY` pass, which run as one unchunked statement with
  no supervisor to enforce it. That was stated only in `CLAUDE.md`, `CHANGELOG.md` and
  `docs/specs/TODO.md`; `docs/blocking-and-kills.md` and `docs/manifests.md` promised the cap
  without qualification.
- `SECURITY.md` counts five verbatim-interpolated fields, not four: `add_column`'s `default`
  reaches the DDL through the same literal renderer as a `where` value.

## [0.28.0] - 2026-09-01

### Fixed

- The TUI's `k` key asks before killing the running DDL. It fired on one keystroke, with no
  prompt and no undo, while the neighbouring `x` — which only costs a foreign session its
  transaction — was given a confirmation in 0.24.0. `k` terminates the operation this run is
  executing: on Standard or Express, where `RESUMABLE` is unavailable, that discards every
  hour an index rebuild has done and starts a rollback holding the same locks, which cannot
  be stopped. The prompt states the cost rather than asking blind — the operation, its
  elapsed time and percent complete, whether the edition permits a resumable (in which case a
  kill pauses it instead), and whether ADR makes the rollback cheap. Only `y` confirms.

### Changed

- `docs/running.md` no longer documents a `p` ("pause the operation") key. There is no such
  key and there never was one in the tree: the console has `i`, `x`, `b`, `k`, `d`, `enter`,
  `?`, `q` and the arrows.

## [0.27.0] - 2026-09-01

### Fixed

- An unquoted date in a manifest is now generated as a date literal instead of arithmetic.
  YAML resolves `2020-01-01` to `!!timestamp`, not `!!str`, so it took the unquoted branch of
  `renderLiteral` and reached the server as `[CreatedAt] > 2020-01-01` — 2020 minus 1 minus 1,
  an integer a legacy `datetime` column accepts as a day offset from the base date. Valid
  T-SQL against the wrong value, and with `>` it matched every row of a table whose author had
  written a date filter; a `batch_delete` so written deleted the table with no error to find
  afterwards. `Literal.UnmarshalYAML` now treats `!!timestamp` as a string, so quoted and
  unquoted dates generate identical SQL. Affects `where` values, `set` targets and
  `add_column` defaults. Rejecting the unquoted form was considered and dropped: `'2020-01-01'`
  produces the same SQL, so it would only have cost the author two quotes.
  **Migration:** none — the generated SQL changes only where it was wrong. Note that neither
  spelling is immune to `SET DATEFORMAT` on a `datetime` column; `docs/operations.md` now says
  which forms are.

## [0.26.0] - 2026-09-01

### Fixed

- `batch.strategy: key_range` now requires the clustered key to be **unique**, and refuses the
  table otherwise. A batch covers the key range `(watermark, next]`, where `next` is the
  batch-size-th smallest matching key, and the generated `UPDATE` carries no `TOP`: the range
  holds `batch_rows` rows only when one key means one row. The clustered-key read selected
  `sys.indexes.index_id = 1` without reading `is_unique`, and SQL Server does not require a
  clustered index to be unique — so on `CREATE CLUSTERED INDEX IX ON T(EventId)` one batch
  could update every row sharing an `EventId`, in a single transaction. That escalates to a
  table X lock at 5,000 locks and is what batching exists to prevent; `escalation_cap_rows` did
  not constrain it, because it sizes the boundary scan, not the UPDATE. `docs/specs/BATCH-DML.md`
  specified the uniqueness requirement from the start; nothing enforced it.
  **Migration:** a `key_range` manifest against a table whose clustered index is not unique now
  fails preflight-style at the driver with a message naming the key. Switch it to
  `strategy: predicate`, which is bounded by `UPDATE TOP (n)`.
- `batch.key` no longer bypasses the composite-key guard. The guard lived only in the branch
  that *inferred* the key, so naming `batch.key` skipped it — and the inference error read
  "specify a single integer batch.key", which on a `(TenantId, Id)` clustered key sends the
  operator to the most duplicated column in the table. Both branches are now one path, and the
  message points at the `predicate` strategy instead. **Migration:** `batch.key` now asserts
  which column the clustered key is rather than selecting among several; naming a column that
  is not the clustered key is an error.

## [0.25.0] - 2026-09-01

### Fixed

- A batched DML that stops early is reported INCOMPLETE instead of as a success. Log
  pressure, blocking, or the `self_wait_timeout_minutes` budget end the loop with its
  committed batches preserved and a reason, but no error, so the engine finalized the
  manifest into `03.done/`: an operator draining a queue from cron saw a completed purge that
  had abandoned most of its rows. It now takes the same path a shrink that stalls has taken
  since 0.17.0 — `04.failed/`, labelled INCOMPLETE, counted separately in the run summary.
  A `key_range` walk also keeps its watermark in that case; it was cleared on any nil-error
  return, so the walk could not be resumed either. **Migration:** batched DML that used to
  land in `03.done/` after stopping short will now land in `04.failed/`. Re-run it to
  continue; the committed batches are not repeated. If you alert on `fail`, add `incomplete`
  (`notifications.on_events`).
## [0.24.0] - 2026-09-01

### Changed

- The incident console's `x` key now asks for confirmation, and the prompt names the login,
  host, application and open transaction count. The list `x` acts on is the sessions waiting
  *on* the DDL — the ones it is holding up — so killing one frees nothing and only discards
  that session's work, rolling back anything it had open. It fired on a single keystroke with
  no confirmation, ungated by `kill_blockers`, and with none of the six conditions
  `kill_amplifying_maintenance` requires before killing a victim automatically.

### Removed

- The console's `X` ("kill + auto-kill") key. It appended to `kill_blocking_sessions`, which
  `BlockerKiller` only ever matches against the session blocking *us*; a session we are
  blocking can never be that, so the rule was inert by construction while leaving the operator
  believing recurrences were handled. `docs/blocking-and-kills.md` uses that exact mix-up as
  its worked example of getting the direction backwards. **Migration:** to arm a kill rule
  against a session that blocks the DDL, use the roster (`b`), which writes a rule that can
  actually fire. Rules already written by `X` never did anything and can be deleted.
## [0.23.0] - 2026-09-01

### Changed

- `abort-resumable` now requires a target. It read `sys.index_resumable_operations` with no
  `WHERE` clause, so "every paused resumable in the database" was the only mode, reachable
  with nothing but `--config`: one command on a shared server aborted every colleague's
  in-flight index build, and SQL Server cannot resume an aborted operation. New `--table`
  (`schema.table`, or a bare table name) and `--index` filters select what to abort; `--all` is
  the explicit way to decline a target and needs `--yes`, as does `--include-running`, which
  kills the sessions building those indexes. `--dry-run` needs neither, so the review path
  stays the easy one. The header now prints the resolved scope before the first `ABORT`
  instead of warning after the decision was made. **Migration:** `sqlgopace abort-resumable
  --config c.yaml` is now an error rather than a database-wide abort; add `--table`/`--index`,
  or `--all --yes` for the old behaviour.
- The engine's "a paused resumable operation blocks this rebuild" error now spells out the
  full targeted command, since the bare one it used to suggest is refused.
## [0.22.0] - 2026-09-01

### Added

- A run now takes an exclusive lock on its `02.processing/` directory and holds it until it
  exits; a second run against the same directory refuses to start and names the process
  holding it. Concurrency was previously ruled out by a comment in `matchesOrphan` and
  nothing else. Crash recovery sweeps `02.processing/` before anything is claimed and infers
  that an abandoned manifest is dead from the absence of a running request on its session —
  which is also true of a live run awaiting relief, between shrink chunks, between DML
  batches, or between operations. A cron tick landing in one of those windows requeued a live
  peer's in-flight manifest and ran it: two offline rebuilds of one index at best, and with
  `abort_blocking_resumable` an `ALTER INDEX ... ABORT` against the peer's paused build, which
  SQL Server documents as unresumable. The lock is an OS file lock, so a killed run leaves no
  stale lock to clear by hand — which matters, because a crash is exactly when the next run
  has recovery to do. A queue on a filesystem that does not honour locks (NFSv3) is not
  protected, and two runs on different processing directories never interfere.
  **Migration:** a deliberately overlapping setup — two schedules sharing one queue — will now
  see the second run exit immediately rather than interleave. Give them separate
  `directories.processing` values if the overlap was intended.
## [0.21.0] - 2026-09-01

### Fixed

- `confirm_full_table` now means what the documentation always claimed. It was a presence
  test on a YAML key, so any filter that was *written* satisfied it however little it
  excluded: `where_raw: "1=1"`, or `where: [{column: Id, op: ">=", value: 0}]` on an identity
  column, deleted every row of the table with no confirmation, no warning and no row-count
  preview. Preflight now asks the server how many rows the filter would spare, counted up to
  1000: zero fails the manifest, one to 999 warns with the number, the cap passes. The probe
  is skipped when `confirm_full_table: true` is already set, so a confirmed whole-table
  operation costs nothing. **Migration:** a manifest whose filter excludes no row now fails
  preflight instead of running — add `confirm_full_table: true` if that was the intent. The
  probe needs `SELECT` on the table, which batched DML already required.
## [0.20.0] - 2026-09-01

### Fixed

- `batch_update` with `set: {Col: null}` no longer generates broken SQL. A YAML null left
  the literal at its zero value (go-yaml does not call `UnmarshalYAML` for a `!!null` node
  decoded into a value type), so the statement rendered as `SET [Col] = ` — a syntax error
  that failed the operation on its first batch. `null`, `NULL`, `~` and an empty scalar now
  all render as `NULL`, and the self-limiting clause emits `[Col] IS NOT NULL` rather than
  `[Col] IS NULL OR [Col] <> NULL`, which is `UNKNOWN` for every row and would have put each
  completed row straight back into the match set.
- A manifest rewrite no longer loses a NULL `set:` value. `MarshalManifest` renders a null
  literal as an empty scalar, which `compact()` dropped as carrying no information; that
  emptied the `set:` map and then dropped `set:` itself, so a rewritten `batch_update` either
  lost the column silently or stopped parsing with "set exactly one of set or set_raw".
  Affects every in-place rewrite: recovery manifests, the blocked-session capture, and the
  TUI's `X` key.

### Added

- A cumulative-row ceiling on the `batch_update` / `batch_delete` predicate loop. The loop's
  only exit was "the last batch affected zero rows", with no iteration, row or wall-clock
  bound, and every batch autocommits. A `set_raw` that does not consume its own filter —
  `set_raw: "Counter = Counter + 1"` with `where_raw: "Status = 'A'"` — matches the same rows
  forever; validation checks that *a* predicate exists, never that it is self-consuming, which
  raw SQL text does not allow. The ceiling is twice the table's row estimate, or 1,000,000 when
  the estimate is unavailable: a terminating predicate affects each row at most once, so
  crossing it proves the predicate is not self-consuming. The operation fails with the
  committed row and batch counts in its report. **Migration:** an existing non-self-consuming
  `set_raw` manifest that previously ran until interrupted will now fail instead; the fix is a
  `where_raw` the `set_raw` invalidates. `key_range` is unaffected — its watermark ascends, so
  it terminates by construction.
## [0.19.0] - 2026-09-01

### Changed

- `kill_blockers.enabled` now ships `false` in `config.yaml` and in the copy `sqlgopace
  init` writes. It shipped `true` while five documents and the comment six lines above the
  value itself said blocker-killing was off by default, so a scaffolded install had the
  master arm on the destructive path enabled without the operator choosing it. The Go
  default was always `false`; only the shipped file disagreed. **Migration:** if you
  scaffolded a `config.yaml` before 0.19.0, check `kill_blockers.enabled` in your copy — it
  is unchanged and may still be armed. Nothing fires without a per-manifest
  `kill_blocking_sessions` rule, so a queue with no such rule is unaffected.

### Fixed

- `README.md` claimed "no raw SQL is ever accepted or executed". Four manifest fields are
  interpolated verbatim: `set_raw` and `where_raw` on the batched-DML operations, `type` on
  `add_column` / `alter_column` (presence-checked only), and `data_compression` on
  `rebuild_index` / `create_index` / `rebuild_heap` (not validated at all — nothing
  restricts it to `NONE`, `ROW` or `PAGE`). The README now says a manifest is a trusted
  input and points at `SECURITY.md`, which named two of the four and now names all four.
- `docs/configuration.md`'s shipped-versus-default table listed two divergences and there
  were three: `monitoring.max_retry_attempts` ships `1` against a default of `0`. The same
  page described that key as retrying "after a recoverable failure"; it retries after a
  pressure cancel only, and a statement that fails is not retried.

## [0.18.0] - 2026-09-01

### Fixed

- A shrink now honours `options.max_block_minutes`. `resolveShrink` never read the
  override, so the value was parsed, validated and then dropped: `runChunk` saw
  `blockCap(0)`, which means no cap. The generic DDL path and batched DML resolved it
  correctly; only the shrink path did not. This is the backstop that bounds an
  allow-listed blocker, so a shrink carrying an `ignore_blocked_sessions` list had no
  backstop at all, and one that quietly tolerated such a blocker will now yield at the
  configured minute. The value is resolved for all three shrink command types, and applied
  by `shrink_data` and `shrink_tempdb`, which run chunked through `runChunk`. `shrink_log`
  issues a single statement outside that path and stays uncapped; that gap is recorded in
  `docs/specs/TODO.md`. The 0.17.0 entry below describes a chunk "cut short for blocking other
  sessions past `max_block_minutes`"; that path could not fire, and the chunks it observed
  were cut short by `monitoring.blocking_timeout_minutes`.
- `--explain` reports a shrink's `max_block_minutes`, as it already did for index DDL and
  batched DML. Its absence is why the dropped value went unnoticed.

### Added

- `preflight.require_data_free_space` is implemented. It sizes each `rebuild_index` /
  `rebuild_heap` target from `sys.dm_db_partition_stats` and compares it against the
  database's `ROWS` free space plus `max_size - size`: a rebuild builds the new index
  before dropping the old, so it needs roughly the object's own size. The peak requirement
  is the largest single rebuild, not their sum. An unreadable size never fails a run, and
  `create_index` is not checked because it cannot be sized before it exists. A rebuild
  that fits only by growing warns rather than passes, since the growth is a blocking
  zero-fill without instant file initialization.
- A `file growth` preflight check, advisory and never fatal. It warns on percentage
  autogrowth, naming what one event costs at the file's current size, and on a data file
  that cannot grow when the manifest contains a shrink. There is deliberately no
  "increment too large" warning: Microsoft's guidance contradicts itself on the threshold,
  so the increment is reported and the judgement left to the operator.

### Removed

- `preflight.check_tempdb` and `preflight.ag_send_queue_warn`. Neither ever did anything:
  all three `preflight` keys were parsed into `PreflightConfig` and read by nothing, while
  `docs/configuration.md` described them as working and the shipped `config.yaml` set them
  to `true`. Configuration is parsed with `KnownFields(true)`, so a `config.yaml` still
  carrying either key fails to load with `field check_tempdb not found` — delete the two
  lines. `docs/specs/TODO.md` tracked the tempdb guard as partially covered on the strength
  of the phantom key, and is corrected to unstarted.

## [0.17.0] - 2026-09-01

### Fixed

- The shrink chunk size can grow again. `AdjustStepMB` halved the step under I/O
  pressure but would only raise it when latency was under 5 ms **and** the chunk
  had finished inside `target_batch_seconds`. A multi-GB `DBCC SHRINKFILE` chunk
  takes minutes and that knob defaulted to 5 seconds, so the second condition was
  unsatisfiable and every reduction was permanent. On a busy instance — where a
  shrink, being itself a WRITELOG and PAGEIOLATCH_EX generator, trips the reduce
  thresholds routinely — the step ratcheted down to `min_step_mb` over the hours
  a large reclaim runs, and the run ended up paying the fixed per-invocation cost
  of `DBCC SHRINKFILE` a hundred times over instead of a dozen. Observed on a
  multi-TB data file that started at 8 GB chunks and finished at 50 MB ones,
  slowing down as it went.
- The step no longer freezes between the thresholds. Growth required latency
  below 5 ms while reduction started at 10 ms (WRITELOG) or 20 ms
  (PAGEIOLATCH_EX); a shrink sustaining a healthy 7 ms sat in the gap and could
  never move in either direction.
- A chunk the supervisor had to stop now shrinks the next one instead of growing
  it. The blocking dimension was meant to reach the controller through
  `WaitDeltas.BlockingSeconds`, which `waitDeltas` never populated, so the signal
  was always zero: a chunk cut short for blocking other sessions past
  `max_block_minutes` could still be read as "cheap" and double the step. It now
  reads the supervisor's own outcome.

### Changed

- The shrink stepsize controller is AIMD: halve on pressure or on a supervisor
  stop, hold once a chunk reaches the duration ceiling, otherwise grow by a
  quarter. Recovering one halving costs about 3.1 clean chunks, so the loop
  trends upward while pressure is rarer than roughly one chunk in three and
  settles below the pressure threshold otherwise. A residual bound is deliberate:
  a reduction is recoverable only while the resulting chunk still finishes inside
  the ceiling, so the descent stops at the step that takes about
  `target_batch_seconds` rather than at `min_step_mb`.
- **Breaking:** `shrink.target_batch_seconds` is renamed
  `shrink.max_chunk_seconds` and defaults to 300 instead of 5. **A `config.yaml`
  still carrying the old key under `shrink:` now fails to load**, naming the key.
  That is deliberate rather than an oversight: the meaning inverted, and defaults
  only fill *absent* keys, so accepting the old name would have silently kept the
  pre-fix behaviour on exactly the deployments the fix is for. Rename the key and
  reconsider the number — 5 was reasonable for a target, it is far too low for a
  ceiling. `batch_dml.target_batch_seconds` is untouched and keeps both its name
  and its meaning.
- The knob is now a **ceiling on growth, never a target**: a chunk longer than it
  is not corrected downward. The old name and the old 5-second default came from
  a rationale that no longer holds — short chunks meant short reaction latency,
  back when the driver could only react at a chunk boundary. Reactions, live
  `percent_complete` and the `max_block_minutes` cap all apply *inside* a chunk
  today, so a long chunk is neither blind nor unstoppable, and shrink work is
  preserved and re-entrant at any point.

## [0.16.0] - 2026-08-31

### Fixed

- `RESUMABLE` is no longer injected where SQL Server refuses it. It is rejected
  outright in `tempdb` (Msg 11439) on every version and edition, while `ONLINE`
  alone is accepted there, and it cannot be combined with `SORT_IN_TEMPDB`
  (Msg 11438, raised at compile time, so the batch fails before doing any work).
  Forcing `sort_in_tempdb` in `config.yaml` used to break every rebuild on 2017
  and later.
- Option resolution now knows which database it is resolving for.
  `ServerInfo.Target` carries the connection's database and `Target.InDatabase`
  applies a manifest's own, at both plan sites, so `--explain` describes what the
  run will actually do.
- `maxdop` is bounded. A manifest or a config forcing a value outside 0 to 32767
  was accepted and rendered as SQL the server rejects with Msg 304. Through the
  config the whole queue failed, one statement at a time.
- `--dry-run` expands `index: ALL` in the database the manifest names. Expansion
  reads `sys.indexes`, which sees only the connection's own database, so a
  manifest naming another database rendered the wrong index list while the run,
  which opens one engine per target database, executed the right one.
- Batched DML preflight requires `SELECT` as well as `UPDATE` or `DELETE`. A
  login with `db_datawriter` and no read right passed every check and failed
  mid-batch on "The SELECT permission was denied on the object".
- `shrink_tempdb` preflight requires `sysadmin`. The elevated-rights probe asked
  whether the login was `db_owner` in the connected database, but the DBCC runs
  in `tempdb`, so a `db_owner` of a user database passed and then failed on the
  first chunk with Msg 7983.
- Crash recovery survives one unreadable orphan. A transient read error aborted
  the whole sweep, leaving every orphan behind it unexamined and discarding what
  the pass had already reconciled, and a failing recovery returns before the
  engine starts.
- A failed fallback `KILL` and a failed watermark save are narrated instead of
  discarded. The wait after a fallback kill is unbounded, so silence left an
  operator watching a run that never returns with no way to learn why.

### Added

- `sqlgopace init` scaffolds a working directory: `config.yaml`, the
  compatibility matrix, the maintenance profile, a `.env.example`, the four queue
  directories and a disabled example manifest. The templates are embedded in the
  binary, so a downloaded executable is self-sufficient; installing used to mean
  fetching three YAML files by hand before anything could run. It never
  overwrites without `--force`, since an edited `config.yaml` is the one thing in
  the directory that cannot be regenerated.
- A release workflow. Pushing a `vX.Y.Z` tag cross-compiles Linux, macOS and
  Windows on Intel and ARM, publishes the archives with a `sha256` checksum file,
  and refuses to release when the tag and `internal/version/VERSION` disagree.
  Before publishing it unpacks the Linux archive, runs `init` from it and renders
  a dry run, so what is verified is the artifact a user downloads.
- A documentation tree under `docs/`, split by the question a reader arrives with:
  getting started, the manifest format, the operations, running, configuration,
  blocking and kills, shrink, the maintenance planner and the compatibility
  matrix, with `docs/README.md` as the map. The README is 174 lines instead of
  1050 and carries the pitch, one worked example and the links.
- `batch_update` and `batch_delete` are documented for the first time. They were
  implemented, tested and reachable, and appeared in no user-facing document.
- A second Claude Code skill, `sqlgopace-run`, for executing a manifest and
  reading what came back. Writing a manifest and running one against production
  are different jobs with different failure modes.
- `docs/permissions.md`, an operation-by-operation reference for the grants each
  operation needs, measured against SQL Server 2022 CU26 with restricted logins
  rather than inferred.
- `docs/permissions/`, one T-SQL template per privilege tier, plus
  `99-verify.sql`, which reports what an existing login can run today using the
  same probes preflight uses.
- `SECURITY.md`, `CONTRIBUTING.md` and this file.

### Changed

- `.env` is loaded by a copied stdlib-only `internal/dotenv` instead of the
  `github.com/joho/godotenv` dependency. A real environment variable still wins
  over the file, and a missing `.env` is still a silent no-op.
- `Engine.processOne` keeps the preparation and hands each operation to
  `Engine.runStep`, with the state that outlives one operation in a `manifestRun`
  value. No behaviour change: the moved body is byte for byte the original.
- CI fails on unformatted code.
- The repository is entirely in English. The two raw research documents that had
  been kept in French deliberately are translated, and the header of each now says
  what it is and that it is not maintained. One bibliography entry was dropped
  with them: a dead presigned S3 URL carrying an AWS access key id.
- `specs/` moved to `docs/specs/`, and the internal plans to
  `docs/specs/superpowers/`, so `docs/` holds documentation and the design
  material sits under it rather than beside the program.
- The lint job runs again. It had been red for weeks because the action resolved
  golangci-lint within the v1 line, built with an older Go than this module
  targets, against a v2 configuration; it now pins a v2-aware action and binary.
  The nine findings it had stopped reporting are fixed: eight US-spelling slips,
  and one deliberate typo in a fixture that is now exempted where it lives.

### Removed

- `tmp/sqlexec`, a throwaway helper that read a `config-local.yaml` absent from
  the repository and that `abort-resumable` has superseded.
- `docs/login.sql`, superseded by `docs/permissions/`.

[0.16.0]: https://github.com/rudi-bruchez/SqlGoPace/releases/tag/v0.16.0
