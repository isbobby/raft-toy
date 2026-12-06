# 2. Basic `AppendEntries` (Single Node)

> **Status:** this step implements a first version of `AppendEntries` on a single node. Peers don't exist yet, so to test the write path a client (`grpcurl`) calls the RPC directly, standing in for the leader. The full request shape and the client-facing `Propose` API come later (see [Lessons and Decisions](#lessons-and-decisions)).

## Context
[Doc 1](1-getting-started-with-contracts.md) set up the gRPC contract and an empty server. This step adds the first behaviour: accepting a write and persisting it as a log entry on a **single-node cluster**.

With one node there is no replication. An entry is committed once it is persisted locally, because 1 of 1 is a majority. This stops being true as soon as a second node joins.

## Why `AppendEntries` First
- `AppendEntries` can be implemented on its own. A single node needs no peer discovery or topology, so the write path and the persistence layer can be built and tested in isolation.
- Other Raft flows depend on it or on the log it builds:
  - replication and heartbeats are `AppendEntries` calls
  - `RequestVote` compares logs: a node grants its vote only if the candidate's log is at least as up to date as its own (`lastLogTerm`, then `lastLogIndex`)
  - cluster membership changes are replicated as log entries

## What Was Built

### Flow
For each request, the server:
1. builds an entry and assigns its `Index` and `Term`
2. persists the entry to disk through the `Store`
3. returns success. With one node, a persisted entry is a committed entry.

### Contract
```proto
service RaftService {
  rpc AppendEntries(AppendEntriesRequest) returns (AppendEntriesResponse);
  // RequestVote, InstallSnapshot, RegisterPeers: stubs
}

message AppendEntriesRequest {
  string content = 1;
}
```

This request is a minimal placeholder. The fields from Figure 2 of the Raft paper are added in the next step.

### Log entry
```go
type RaftEntry struct {
	EncodingVersion int
	Index           int
	Term            int
	Content         string
}
```

Entries are encoded as one line per entry: `version,index,term,content\n`.

### Store
Raft requires that `currentTerm`, `votedFor` and `log[]` survive crashes. This project puts persistence behind a `Store` interface:

```go
type Store interface {
	Write(ctx context.Context, data WritableData) error
	ReadByIndex(ctx context.Context, index int) (WritableData, error)
	ReadAll(ctx context.Context) ([]WritableData, error)
}

type WritableData interface {
	Encode() []byte
	Decode(s []byte) (any, error)
}
```

So far the `Store` only holds the log. `currentTerm` and `votedFor` are not yet persisted.

### FileStore
For simplicity, the first backend is a local append-only file, opened with `O_CREATE|O_APPEND|O_RDWR`. Its path comes from the `RAFT_LOG_FILEPATH` environment variable. `FileStore.Write` appends one encoded entry per call.

## How to Run It
```shell
task raft:start                 # RAFT_LOG_FILEPATH=/tmp/logs
task raft:append CONTENT=hello  # grpcurl → RaftService/AppendEntries
cat /tmp/logs                   # 1,1,1,hello
```

## Known Limitations
- **No fsync:** `Write` returning only means the bytes reached the OS page cache. A crash can lose entries that were acknowledged.
- **Index and term are hardcoded** to `1` (`src/internal/raft/index.go`).
- **No recovery:** on restart, index and term are not rebuilt from the file. `ReadByIndex` and `ReadAll` are stubs.
- **Encoding:** content containing `,` or `\n` breaks decoding. `Decode` doesn't strip the trailing `\n`, and it ignores `Atoi` errors.
- **No truncation:** Raft requires a follower to delete conflicting entries and everything after them. The `Store` has no operation for this yet.

## Failure Found: Access Mode Is Decided at `open()`
The log file was first opened with `os.Open`, and every write failed with `bad file descriptor` (`EBADF`), even though the file's mode was `-rw-rw-rw-`. `os.Open(name)` is `os.OpenFile(name, O_RDONLY, 0)`. The fix was to open the file with `os.OpenFile` and an explicit access mode (now `O_CREATE|O_APPEND|O_RDWR`).

How it works:
1. **`open()` is the only point where permission bits are checked.**
   - The kernel needs search (`x`) permission on every directory along the path.
   - It picks one set of the file's bits (owner, group or other), based on the process's user and group IDs.
   - It checks the requested access mode (`O_RDONLY`, `O_WRONLY` or `O_RDWR`) against that set. If the check fails, `open()` returns `EACCES`.
2. **The kernel saves what was requested.**
   - It creates an *open file description* that stores the access mode, status flags (such as `O_APPEND`) and the offset.
   - It returns an fd, a number in the process's table that points to that description.
3. **Later operations check only the fd.**
   - `read()` and `write()` check the description's stored access mode, never the file's permission bits.
   - An operation the stored mode doesn't allow fails with `EBADF`.
4. **What follows from this:**
   - Running `chmod` after `open()` doesn't affect fds that are already open.
   - A file deleted with `unlink` stays usable through an open fd.
   - `dup()` and `fork()` share one description, so they share its mode, offset and flags.
   - The `perm` argument to `OpenFile` only matters when the file is created, and the umask removes bits from it first.

So `-rw-rw-rw-` only meant write access *could* be requested. `os.Open` never requested it.

## Lessons and Decisions
1. **Calling `AppendEntries` from a client is scaffolding.** `task raft:append` plays the leader dispatching a call to a follower. This tests the write path before peers exist. The handler should grow toward follower behaviour, not collect leader logic.
2. **Client interface and internal interface are separate.** In the full system, clients never call `AppendEntries`. They call `Propose(cmd)` on the leader, and the leader sends `AppendEntries` to its peers. Once `Propose` exists, it replaces the direct client call.
   - **Decision:** one gRPC server with two services, on one port: `raft.consensus.v1.RaftService` (`AppendEntries`, `RequestVote`, `InstallSnapshot`) for peers, and a client-facing service with `Propose`.
   - **Alternative considered:** separate servers on separate ports, as etcd does (2379 for clients, 2380 for peers). Only `main.go` would change.
   - **Decision:** a follower that receives `Propose` either rejects it with a leader hint or forwards it to the leader. Which one is decided when `Propose` is built.
3. **With a stand-in leader, index and term belong to the caller.** The handler currently assigns them, which is the leader's job. They move into the request along with the other Figure 2 fields.
4. **Leader and follower share only the storage step.**
   - On `Propose`, the leader assigns index and term, appends to its own log, then sends `AppendEntries` to its peers. It never sends one to itself.
   - A follower's `AppendEntries` handler checks the term, resets its election timer, checks `prevLogIndex`/`prevLogTerm`, deletes conflicting entries, appends, then updates `commitIndex` from `leaderCommit`.
   - The leader skips everything except the append, because a leader never overwrites or deletes entries in its own log (Leader Append-Only property).

## Next
The next step continues with `AppendEntries`:
- **Request and response shape** (Figure 2): `term, leaderId, prevLogIndex, prevLogTerm, entries[], leaderCommit` → `term, success`. The caller (stand-in leader) supplies index and term.
- **Follower receiver rules:** reject on a stale term, the `prevLogIndex`/`prevLogTerm` consistency check, deleting conflicting entries, appending new entries, updating `commitIndex`.
- **Persistent state:** real `currentTerm`, `votedFor` and log index, rebuilt from disk on restart.
- **Store support:** reads, truncation and fsync, plus an encoding that handles any content.
