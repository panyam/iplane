# stores/file notes

The state file is guarded twice. A flock keeps two processes apart, and an
in-process mutex keeps two goroutines apart. Both have already bitten.

## State-file flock

`internal/provisioners/stores/file/file.go`'s `lock()` returns `*os.File` (not `int`) — the runtime's finalizer will close the underlying FD if the `*os.File` goes out of scope, which silently releases the flock and can tear down recycled FDs (gRPC stream sockets, etc.). Regression-tested in `internal/provisioners/stores/file/file_test.go`.

## `stores/file` `Update`/`Read` are goroutine-safe only via an in-process `sync.Mutex`

The flock guards across *processes*; under `LockForLifetime` (`iplane serve`) the flock is held once and individual `Update` calls skip re-acquiring it, so without the mutex two concurrent goroutines both read-modify-write and the last writer clobbers the other (lost update). This bit multi-replica-from-scratch deploys whose per-slot endpoint patches land near-simultaneously (external provider's instant deploy); slow cloud provisioning and demo 06's one-at-a-time scaling hid it. Fixed + regression-tested in `internal/provisioners/stores/file/`. Don't remove the mutex, and don't call `store.Update`/`Read` from *inside* an `Update` closure (re-entrant lock → deadlock).
