# IT05 verification

Verified on 2 December 2026 using a local Go backend and Chrome. API tests
used separate temporary SQLite databases. The browser used a temporary
database with the real backend for the normal workflow.

| Check | Result |
| --- | --- |
| Backend build, Go tests, and Angular production build | Passed |
| Queue progression | `00` → `A0` → `A1`, `A9` → `B0`, and `Z8` → `Z9` passed. The next request returned HTTP 400 and current stayed at `Z9`. |
| 100 simultaneous ticket requests, round 1 | 100 HTTP 200 responses, `A0–J9` exactly once, current `J9`. |
| 100 simultaneous ticket requests, round 2 | Same result using a fresh SQLite database. |
| Simultaneous issue and clear | All 20 pairs matched a valid commit order. |
| Backend restart | Restarting the API process with the same SQLite database preserved `A0`. |
| Database failures | Forced read and update errors returned HTTP 500. A failed update preserved the current queue. |
| Browser workflow | Issued `A0` with Bangkok time, opened the clear screen without resetting, cleared to `00`, then issued `A0` again. |
| Browser error and delayed-response handling | Forced each queue request to fail in Chrome. The UI showed the error without a success state. A delayed read did not replace `00` after a successful reset. |
| Browser layout and controls | Verified the redirect from `/` to `/it05`, IT 05-2 shown by default, and a single-column layout on a 320px viewport. Queue responses were simulated for this check. |
| Reset confirmation | Cancel and Escape left the queue intact. A failed confirmed reset preserved the ticket and displayed an error. A successful confirmed reset showed `00` in IT 05-3, and the next ticket was `A0`. |
| Initial queue display | In Chrome, a simulated current queue of `A4` appeared with its saved time in Bangkok, including a date rollover from UTC. Refresh restored the new ticket with its issue time. An empty queue showed an empty ticket, and HTTP 500 showed an error. |
| Saved issue time | The API returned the timestamp from an existing SQLite row. New tickets and subsequent reads returned the same timestamp, including after reopening the database. |

The full Angular unit suite stopped at compilation because the existing IT03
spec imports `It03` while its component exports `It03Component`.

## Screenshots

Captured during the browser layout check.

- [Initial view — IT 05-1 and IT 05-2](it05-1.png)
- [IT 05-2 — Ticket number and issuance time](it05-2.png)
- [IT 05-3 — Queue after confirmed reset](it05-3.png)
