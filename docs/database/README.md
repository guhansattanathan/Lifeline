# SQLite configuration store

Open one [SQLite store](../../internal/control/store/sqlite) per Lifeline instance and close it on shutdown. Use a local file in an application-owned directory. The first open installs [schema version 1](../../internal/control/store/sqlite/migrations/001.sql) and seeds the single settings row from domain.NewGlobalSettings. SQLite user_version tracks the installed schema. Unknown versions fail on open.

```go
store, err := sqlite.Open("lifeline.db")
if err != nil {
    return err
}
defer store.Close()

return store.Update(ctx, func(c *config.Snapshot) error {
    c.Settings.DefaultConnectTimeout = 10 * time.Second
    c.Settings.UpdatedAt = time.Now().UTC()
    return nil
})
```

Call store.Load(ctx) to read a consistent snapshot. Build runtime state separately and keep request processing independent of SQLite. Create new resources using the snapshot's Settings constructors, then apply explicit choices. The caller assigns IDs and timestamps, imports certificates through domain.NewCertificate and checks protocol compatibility across resources. Store only external key references.

Update serializes access through one connection and rewrites the full configuration in one transaction. This favors small configurations with infrequent edits. Keep callbacks short and avoid calling the store inside them. A callback error, validation failure or constraint violation rolls back all changes. Removing a referenced policy requires clearing or replacing its references in the same update.

Durations use integer nanoseconds. Optional policy IDs use SQL NULL. Rules load by ascending priority. Identity certificates and trusted CAs have separate ordered lists. Headers, status codes, certificate domains and cipher suites use JSON text. Runtime counters and health state are never persisted here.
