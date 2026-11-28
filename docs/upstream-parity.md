# Upstream parity

This fork tracks [PasarGuard/node](https://github.com/PasarGuard/node), and the node image builds three third-party
upstreams: Xray-core, sing-box and sing-quic. It built mtg too until the MTProto backend was removed on 2026-11-10.
This page records which upstream changes the fork has taken, which it has refused and why, and which upstream work is still pending. The daily drift check (`scripts/upstream_drift.sh`, run
by `.github/workflows/upstream-drift.yml`) keeps it honest. It fails when an item is neither ported nor waived with a
reason. An item is any of these:

- a commit on any PasarGuard/node branch or tag;
- a published security advisory of any of the four repositories;
- a security-looking commit on any active branch of the three third-party upstreams;
- a third-party release published after our pin.

State as of 2026-09-24, release 0.6.21. The PasarGuard/node section was re-checked on 2026-10-07 (see
[Node state on 2026-10-07](#node-state-on-2026-10-07)) and on 2026-10-10 (see
[Node state on 2026-10-10](#node-state-on-2026-10-10)). On 2026-11-02 all five sections were re-checked against the
upstream heads listed in [State on 2026-11-02](#state-on-2026-11-02); the older state sections are kept as history.

## Fork point

- The fork merged upstream tag `v0.5.4` (`e9a9ba286413c404854b80c847b588b620426660`) in `9267b04`
  ("merge upstream PasarGuard/node v0.5.4 into fork", 2026-08-31). Everything reachable from `v0.5.4` is therefore in
  the fork's history.
- On 2026-10-10 upstream `main` was still at `v0.5.4`. Upstream has since released `v0.5.5`
  (`47857d43fe777f30f9ecc5f2ffe4ca0b037507cb`, 2026-10-22) and `v0.5.6` (`675bdaa24a3a67847f2094e518f1ae4d8460aa01`,
  2026-10-27) from `dev`, and on 2026-11-02 `main` is at `v0.5.6`. The fork has not merged either tag: their commits
  are ported one by one, or waived, in the table below and in `.github/upstream-waivers.txt`.
- The other upstream branches are merged or open pull-request branches. They are listed in
  [Other upstream branches](#other-upstream-branches).

## Upstream commits after the fork point

| upstream commit | subject | status in the fork |
|---|---|---|
| `9bb6b35df2cc514385c68687bc6f771795d4b68e` | deps: gopsutil 4.26.7 to 4.26.8 (#85) | ported in 0.6.21 (`f53ffa2`) |
| `076a874e937d772ddd9228a01911df4338afecb7` | deps: grpc 1.83.1 to 1.83.2 (#84) | ported in 0.6.21 (`f53ffa2`) |
| `a69d7ed6811af281ffc01e11478638d922130f0d` | keep a running core across duplicate start and keep-alive jitter | watchdog part ported in 0.6.21 (`40248f2`); early detach in `Disconnect` and the `Stop` reply ported in 0.6.21 (`af180e2`); the `StartOrAttach` part is rejected (see below) |
| `f751dcc82569d0543838124744ddf021890ab09d` | deps: grpc 1.83.1 to 1.83.2 (#89) | nothing to port: an empty commit whose tree equals its parent; the grpc bump itself is #84 |
| `0d3bc70f546e47ebe735b7764263f15fa023f458` | deps: x/sys 0.47.0 to 0.48.0 (#88) | ported in 0.6.21 (`f53ffa2`) |
| `e6dad6e3aa5c537c7bf2eb2ccd2c0fcd231a49fb` | `StartOrAttach` always restarts a running backend | rejected, waived: it only edits `StartOrAttach`, which the fork does not carry |
| `ca24af0b58f59a25870422369e36f1b31882e5d7` | `StartOrAttach` restarts only on a config change | rejected, waived: this is the "same config = heartbeat" behaviour |
| `d44ca8e986dd92cfd76c2981c06e92f6356b61ac` | `keepAliveStale` reads the clock itself | ported in 0.6.21 with the watchdog (`40248f2`) |
| `52d5aab33ee5dd0426ccb5d202dc06c36a500162` | deps: grpc 1.83.2 to 1.84.0 (#91), plus gofmt and an upstream test fix for `keepAliveStale` | held out of 0.6.21 by the release lead on 2026-09-24 because the Go vulnerability database listed released v1.84.0 under GO-2026-6443 (golang/vulndb #6511, #6580); the database entry changed on 2026-10-06, and `3e35775` ports it on 2026-10-27 (`Upstream: 52d5aab33ee5dd0426ccb5d202dc06c36a500162`), with the cardinality tests of `eeafcd4`. The gofmt and test hunks do not apply to the fork's watchdog port |
| `be2c445f7f486043d0efc4dfbe408c4a382869f8` | xray: leave unchanged users alone during user sync (#93) | the fork's own contribution, merged upstream on 2026-09-24; ported in 0.6.21 by `40006fe`, which carries `Upstream: be2c445f7f486043d0efc4dfbe408c4a382869f8` |
| `4a9d0cf8bd38d82f391c9152f64dad6eab7ead93` | feat(wireguard): support configurable server interface MTU (#90) | new on upstream `dev` after `be2c445` on 2026-09-24; ported in 0.6.21 by `f9c4f05` (merged into release/v0.6.21 at `01eed71`), which carries `Upstream: 4a9d0cf8bd38d82f391c9152f64dad6eab7ead93` |
| `3a3d5c58efff747a12ac57b014802f4f855896df` | deps: gopsutil 4.26.8 to 4.26.9 (#95) | new on upstream `dev` on 2026-10-01; ported in 0.6.21 by `53044cc`, which carries `Upstream: 3a3d5c58efff747a12ac57b014802f4f855896df`. Same module bumps and the same `go.sum` lines as upstream (purego v0.11.1, perfstat `88456608a4f6`, go-sysconf v0.4.0, numcpus v0.12.0) |
| `1ae411b76c376aed89b54673a66b7615568f45f4` | deps: golang.org/x/sys 0.48.0 to 0.49.0 (#104) | released in v0.5.5; ported on 2026-10-27 by `d82517b`, which carries its `Upstream:` line. Same `go.mod` and `go.sum` hunks as upstream |
| `f58fce8fc8358315fb1f31eee4871fdbb0147a3d` | deps: go-chi/chi 5.3.2 to 5.4.0 (#106) | released in v0.5.5; ported on 2026-10-27 by `a074e52`, which carries its `Upstream:` line. Same hunks as upstream; the one behaviour change, the wrap writer writing the implicit 200 on Flush, does not change what the node logs or counts |
| `5cbcb5fdc16a82c819e2c095637e807c5665ea3d` | deps: go-chi/chi 5.4.0 to 5.5.0 (#108) | released in v0.5.5; ported on 2026-10-27 by `bb210c9`, which carries its `Upstream:` line. Same hunks as upstream; it only touches middleware the node does not use |
| `3be63e13189097d8098fd73bf2e64860803552c9` | fix(config): refuse to start without a valid API_KEY (#100) | released in v0.5.5. The fork closed the same hole first, in `88162e2` (2026-09-23). On 2026-11-11 it took upstream's own form: `9f89151e` carries upstream's three `config_test.go` tests, whose two rejection tests failed on main because the fork's `Load` returned no config on error and worded the unset case differently, and `4675fbcf` carries upstream's `API_KEY` block and its return of the config together with the error. Both keep upstream's author and date and carry its cherry-pick line, so the check counts the commit as ported and its waiver row is gone. `cmd/node/main.go` still exits on the error before it reads the config, and both transports still refuse `uuid.Nil`. See [State on 2026-11-11](#state-on-2026-11-11-upstream-100-and-114-carried-in-upstreams-own-form) |
| `946ab6a5eb9d04076212cf0409bc9b4e0d5a74fd` | fix(xray): keep Shadowsocks 2022 inbounds multi-user when they start empty (#114) | released in v0.5.5; ported on 2026-11-02 by `3d18e70` (the fix) and `fb11076` (the tests, committed first and failing on main), which both carry its `Upstream:` line. Its real-core test, `shadowsocks2022_test.go`, is upstream's with the user key literal renamed to `example-user-one-key`, because the pre-push secret guard refuses a `Password:` literal without an example marker; `fb11076` carried the two ToBytes tests as copies rewritten with fork helpers in `shadowsocks2022_tobytes_test.go`. The placeholder code is upstream's. Since `797adcf0`, the fork's port of #58's snapshot serialiser, rebased onto this port, it sits in the empty-client case of `(*Inbound).wireClientsLocked` in `backend/xray/config.go`, where upstream has it in `snapshotInboundForSerialization`: `ToBytes` marshals a snapshot, so an empty `2022-blake3-aes` Shadowsocks inbound is serialised with one `pasarguard-placeholder` client, whose key is drawn once per process, and the live inbound is never written. `TestTheSnapshotSerialisesExactlyWhatTheMutatingSerialiserDid` compares the snapshot byte for byte with the pre-#58 serialiser, placeholder included (`config_wire_test.go`), and the #114 ToBytes tests pass on it. Since 2026-11-11 those tests are upstream's own, in upstream's file `config_tobytes_test.go`: `c936200a` carries upstream's two import lines, fixture, `buildShadowsocksInbound` and `TestToBytesStartsEmptyShadowsocks2022InboundsMultiUser` as upstream wrote them, with upstream's author, date and cherry-pick line, and `f02a59ac` adds `TestToBytesWritesOnlyRealShadowsocks2022Users` with the same literal rename; the rewritten copies are gone (see [State on 2026-11-11](#state-on-2026-11-11-upstream-100-and-114-carried-in-upstreams-own-form)). chacha20 is left alone, as upstream does |
| `71466f2a82c6c5e92d9a3c9e41944491c38abb76` | fix(xray): close restart races that drop removals or leave a stray core (#113) | released in v0.5.5; ported on 2026-11-03 by the fork's health-restart and sync-hold series pushed in `26bba5a8`; `c2ed9854` carries its `Upstream:` line, NODE-VERIFY-R3 passed the unit (verdicts/node-58-113.md). Its `canHoldUsers` hunk in `backend/xray/config.go` and its two tests `TestCanHoldUsersOnlyExcludesProtocolsWithoutUsers` and `TestUserSyncsSkipInboundsThatCannotHoldUsers` are superseded, not ported: the fork sends a delta-sync removal to an inbound only when that inbound held the user or a call to it for that user is unsettled (`stageRemovalLocked`), so an inbound that never holds users gets none of the remove calls upstream skips, whatever its protocol. `TestNodeVerifyUserSyncsSendNothingToInboundsThatCannotHoldUsers` (`backend/xray/cannot_hold_users_nodeverify_test.go`, written by NODE-VERIFY, adopted in `921eb1db`) is the evidence: `UpdateUsers` and `SyncUser` on a config with socks, mixed, http and dokodemo-door inbounds plus `API_INBOUND` send calls to the vless inbound only (finding F-R4-3) |
| `47857d43fe777f30f9ecc5f2ffe4ca0b037507cb` | v0.5.5 release: `NodeVersion` to 0.5.5 | not applicable, waived: the fork pins and versions its own `NodeVersion` |
| `bb40094ba11bfa81ae917ab22f986e90ad9bb052` | full geo files instead of the release zip's lite ones (#111) | ported: the geo-assets stage and `make install_geofiles` take Loyalsoldier/v2ray-rules-dat `202610202206` checked by sha256, and `make check_geofiles` runs `xray run -test` on `testdata/geofiles-check.json`. Not taken: upstream's three `.env.example` lines, which describe a `pg-node geofiles` command the fork does not carry, and its `Dockerfile` and `Dockerfile.xray` comment lines (the fork adds no code comments and has no `Dockerfile.xray`) |
| `d359a8f7c478044c0fb80afcda207c6d122affd5` | `StartOrAttach` restarts an unhealthy backend (#117) | not applicable, waived: it only changes `StartOrAttach`, which the fork does not carry |
| `bd745b540bd52e0300718bb294fd9f06b55f96e1` | `SyncUser` for Xray WireGuard accounts (#118) | ported on 2026-11-10 together with #64 (`e03754de`), whose code it fixes; both waiver rows are gone and the porting commit carries both `Upstream:` lines. See [State on 2026-11-10 (later)](#state-on-2026-11-10-later-the-2026-11-21-cliff-cleared) |
| `d30948378d7831827f56f174333b3f254a228d45` | refresh keep-alive on every authenticated call (#115) | released in v0.5.5; ported on 2026-11-03 by `c2e15f29`, which carries its `Upstream:` line |
| `1549c96621837b3fd7391697adc09b2c6278fac8` | a core start outlives the Start request (#116) | released in v0.5.5; ported on 2026-11-03 by `58a47bd8` (RED `d4c5c83c`), which carries its `Upstream:` line, with `7788ee80`, which pins `AddBackend` to its request's context, and `cae06171`, an abandoned Start racing a second Start and a Disconnect. The `StartOrAttach` attach half does not apply |
| `8ad52fed26401566dea3e7fd99295ccdcb4fb506` | WireGuard canonical keys, IPv6 `NODE_HOST`, counter resets (#112) | released in v0.5.5; ported on 2026-11-03 by `74e9aaa4` (keys and `NODE_HOST`, RED `9575025f`) and `ee73b4f7` (the counter rule), which carry its `Upstream:` line; `3515bf38` pins the counter resets the fork already handled. The counter rule is ported by design as a hybrid: upstream's rule (an unmarked dip in either direction restarts both counters from zero, pending delta kept) applies to the WireGuard tracker only, through `stats.NewRestartingOnAnyDip` (`ee73b4f7`, RED A `b2fe914c`; `c740d9c4` adds the Detach, hand-over and interleaving tests). OpenVPN and L2TP keep the fork's per-direction rebase of `17dfdf5` (`stats.New()`); MTProto did too until it was removed on 2026-11-10. Measured on the real tracker: A, a WireGuard peer re-created without a mark, true traffic 500/300: the per-direction rebase reported 200/100, upstream's rule 500/300. B, an OpenVPN management socket reconnect, whose `resetVolatileState` drops open sessions without settling them into `closedTotals`: true traffic at most 53 MB / 6 MB, upstream's rule reported 10293 MB / 1030 MB (it re-bills the closed history), the per-direction rebase exactly 53 MB / 6 MB; RED B `4bb90af6` holds the OpenVPN tracker to that. Since 2026-11-11 `58f0e8ff` also carries upstream's five tracker cases of `pkg/stats/tracker_test.go`, with `RestartCounters` for `MarkCounterReset`, `NewRestartingOnAnyDip` for the rollback and each-byte-once cases, and received bytes read from `uplink` as `68d40f03` reports them; each fails when the fork mechanism it pins is removed. #112 was ruled a security fix on 2026-11-11, which puts it under the panel ledger's strict check: before `74e9aaa4`, two users holding one public key spelled two ways were both accepted, and `TestSyncUsersRejectsOneKeySpelledTwoWaysAcrossUsers` fails on `9575025f` with `expected a duplicate key error, got <nil>` |
| `4b0bc4f6940cfb8c6ac3bf339f52f98b661df381` | ci: docker/login-action 4.6.0 to 4.7.0 (#119) | released in v0.5.5; ported on 2026-11-03 by `3f9afdfb`, which carries its `Upstream:` line |
| `7be885ff5410ac7fdb92fa21cf7901a416be5f05` | xray: synchronize process status checks (#86) | new on upstream `dev` on 2026-10-04. The `core.go` change is superseded, waived: upstream makes `Started()` take `c.mu`, which the fork refuses (see [Superseded: #86](#superseded-86-started-under-the-core-mutex)). Upstream's tests (`backend/xray/core_started_test.go`, adapted to the fork's state snapshot) and its `-race` CI step are ported in 0.6.21 |
| `f72ac0efacdbbfa155a1d491cceb8ce4908eab13` | fix(wireguard): remove the peer when a user loses WireGuard access (#99) | new on upstream `dev` on 2026-10-09, and the `dev` head on 2026-10-10. Ported in 0.6.21 by `cbb63a0` (the fix) and `bbc488e` (upstream's two tests, committed first and failing), which both carry `Upstream: f72ac0efacdbbfa155a1d491cceb8ce4908eab13`. The code and the tests are upstream's; upstream's explanatory comments are not carried, per the fork's no-comments rule. `4f0bbc5` adds the fork's interleaving test. See [Node state on 2026-10-10](#node-state-on-2026-10-10) |
| `03f66e9b4817a961d3085134b3e1d532fd57862d` | deps: grpc 1.84.0 to 1.85.0 (#122) | released in v0.5.7 (`739eab9`, 2026-11-03); ported the same day, after the release, by `bdd91efe`, which carries its `Upstream:` line; `go.mod` requires grpc v1.85.0. Before the release it was on upstream `dev` only and held under the release-only rule; see [State on 2026-11-02](#state-on-2026-11-02) |
| `68e84193ace5216cbe8faf572fa3533402005cb2` | deps: gopsutil 4.26.9 to 4.26.10 (#121) | released in v0.5.7 (`739eab9`, 2026-11-03); ported the same day, after the release, by `62059d0a`, which carries its `Upstream:` line; `go.mod` requires gopsutil v4.26.10 and purego v0.11.2. Held like #122 until then |
| `ebb0d02944bdf4f7166819d31466a224f0daf7e2` | fix(wireguard): fix apparmor permission denied in e2e tests | on upstream `dev` only, in no tag (2026-11-02). Superseded, waived: the fork fixed the same failure in `b8679894` four days earlier; the AppArmor-unloading half is not taken. See [State on 2026-11-02](#state-on-2026-11-02) |
| `25a8d740514256a1e109b10360fbc53cb80e9148` | feat: apply routing and outbound changes without restarting xray (#105) | released in v0.5.5, v0.5.6 and v0.5.7. Ported in part on 2026-11-10: the "always enable the routing API service" half is taken (`RoutingService` joins `requiredAPIServices` in `backend/xray/config.go`), because the fork already ships RoutingService RPCs that were failing without it. The live-apply half is refused. See [Ported in part: #105](#ported-in-part-105-routingservice-taken-live-apply-refused) |
| `81af68e546b141795efdb6b27ebf8563f5f31835` | chore: update dependencies | released in v0.5.7 (`739eab9`, 2026-11-03); ported the same day by `3bf215e8`, which carries its `Upstream:` line, for the modules then in the fork's graph (`69e17a0f` dropped its pending waiver), so the drift check counts it as ported. The xray-core module moves since `5464902a` (2026-11-04, now `676eaf66f8f0`) brought seven of the modules it bumps into the graph below its versions, and all seven are linked into `cmd/node`: `huin/goupnp` v1.2.0 (81af68e: v1.3.0), `jackpal/go-nat-pmp` v1.0.2 (v1.1.0), `koron/go-ssdp` v0.0.4 (v0.9.1), `libp2p/go-netroute` v0.2.1 (v0.4.0), `pion/dtls/v3` v3.1.5 (v3.1.15), `pion/transport/v4` v4.1.0 (v4.1.3) and `golang.org/x/crypto/x509roots/fallback` `20261020153306` (`20261103070834`), checked on `f9fc965f` with `go list -deps ./cmd/node` for linux/amd64 on 2026-11-28. Raising them is a dependency change of its own, with its govulncheck run; see [State on 2026-11-28](#state-on-2026-11-28-upstream-dev-136-138-and-the-sighup-reload-and-81af68e) |
| `aa1c3ebe3081e6fa92566b875d3f6e41c2e54038` | deps: golang.org/x/sys 0.49.0 to 0.50.0 (#136) | on upstream `dev` only (2026-11-11), in no tag on 2026-11-28 (newest tag `v0.5.7`, `739eab9`); held under the release-only rule, `pending` until a release contains it. `go.mod` still requires x/sys v0.49.0 |
| `aba2d8108e1ea566e4e35014f908e412df492767` | feat: support private node backends behind external TLS termination (#138) | on upstream `dev` only (2026-11-16), in no tag on 2026-11-28; held under the release-only rule, `pending`. It adds `TLS_ENABLED` (default true); set to false, the node serves REST and gRPC without TLS, only on a loopback, RFC1918 or IPv6 unique-local `NODE_HOST`, behind an external TLS terminator, with nginx examples. The fork has no `TLS_ENABLED` |
| `3fa41478012f1f4d264dc69bf2f25f8addfbc6b4` | feat: hot reload REST and gRPC TLS certificates on SIGHUP | on upstream `dev` only (2026-11-17, the `dev` head on 2026-11-28), in no tag; held under the release-only rule, `pending`. It reloads the node's own REST and gRPC certificate and key on SIGHUP (`pkg/tlsutil/certificate.go`); the fork loads them once, when the node starts |

The fork commits that carry the 0.6.21 ports are `f53ffa2` (the three dependency bumps), `40248f2` (the watchdog) and
`af180e2` (the rest of `a69d7ed` apart from `StartOrAttach`).
Each carries an `Upstream: <full sha>` trailer, which is how the drift check recognises a partial or combined port.
The toolchain moved to Go 1.26.6 in `345febd` (fixes GO-2026-6090), with a govulncheck CI job from `47ef6ee`.
On 2026-10-10 it moved to Go 1.26.9 in `4c37a93`, with golang.org/x/net 0.60.0 in `1a62e65`, which together fix
GO-2026-6617, 6613, 6612, 6611, 6610, 6608, 6607, 6605, 6603, 6600 and 6599; Go 1.26.7 and 1.26.8 were released but
fix none of them. `a0b54fd` added `scripts/toolchain_floor.sh` to the repo-hygiene job, which refuses any pin below
Go 1.26.9 or x/net 0.60.0.
On 2026-10-26 it moved to Go 1.26.10 in `410815f`, which fixes GO-2026-6809 (CVE-2026-111943, crypto/x509), and
`5f9706b` raised the floor guard to 1.26.10. `4189871` makes the guard find the xray-builder stage case-insensitively
and read the Xray patch order only from that stage (F-SEC1026-V1).
On 2026-11-04 `5464902a` moved it to Go 1.27.3 together with the Xray pin. On 2026-11-11 the five setup-go pins
(four in run-tests.yml, one in publish-release.yml) and the three golang builder stages of
`Dockerfile` moved to Go 1.27.4 (`golang:1.27.4-alpine`, OCI index
`sha256:0a5f7fe796599ff487605987432e7619ae45beeb2fba4c2ce0b907879932aebf`), because the govulncheck job reported
GO-2026-6859 in the 1.27.3 standard library as called (74 call paths, "HTTP/1 server crash due to MaxBytesReader
header race in net/http", fixed in 1.27.4). `go.mod` keeps `go 1.27.3` as the minimum version.
`Dockerfile.wireguard`, which no workflow builds, kept `golang:1.26.10-alpine` until 2026-11-11. That image sets
`GOTOOLCHAIN=local`, so after `5464902a` moved `go.mod` to `go 1.27.3` the file no longer built: in probe run
43006743317 its `go mod download` stops with `go: go.mod requires go >= 1.27.3 (running go 1.26.10;
GOTOOLCHAIN=local)`. Built from `e4b18be7`, the last tree it built, its binary is go1.26.10, and govulncheck
v1.8.0 in binary mode reports GO-2026-6859 in it (found in net/http@go1.26.10, fixed in 1.26.11). Its builder now
uses the same `golang:1.27.4-alpine` index as `Dockerfile`: the probe builds it with go1.27.4, and govulncheck
reports no GO-2026-6859 there (run 43008794147 lists only GO-2026-5932, the unmaintained x/crypto/openpgp, which
`go list -deps ./cmd/node` does not reach and the source-mode gate reports as module-level only).
On 2026-11-11 `scripts/toolchain_floor.sh` raised its floor to Go 1.27.4 and stopped floor-checking the `go.mod` go
line, which stays at upstream's language minimum, `go 1.27.3`. A `toolchain` line, when `go.mod` has one, is still
floor-checked. The guard now also refuses a golang builder stage whose Go version is below the higher of the go line
and the `toolchain` line. It reads the files whose names start with `Dockerfile` or end in `.Dockerfile`, in any
letter case: in a git work tree the tracked files and the untracked files git does not ignore, skipping nested
repositories, and elsewhere every such file under the root outside `.git`, symlinks included. It joins instructions
with the continuation, comment, blank-line and byte-order-mark rules of the BuildKit v0.25.1 Dockerfile parser, and it
still reads every physical line that starts with `FROM`, as the old guard did. A golang image from any registry or
namespace counts, a golang image without a tag is refused, and so is an escape or syntax parser directive in any of
these files. Run on `d2fb3d4c`, it reports the `Dockerfile.wireguard` builder twice: below the floor 1.27.4, and below
the go line 1.27.3. The guard it replaces passed that tree with 13 pins checked.

Notes on the ported commits:

- `a69d7ed` bundles four changes. The fork takes three of them and refuses `StartOrAttach`.
  - `40248f2` takes the change that fixes a proven race. The keep-alive watchdog re-checks staleness while it holds the
    control lock, so a late watchdog can no longer tear down the core that a concurrent panel `Start` has just created.
    It also takes the 5 s `keepAliveGrace`.
  - `af180e2` takes the early detach in `Disconnect` and the `Stop` reply of `&Empty{}` instead of `nil`.
  - An earlier revision of this page refused the early detach because "every caller of `Disconnect` now holds the
    control lock". That was false. User-sync RPCs never take the control lock, and `cmd/node`'s deferred
    `Disconnect` held no lock. A user sync that arrived while `Disconnect` was shutting cores down therefore reached
    only the dying primary, was acknowledged, and was missing from the core that `Start` then built (finding C2 of the
    0.6.21 adversarial review).
  - The fork does not rely on the early detach alone. `af180e2` also adds a controller lifecycle lock. Every user-sync
    message or batch holds it as a reader. `Start`, `Stop`, the watchdog, `AddBackend`, `RemoveBackend` and the
    exit-time `Close` hold it as a writer, across the whole teardown, build and install. So a sync either completes on
    the old core before the change starts, or waits and is applied to the new core. With no core running, a sync is
    refused with `Unavailable`; it is never acknowledged.
  - Under that lock the early detach is not what makes user syncs safe. The fork takes it because it matches
    upstream, and because stats, `GetBaseInfo` and the other readers stop seeing a core that is going away.
- `d44ca8e` only changes the helper's signature. Upstream's own `controller/controller_test.go` on `dev` still calls
  the old three-argument form and does not compile, so upstream's test file must not be copied verbatim.
- `#84` also moves the indirect `golang.org/x/crypto`, `golang.org/x/net` and `golang.org/x/text` modules.

## Rejected: `StartOrAttach` and "same config = heartbeat"

Upstream `dev` (`a69d7ed`, then `ca24af0`) replaced the unconditional restart in `Start` with `StartOrAttach`: when a
backend is running and the incoming `Start` has the same backend type, config and `exclude_inbounds`, the node only
refreshes the keep-alive and returns. The `users` field of that `Start` is deliberately ignored; the comment on
`sameBackendConfig` says users "are managed through their own sync RPCs".

The fork does not port this, for these reasons:

1. **Our panel relies on every `Start` carrying the authoritative, complete user set.** The panel's connect path
   (`_connect_single_node_local` in the panel's `app/operation/node.py`) loads the current users of the node's core
   from the database and sends them in `Start`, on first connect, on reconnect and after a panel restart. The fork's
   `Start` (`controller/rpc/base.go`) disconnects any running backend and `StartBackend` builds a new one from
   `Backend.users`. That restart is the moment a node converges to the panel's view.
2. **Porting it would leave disabled, expired and deleted users running.** Any user change the node missed while the
   panel was down, restarting, or unreachable would survive the reconnect, because the reconnect `Start` looks like a
   heartbeat and its user list is thrown away. Nothing in our panel follows `Start` with a full `SyncUsers` to repair
   that.
3. **Adding a full sync after every `Start` removes the only benefit.** On xray, `SyncUsers` goes through
   `applyConfigWithRestart` (`backend/xray/user.go`), so a `Start` plus a full sync restarts the core anyway. The point
   of `StartOrAttach`, not restarting on a panel reconnect, disappears.
4. **It does not fit the fork's extra backends.** `StartBackend` shuts the extra backends down and the panel adds them
   back after `Start`. A heartbeat `Start` that skips `StartBackend` breaks that contract in ways upstream never had to
   consider.
5. Upstream's bridge has a full-sync fence (`full_sync_fence()` and `sync_users_from_source()`) for re-sending an
   authoritative user snapshot. Our bridge fork does not carry it, so nothing would repair the user list that a
   heartbeat `Start` ignored.

What the fork keeps from the same upstream change is the part that is independent of the user list: the watchdog
serialisation (`a69d7ed` watchdog part and `d44ca8e`), the early detach in `Disconnect`, and the `Stop` reply.

Revisit this only if the panel stops relying on `Start` for convergence, for example after the epoch protocol below
lands in the panel and the bridge with a guaranteed full snapshot on every reconnect.

## Ported in part: #105, RoutingService taken, live apply refused

Upstream `25a8d740` (#105, released in `v0.5.5`, `v0.5.6` and `v0.5.7`) makes a changed panel config apply to the running Xray through its
API instead of restarting it. It bundles two independent changes. The fork takes the first and refuses the second.

**Taken: the routing API service is always enabled.** `RoutingService` joins `requiredAPIServices` in
`backend/xray/config.go`. This is not cosmetic in the fork: the fork already exposes six RoutingService RPCs that
upstream v0.5.4 did not have (`ListRoutingRules`, `GetBalancerInfo`, `TestRoute`, `AddRoutingRule`,
`RemoveRoutingRule`, `OverrideBalancerTarget` in `backend/xray/routing.go` and `controller/rpc/routing.go`), and every
one of them failed unless the panel's own config happened to list `routingservice` under `api.services`. Measured on
`f6add707` against the pinned Xray 26.11.9 (`676eaf6`, the binary of the `go.mod` pin) with a panel config that has no
`api` section: `rpc error: code = Unimplemented desc = unknown service xray.app.router.command.RoutingService`.
`TestRoutingServiceServesWithoutAPanelOptIn` and `TestAddAndRemoveRoutingRuleWithoutAPanelOptIn`
(`backend/xray/routing_test.go`) fail that way before the change and pass after it.

**Refused: the live apply** (`backend/xray/live.go`, `live_convert.go`, `live_plan.go`, `backend/xray/api/outbound.go`,
`backend.LiveConfigApplier`, `Core.executable`, `Xray.apiPort`, and the `controller` hook).

1. **It has no caller in the fork.** Upstream calls `ApplyConfigLive` from one place only, `StartOrAttach`. The fork
   does not carry `StartOrAttach`, `sameBackendConfig` or `activeData` — the three names appear in this document and
   nowhere in any `.go` file. `controller/rpc/base.go` `Start` calls `Controller.ReplaceBackend`
   (`controller/lifecycle.go`), which disconnects any running backend and calls `startBackend` unconditionally. A port
   of the xray half alone would add about 650 lines of production code that nothing can reach.
2. **Hooking it into `ReplaceBackend` breaks user convergence or earns nothing.** `ReplaceBackend` is the fork's
   convergence point: `startBackend` rebuilds the backend from `Backend.users`. Skipping that for a live apply leaves
   disabled, expired and deleted users running, which is the first reason the fork refuses `StartOrAttach` above.
   Converging them instead is self-defeating, because on xray `SyncUsers` goes through `applyConfigWithRestart`
   (`backend/xray/user.go`), which restarts the core. `UpdateUsers` does not close the gap: `buildInboundUpdates`
   only touches the users in the list it is given, so a user the panel deleted while it was unreachable is never
   removed.
3. **It would also break the extra-backend contract.** `startBackend` calls `shutdownExtras`, and the panel re-adds
   the extras after `Start`. A live apply that skips `startBackend` leaves them running, and the panel's next
   `AttachBackend` is rejected by `attachPrecheck` with "a %s backend is already running on this node".
4. **It has no rule for a degraded start, and needs one.** After `startCoreWithFilterFallback` strips content-filter
   rules, `x.config` is the stripped config, not the panel's: `TestStartCoreWithFilterFallbackDegradesOnRuleRelatedFailure`
   asserts `contentFilterRuleTags(x.activeConfig())` is empty while the panel config still carries the rule. Upstream's
   `planLiveUpdate` compares that stripped config against a fresh build of the panel's raw config, sees a routing
   change, and plans a `ReplaceRouting` that puts the stripped rules straight back into the running core. When the
   strip was rule-related, `xray convert pb` rejects them again and the apply only costs a pointless restart; when it
   was resource exhaustion — `TestPersistentResourceExhaustionStillStripsFilterRules` strips on `signal: killed`, where
   the rules are valid — the conversion can succeed and the rules reach the live core the node deliberately started
   without. That path was found by reading the code; the OOM was not reproduced.

What the waiver's other objection, tracking live routing-RPC edits, turns out **not** to be is a reason against the
live apply. The fork already loses those edits on every restart, because `restartCoreWithConfig` restarts from
`x.config`, which never recorded them: `TestRestartDropsRulesAddedOverTheRoutingAPI` (`backend/xray/routing_test.go`)
adds a rule over the API, restarts, and finds it gone. A live apply replaces routing only when the panel's routing
changed, so it would preserve more of those edits than a restart does, not fewer. The fork's api-guard rules are not a
problem either: `ApplyConfigLive` builds the candidate through `ApplyAPI`, so the guard rules and the
`PG_NODE_API_GUARD_BLOCK` outbound are in both sides of the comparison and in anything a `ReplaceRouting` would send.

Revisit this together with `StartOrAttach`. The live apply is only worth its code once a config change can reach a
running core at all, which in this fork means after the epoch protocol below gives every reconnect a guaranteed
authoritative user snapshot. A revisit must also add the degraded-start rule of point 4.

## Pending upstream work: PR #78 and `user_sync_epoch`

[PasarGuard/node#78](https://github.com/PasarGuard/node/pull/78), "Harden node lifecycle and API handling", is open and
not merged on `main` or `dev`. It is tracked here and **not ported**. Its main part is a monotonic `user_sync_epoch`
that fences `Start` and every user-sync RPC, so a stale panel or bridge worker cannot overwrite a newer user snapshot.
That is the node half of a fix for the stale-snapshot class of bugs, and it needs bridge 0.10 plus panel support.

Its commits live on the contributor's fork, not on a PasarGuard/node branch or tag, so the drift check does not see
it today. When it is merged, its commits will appear on `dev` and the check will fail until each one is ported or
waived.

Before porting it, all of this has to be true:

1. **Upstream merges it**, or the owner decides to port it from the PR as it stands. The PR's own upstream CI did not
   compile or test it.
2. **The protobuf field numbers are renumbered.** The PR adds `user_sync_epoch_supported = 4` and
   `user_sync_epoch = 5` to `BaseInfoResponse`. The fork already uses 4 (`supported_backends`, repeated string) and 5
   (`filter_rules_stripped`, bool). The fields must move to free numbers, and the bridge fork must use the same
   numbers. `Backend.user_sync_epoch = 6`, `User` 4, `Users` 2 and `UsersChunk` 4 are free in the fork today.
3. **The bridge fork carries the bridge 0.10 client side**: probe the node's epoch floor, obtain a write lease, and
   send the granted epoch in `Start`, `SyncUser`, `SyncUsers` and `SyncUsersChunked`. The panel must allocate and
   persist epochs.
4. **The legacy path is decided.** In the PR, epoch-zero duplicate `Start`s stay keep-alive only, which is the rejected
   `StartOrAttach` behaviour above. Our panel is an epoch-zero client until step 3 ships, so either the legacy path
   keeps the fork's always-restart `Start`, or the node change ships only together with epoch activation.
5. **The rollout order is followed**: deploy the node first without activating positive epochs; drain every legacy
   panel and bridge worker; upgrade the shared store, the bridge and the panel together; only then resume user
   changes. Rolling back the bridge after activation needs a full node restart from an authoritative snapshot.
6. The rest of the PR is weighed separately:
   - fail closed on a missing or zero `API_KEY`: 0.6.21 carries the fork's own fix, not the PR's;
   - watchdog serialisation: taken from `a69d7ed` in 0.6.21;
   - bounded REST and user-sync stream bodies: post-auth only, and REST is unused in production;
   - surfacing a failed xray user removal: the fork already does this, with a session revoke;
   - `Xray.Restart()` under `syncMu`: not in the fork yet.

## Superseded: #86, `Started()` under the core mutex

Upstream `7be885f` (#86, merged into `dev` on 2026-10-04) closes the data race between `Core.Started()` and the
process watcher: `Started()` now takes `c.mu`, reads a `waitDone` channel instead of `ProcessState`, and `Start` and
`Stop` call an unlocked `startedLocked()`.

The fork closed the same race on 2026-09-10 and refuses the lock:

- `9495ea7` first made `Started()` take `c.mu`, as #86 does. `cc27180` replaced that with a lock-free design:
  `Start` and `Stop` publish an immutable `{cmd, waitDone}` snapshot into an `atomic.Pointer[coreState]` under `c.mu`,
  and `Started()` reads the snapshot without any lock. Liveness comes from `waitDone`, which the watcher closes right
  after `cmd.Wait()` returns, never from `ProcessState`.
- `Started()` is called on every REST and gRPC request (middleware), by the health checks and by the panel status
  endpoint. `Stop()` holds `c.mu` across the kill, a wait of up to 5 s on `waitDone`, `killProcessTree` and
  `verifyProcessDead`. With #86 every one of those callers waits behind a stopping core.

What the fork takes from #86 is its tests, which hold for both designs:

- `backend/xray/core_started_test.go` keeps upstream's helper process and both tests. The helper publishes the
  snapshot (`publishStateLocked()`) after it installs the child, because the fork's `Started()` reads only the
  snapshot.
- `TestCoreStartedProcessExit` checks the fork's stronger contract: `Started()` must answer within 2 s while the test
  holds `c.mu`. Upstream checks `startedLocked()` there instead, because its `Started()` would block.
- The `-race` CI step `go test -race ./backend/xray -run '^TestCoreStarted' -count=10` runs in the `test` job of
  `run-tests.yml`, as upstream added it.
- Mutants of `core.go` that the tests kill under `-race`: #86's own design (`Started()` takes `c.mu`): "Started
  blocked while the core mutex was held", 3 of 3 runs; the pre-0.6.6 `ProcessState` read: DATA RACE, 3 of 3 runs; a
  snapshot that ignores `waitDone`: "exited child reports running", 3 of 3 runs.

Other open upstream work that was reviewed:

- PR #86 was merged as `7be885f`; see above.

## Other upstream branches

The drift check reads every PasarGuard/node branch and tag, not only `main` and `dev`. On 2026-10-07 the branches were
as below; on 2026-10-10 only `dev` had moved, to `f72ac0efacdbbfa155a1d491cceb8ce4908eab13` (#99). On 2026-11-02 only
`main`, `dev`, `chunck`, `debug` and `pr-61` exist; the heads of that day are in the table, and the branches deleted
since are marked.

| branch | head | status in the fork |
|---|---|---|
| `main` | `675bdaa24a3a67847f2094e518f1ae4d8460aa01` (`v0.5.6`, 2026-11-02; `e9a9ba286413c404854b80c847b588b620426660`, `v0.5.4`, on 2026-10-10) | `v0.5.4` merged; the `v0.5.5` and `v0.5.6` commits are ported or waived one by one |
| `dev` | `ebb0d02944bdf4f7166819d31466a224f0daf7e2` (2026-11-02; `f72ac0efacdbbfa155a1d491cceb8ce4908eab13` on 2026-10-10; `7be885ff5410ac7fdb92fa21cf7901a416be5f05` on 2026-10-07) | see the table above |
| `api-key` | `11baa23f1caf1173907ba7cb6dc963c5db660bad` (deleted upstream by 2026-11-02) | fully in the fork's history, nothing to list |
| `chunck` | `c194114eb1971d2e252fa1d117d655122c356d35` | `c194114` is a branch-only prototype; upstream squash-merged chunked user sync as `4f8568b` (#23), which the fork has. Superseded, waived |
| `debug` | `8047fad98ec7e9955a405a97bf90a2411d8d6678` | `af0846e` and `8047fad` add diagnostic logging and were never merged upstream. Not applicable, waived |
| `fix/xray-api` | `d09e5064d02555735ee815c8483dc88c42a8f669` (deleted upstream by 2026-11-02) | `2ae8ca9` and `d09e506` are pre-squash commits of `2cecc87` (#31), which the fork has. They were waived as superseded; no upstream ref reaches them any more, so the run of 2026-11-02 matched nothing for them and their waivers were removed |
| `refactor/inbound-map-storage` | `72f7b4f0d0acde96cc642d2dd73defe5540921e6` (deleted upstream by 2026-11-02) | `0c44dc6` and `72f7b4f` are pre-squash commits of `c3f9e61` (#24), which the fork has. Waived as superseded until 2026-11-02, when their waivers were removed for the same reason |
| `pr-61` | `4eb26fbd00387c88a4bcaf5c1d9e9e8dc4604b62` | 15 commits of the open PR #61. Rejected, waived (see below) |
| `masque` | `b7442879ef0f67b692474e0e668d65f29df8de49` (deleted upstream by 2026-11-02) | new on 2026-10-01, a feature branch that was not on `dev`. `243b818` adds a MASQUE proxy type with new panel-node fields in `common/service.proto`; `f0877ce` moves xray-core to the `v26.9.30` prerelease for native MASQUE accounts; `b744287` merges `dev` into it. Upstream squash-merged the branch as `88d5e75db621` (#96, "add Masque proxy support"; its message lists both commits), released it in `v0.5.6` and deleted the branch. The three branch waivers (`pending` until 2026-11-06) matched nothing on 2026-11-02 and were removed; the feature is tracked by the `pending` waiver of `88d5e75` (until 2026-11-20, owned by NODE-SYNC-055, ported with the Xray pin move) |

Of the 44 upstream tags on 2026-11-02, the 42 from `v0.0.1` to `v0.5.4` are in the fork's history. `v0.5.5` and `v0.5.6`
are not merged; their commits are ported or waived one by one.

PR #61, "add MTProto proxy backend via telemt", is open and not merged. It adds `MTPROTO = 2` to `BackendType` and a
telemt-based backend. The fork ran its own mtg-based MTProto backend as `MTPROTO = 4` until 2026-11-10, when the owner
had the feature removed; `MTPROTO = 4` and `Proxy mtproto = 9` are now `reserved` in `common/service.proto` so no later
field reuses them and a node on the previous image stays wire-compatible. The collision that blocks #61 is therefore no
longer a competing backend but the numbers themselves: upstream's `MTPROTO = 2` is the fork's `SING_BOX = 2` and
upstream's `Proxy mtproto = 8` is the fork's `open_vpn = 8`. It stays rejected. Revisit it if upstream merges it.

Open upstream pull requests whose heads live on contributors' forks are not branches of PasarGuard/node, so the check
does not see them. On 2026-09-24 they were:

- #93 (the fork's own contribution);
- #90 (WireGuard interface MTU);
- #86 and #78 (assessed above);
- #64 (WireGuard peers through the Xray user manager);
- #61 (also a branch, above);
- #58 (performance changes);
- #55 (log fan-out).

#90, #64, #58 and #55 are not assessed yet. When any of them is merged, its commits appear on `dev` and the check fails
until they are ported or waived.

## Third-party upstreams

The node image also builds three third-party upstreams. U6 (2026-09-24) found two HIGH Xray fixes that had shipped
upstream months after our pin, and nothing had noticed them. The drift check therefore watches these upstreams too.

### Pins

The script reads every pin from the checked commit, never from a hardcoded value, through the same Dockerfile reader as the xray build (so a declaration on a continuation line or behind a CRLF counts), and the way docker resolves it: from the `ARG` declaration in the stage that builds (`xray-builder` for `XRAY_COMMIT`, `singbox-builder` for the sing-box pins), falling back to a global declaration only when that stage declares the `ARG` without a value. Two declarations with a value in that stage, or two global ones it falls back to, stop the run with exit 2, and so does a Dockerfile in which that stage does not exist the way docker reads it (a continuation line can swallow its `FROM`):

| component | upstream | pin read from | pin on 2026-11-15 | line branch |
|---|---|---|---|---|
| `xray` | XTLS/Xray-core | `Dockerfile` `ARG XRAY_COMMIT` | `d2758a023cd7` (`v26.3.27`), held for the v0.8.25 rollout while `go.mod` stays on `676eaf66f8f0` (`v26.11.9`); see [State on 2026-11-15](#state-on-2026-11-15-the-xray-binary-is-held-on-v26327-for-the-v0825-rollout) | `main` |
| `sing-box` | SagerNet/sing-box | `Dockerfile` `ARG SINGBOX_VERSION`, an upstream tag | `v1.13.21` (`628cb31ffa79`); fork `SINGBOX_COMMIT` `f92b2cdb67bc` | `oldstable` |
| `sing-quic` | SagerNet/sing-quic | the `require` line of the sing-box fork's `go.mod` at `SINGBOX_COMMIT`, fetched from `SINGBOX_REPO` | `v0.6.5` (`d83826c306d7`) | `main` |

Retired on 2026-11-10: `mtg` (9seconds/mtg) was read from the node `go.mod` `require` of
`github.com/9seconds/mtg/v2`. The MTProto backend was removed that day, `go mod tidy` dropped the `require` and the
`replace` of Free-Guy-IR/mtg with it, and `mtg` was removed from the drift check's components, so the node no longer
links or pins mtg.

Two rules keep the pins honest:

- **sing-box.** The fork is a squashed import, so reachability cannot tell which upstream release it is based on.
  `SINGBOX_VERSION` must always name the upstream release the fork's tree is based on.
- **sing-quic.** The sing-box fork `replace`s sing-quic with its `third_party` copy, which makes the `require` line
  inert, so nothing else keeps it honest. When the vendored copy is upgraded, the `require` line must be bumped to the
  same version.
### Rules

For each component the script fetches every upstream branch and tag. It fetches commit objects only
(`--filter=tree:0`), into a temporary bare repository. It then checks three kinds of item.

1. **Advisories.** It checks every published advisory of the repository
   (`GET /repos/<owner>/<repo>/security-advisories?state=published`), plus every reviewed advisory in the GitHub
   Advisory Database for the Go module (`GET /advisories?ecosystem=go&affects=<module>`). Withdrawn advisories are
   skipped.
   - The status is `FIXED` when a commit reachable from the pin names the GHSA id in its message.
   - It is `PORTED` when an `Upstream: <GHSA id>` line names it, or when a ported upstream commit names it in its
     message.
   - It is `WAIVED` when the waiver file lists it, and `UNPORTED` otherwise.

   The same advisory check runs for PasarGuard/node, with the fork's own history as the pin.
2. **Security-looking commits.** This rule covers every non-merge commit that meets all three conditions:
   - it is on the line branch, or on any branch whose tip is newer than the pin commit ("active since the pin");
   - it is not reachable from the pin (or from the fork commit);
   - its message matches one of the patterns below.

   The patterns are case-insensitive extended regular expressions, matched against every line of the subject and the
   body. Such a commit is `PORTED` by an `Upstream:` line, or `WAIVED`, or else `UNPORTED`.
3. **Releases.** This rule covers every tag named `vX.Y.Z`: digits and dots, an optional leading `v`, and no
   pre-release suffix. The tag must be created after the pin commit, and its commit must not be reachable from the pin
   (or the fork commit). Only a waiver on the tag's commit clears it. Moving the pin past it removes it.

"Release" is not defined the same way here and in the panel, and the difference is deliberate. The Releases rule above
drops pre-release tags, as the panel does. The release-scope predicates do not: `node_in_release_scope` and
`tp_in_release_scope` ask only whether any tag contains the commit (`git for-each-ref --contains`), with no version
parsing, so a commit carried only by a `-rc` or `-beta` tag is in release scope here. The panel filters those out
first (`scripts/upstream_inventory.py`, `is_prerelease_tag`, covered by
`test_a_prerelease_tag_keeps_a_commit_held_and_the_final_tag_releases_it` and
`test_a_prerelease_tag_does_not_pull_a_dev_only_commit_into_release_scope`), so there such a commit stays dev-only.
Node is therefore the stricter of the two: it asks for a port or a waiver where the panel would still hold the commit.
Nothing turns on it today, because none of the 45 upstream node tags carries a pre-release suffix, but the two repos
do not mean the same thing by the phrase.

| pattern | meant to catch |
|---|---|
| `GHSA-[[:alnum:]]{4}-`, `CVE-[0-9]{4}-` | advisory references, including advisories that are not published yet |
| `security`, `vulnerab`, `exploit` | explicit security wording |
| `panic`, `crash`, `denial[- ]of[- ]service`, `(^\|[^[:alnum:]])d?dos([^[:alnum:]]\|$)` | remote crashes and DoS |
| `(^\|[^[:alnum:]])races?([^[:alnum:]]\|$)`, `deadlock` | data races and lock-ups |
| `overflow`, `out[- ]of[- ]bounds`, `unbounded\|not bounded`, `untrusted`, `exhaust`, `infinite loop`, `leak` | memory safety and resource exhaustion |
| `bypass` | access-control bypasses |

Why the rules look like this:

- **The QUIC-sniffer advisories are not published.** On 2026-09-24 both advisory APIs answer 404 for
  GHSA-hrp5-2rwj-wvmv, GHSA-xqmr-94vq-cxvx and GHSA-9h6x-9r9m-5qw2. They are visible only in the messages of
  `e5a9fb7` and `8f15190`, and rule 2 catches those.
- **Keywords miss fixes with bland subjects.** `711aea4` (XFF trust) and the grpc bump `cecc88f` match no pattern.
- **Squash merges hide fixes too.** Xray PR #6640 was merged as "Config: Fix some issues", and it surfaced only
  through its branch commit "Fix some other panic". That is why every active branch is scanned, not only the line
  branch.
- **Releases catch what the keywords miss.** Rule 3 forces an explicit decision on every release, so a fix with a bland
  subject still reaches a human through its release.
- **The keyword rule is a tripwire, not an audit.** A pin move still needs a full review of its range, as U6 did.
- **Why the active-branch cut.** A branch whose tip predates the pin cannot hold anything newer than the pin. The cut
  depends only on the pin and the upstream state, so it is deterministic. Moving the pin shrinks it.

### How a port is recognised

- **Commit messages.** An `Upstream: <sha>` line (7 to 40 hex digits, prefix match) or a
  `(cherry picked from commit <sha>)` line in any commit message of the checked history.
- **Patch files.** An `Upstream: <sha or GHSA id>` line in the header of a patch file, meaning the lines before the
  first `diff --git`. Lines inside the diff are ignored. A header counts only for a file that the build really applies:
  - the Makefile must apply `patches/xray-*.patch` on a line that is not a comment, without `--check`, `--stat`,
    `--numstat`, `--summary`, `-R` or `--reverse`, and without ignoring the failure (`|| true`);
  - the patch must be a regular file in the tree; a symlink under `patches/` never counts, because its blob is the
    link text while docker copies the file the link points at;
  - the Dockerfile at the checked commit is read the way BuildKit reads it (a trailing CR stripped from every line,
    continuation lines joined, comment lines dropped), and the xray build is accepted only when the check can follow
    it end to end. This is an allowlist, not a list of known tricks: anything it does not recognise fails closed, and
    the run then prints one line, `upstream-drift: xray: no patch header counts, because the Dockerfile's xray build
    is not one the check can follow: <instruction>`, naming the first instruction it refused. What it accepts:
    - no parser directive before the first instruction, in either form (`# syntax=`, `# escape=` in any case, or
      `// syntax=`); no byte outside printable ASCII and tab anywhere (a BOM, a vertical tab or a no-break space can
      change what BuildKit treats as a comment or a directive); no heredoc on any `RUN`, `COPY` or `ADD`;
    - exactly one stage named `xray-builder`, built on an external image pinned by digest (or `scratch`), never on
      another stage of the file;
    - in that stage only `ARG` (names `TARGET*`, `BUILD*`, `XRAY_*`), one `WORKDIR` before the patches are copied,
      `COPY patches/<name> /patches/<name>`, and shell-form `RUN` without flags. Copy destinations are cleaned the way
      docker cleans them (`//`, `.`, `..`) before they are compared, and any copy onto `/patches` other than such an
      exact self-copy fails closed;
    - each `RUN` is split on its operators outside quotes, `$(...)` substitutions included, and may join commands
      only with `&&` and `|`. Before the first apply it may set up the source, down to the arguments: `git init`
      of `.`, `git remote add origin https://...`, `git fetch` of exactly one `XRAY_COMMIT` reference with only quiet,
      depth and no-tags flags, `git checkout` of `FETCH_HEAD`, and `apk` with plain package names, so the source is
      always the pinned commit; then `git apply --verbose /patches/<name>` exactly, once per patch, reached only through
      `&&`; read-only checks (`grep`, `test`, `true`, also in pipelines; a substitution may run only these and
      `git rev-parse HEAD`); and exactly one `go build` after every apply, with an absolute `-o` path and without
      `-overlay`, `-toolexec`, `-modfile`, `-mod`, `-C` or `-pgo`. Any other command, a redirection, a subshell, a backquote, a `;`, `||` or `&`, a setup command
      after an apply, or any mention of `/patches` outside an exact apply fails closed;
    - outside that stage, the only copy from `xray-builder` is the last stage copying exactly the `go build -o`
      path to `/usr/local/bin/xray`; every other `COPY` of a file named `xray` fails closed, no `RUN` touches
      `bin/xray`, no instruction anywhere names `XRAY_EXECUTABLE_PATH`, the last stage copies no `.env` file and no
      whole directory of the build context (the node loads `.env` from its working directory), and after the xray
      `COPY` the stage only copies files to explicit paths that are neither `/usr/local/bin/xray` nor a directory
      above it, and sets `ENV`, `ENTRYPOINT`, `CMD`, `LABEL`, `EXPOSE`, `USER`, `WORKDIR`, `HEALTHCHECK` or
      `STOPSIGNAL`.
    The real Dockerfile matches this shape. A change to the xray build that the check does not recognise adds an
    `UNPORTED xray build` item that names the refused instruction, and also turns every patch-ported item `UNPORTED`,
    until the Dockerfile is written in this shape or the parser learns the new one. That is the intended direction of
    failure: the run never passes on an xray build it could not follow.
    The check's awk programs use no regular-expression interval such as `{64}`, because mawk 1.3.4 20200120 (the
    awk of Ubuntu 22.04) reads one as plain text and would refuse every digest-pinned builder. A test runs the check
    under an awk that rejects any program with an interval.
  It then counts only for the xray component. A header in a patch that nothing applies, or one that names a node,
  sing-box or sing-quic commit, ports nothing; those components are ported by commit trailers.
- **Carried in 0.6.21.** The Xray patch files and commits of 0.6.21 carry `Upstream:` lines for:
  - `e5a9fb752e0dcc127dd1740316c853571c16052f` and `8f15190c230fe6975c9b18e31316c6bc494f3863`, the QUIC sniffer;
  - `711aea4e34b0a00073d2fea6577f28a5d7c9b5eb`, trusted X-Forwarded-For;
  - `cecc88f43cb12f7ba0517080f3d82daaa07f816a`, grpc 1.83.2, in the header of `xray-grpc-1.83.2.patch`;
  - `8ee131cbbba4e9ed26e62fe3900cb9fdfb06ab89`, the HTTP inbound 1xx panic;
  - `a2cec2e580e8ea1900701b11b425e0351de2ec71`, the DNS panic on a name over 255 bytes;
  - `d878fc83f8be0f56cebbc5fb9a9baf0aa48d9990`, the SS2022 dispatch panic;
  - `0bafca94868a4ec38cd3dba0f2ba7ec6f44bbf18`, the stats `GetOrRegister*` races, as an adapted backport;
  - `24e6f6d5513382d92256a80c5f2e7a6e16e5d6c7`, x/crypto 0.57.0 and x/net 0.59.0. Since 2026-10-10 the trailer is in
    `xray-x-net-0.60.0.patch`, which goes on to x/net 0.60.0 ahead of upstream;
  - `77f98eba0978cbcb425e2f8ec3cec86bd5aa8444` and `eef6e63bc16d6e97fd98178556d49aad7978809a`, the XHTTP client races,
    in the header of `xray-xhttp-client-race.patch`. Their `pending` waivers were removed with the port.
- **What the check shows.**
  - The run of 2026-09-24 marks the six keyword commits among them as `PORTED`: `e5a9fb7`, `8f15190`, `8ee131c`,
    `0bafca9`, `a2cec2e` and `d878fc8`.
  - `711aea4`, `cecc88f` and `24e6f6d` match no keyword. Their trailers document the port, and their releases stay
    waived until the pin moves.
  - If the QUIC-sniffer advisories are published later, they show as `PORTED` automatically, because `e5a9fb7` and
    `8f15190` name them.
  - `598bde7` is not carried: its race is fixed by a fork patch with no `Upstream:` line, see
    [Fork deviations in the Xray build](#fork-deviations-in-the-xray-build).
- **sing-box and sing-quic.** The normal port is a pin move: the fork is rebased on a newer release, and
  `SINGBOX_VERSION` or the `require` line is bumped. The items then become reachable from the pin and disappear. A
  single fix cherry-picked into the fork without a pin move needs an `Upstream:` line in the node commit that moves
  `SINGBOX_COMMIT`.

### State on 2026-09-24

Heads checked:

- PasarGuard/node `dev` `4a9d0cf8bd38d82f391c9152f64dad6eab7ead93` and `main` `e9a9ba286413c404854b80c847b588b620426660`
  (`v0.5.4`). Upstream `dev` moved past `be2c445f7f48` during the day; `4a9d0cf` (#90) is the new commit.
- XTLS/Xray-core `main` `60e2a0c502d3f5f191d71b4343efe09c32338399`, and 56 branches active since the pin.
- SagerNet/sing-box `oldstable` `78d3eeedacdda487eca7f2793e29973cb2f8a86c`, and 8 active branches, including
  `stable` and `testing`.
- SagerNet/sing-quic `main` `6a3a24d65b99587fad1d4cdd567c88f212acdd63` and `dev`.
- 9seconds/mtg `master` `d095108334deb1512f4b7aece588f6e00f5ec428` (equal to the pin), and one PR branch.

**xray**

- Advisories: one, GHSA-5wf9-h793-w73c. It was waived as not applicable on 2026-09-24: a client-side
  `pinnedPeerCertSha256` check that only matters in users' apps. Since 2026-10-27 it is ported:
  `xray-pinned-ca-servername.patch` carries `64fada32b5b9` (see below), and both waivers are removed.
- Security-looking commits: 29.
  - 6 are ported by 0.6.21 patches: `e5a9fb7`, `8f15190`, `8ee131c`, `0bafca9`, `a2cec2e` and `d878fc8`.
  - 9 are pre-squash branch commits, waived as superseded.
  - 8 are waived as pending the v26.9.x pin move: `598bde7` (its race is fixed by the fork patch), `e61eeae`,
    `dbb1ea3` and the client-side dialer fixes.
  - 6 are not applicable: TUN, the client-side pinned-CA check, and fixes to code that only exists after the pin,
    `412898f` among them.
- Releases: `v26.4.13` to `v26.9.9`, waived as `pending: breaking (d7fa207 bans unencrypted outbounds; REALITY
  minimum client changes); planned project with xray-config-kit`.

**sing-box**

- Advisories: GHSA-r5hm-mp3j-285g, fixed in 2023, waived.
- Security-looking commits: 26.
  - 8 on `oldstable`: pending node 0.6.22, which moves the fork to `v1.13.21` with sing-quic `v0.6.5`.
  - 15 on the 1.14 `stable` line and 3 on the newer lines: pending the 1.14 move, or not applicable (client-app
    daemon, macOS, services that 1.13 lacks).
- Releases:
  - `v1.13.15` to `v1.13.21`: pending node 0.6.22;
  - `v1.14.0`, `v1.14.1` and `v1.14.2` (published 2026-09-24): pending a separate 1.14 move. `v1.14.2` adds no
    security-looking commit that is not already waived. Its HTTP proxy inbound panic (`bea01fe`) and HTTP/2 transport
    races (`18b0317`) are server-side code that 1.13 also has, but the node runs only Hysteria2 on sing-box.
    `3f0958b` (read loops spinning on persistent errors) and `afb0b30` (traffic counters on interrupted splice copies)
    match no keyword, and they are to be checked against 1.13 at the 1.14 move.

**sing-quic**

- Advisories: none.
- Security-looking commits: 5, all pending node 0.6.22. They are `2afc335`, the Salamander race (u6-3), plus four
  leak and handshake-bound fixes.
- Releases:
  - `v0.6.3` and `v0.6.5`: pending node 0.6.22;
  - `v0.7.0`: pending with sing-box 1.14.

**mtg**

- The node pins the fork `Free-Guy-IR/mtg` master. The drift check reads upstream `9seconds/mtg`, whose `master`
  carries `d2722ef5` (PR #549, "doctor: validate fronting domain TLS certificate"). It is not reachable from the
  fork pin and its message matches the `expired`/`untrusted` keywords, so it is flagged. It is waived as
  `not-applicable`: it changes only `internal/cli/doctor.go`, the `mtg doctor` self-diagnostic command. The node
  links the mtg library packages (`mtglib`, `network/v2`, `antireplay`, `ipblocklist`, `mtglib/obfuscation`) and
  never builds or runs the `doctor` CLI, so the fronting-domain certificate probe is unreachable at the node's
  runtime.
- No mtg advisory and no mtg release after the pin.

**node**

- `52d5aab` (grpc 1.84.0, #91) was held out of 0.6.21 and waived as `pending` while the Go vulnerability database
  listed released v1.84.0 under GO-2026-6443 (golang/vulndb #6511, #6580). The entry changed on 2026-10-06, and
  `3e35775` ports it on 2026-10-27.
- `be2c445` (#93) and `4a9d0cf` (#90) are ported by `40006fe` and `f9c4f05`. The node section of the run of 2026-09-25 lists
  33 upstream commits outside the target: 7 ported, 1 empty, 25 waived, 0 unported. It also lists 5 fork commits with
  an upstream parent, all allowlisted, and 1 upstream merge with no changes of its own.

### Node state on 2026-10-07

Heads checked with `git ls-remote https://github.com/PasarGuard/node.git` on 2026-10-07:

- `dev` `7be885ff5410ac7fdb92fa21cf7901a416be5f05`, `main` `e9a9ba286413c404854b80c847b588b620426660` (`v0.5.4`, still
  the newest of the 42 tags);
- `api-key` `11baa23f1caf`, `chunck` `c194114eb197`, `debug` `8047fad98ec7`, `fix/xray-api` `d09e5064d025`, `pr-61`
  `4eb26fbd0038`, `refactor/inbound-map-storage` `72f7b4f0d0ac`, all unchanged since 2026-09-30;
- `masque` `b7442879ef0f67b692474e0e668d65f29df8de49`, a new branch.

New upstream commits since 2026-09-24:

- `3a3d5c5` (#95, gopsutil 4.26.9) on `dev`: ported by `53044cc`.
- `7be885f` (#86) on `dev`: tests and CI step ported, the `core.go` change superseded and waived.
- `243b818`, `f0877ce` and the merge `b744287` on `masque`: pending, waived until 2026-11-06.

0.6.21 takes five server-side Xray fixes early as patches. Each fix was written test-first: its test fails on the pin
and passes with the fix. None of them carries a code hunk any more: the `v26.11.9` pin contains every one of these
upstream fixes, so what is left in `patches/` is the regression test alone, and `xray-http-100-continue.patch` is gone
entirely (see "State on 2026-11-10: the Xray pin moves to the `v26.11.9` tag commit").

- `8ee131c`, the HTTP inbound 1xx panic: was `xray-http-100-continue.patch`, verbatim. The patch was deleted in
`5464902a` with the `v26.10.31` pin move, because `8ee131c` is an ancestor of the pin (GitHub compare against
`676eaf66f8f0` on 2026-11-10: 164 ahead, 0 behind). `make test_xray_patches` still runs
`TestReadResponseAndHandle100Continue`, now against upstream's own test in the pinned tree.
- `a2cec2e`, the DNS query panic on a name over 255 bytes: `xray-dns-long-domain.patch`, verbatim.
- `d878fc8`, the SS2022 inbound invalid-destination panic: `xray-ss2022-dispatch.patch`, verbatim.
- `0bafca9`, the stats `GetOrRegister*` races, which cost billed bytes and online-map IPs:
  `xray-stats-register-race.patch`, an adapted backport (see below).
- `598bde7`, the Router API data race: upstream's refactor does not apply to the pin, so `xray-router-race.patch` is
  a fork fix. The commit stays waived as pending for the rest of the refactor.
- `64fada32b5b9`, GHSA-5wf9-h793-w73c (GO-2026-6651), taken on 2026-10-27 as `xray-pinned-ca-servername.patch`.
  A pinned CA with no server name verified the chain with an empty DNSName, so any certificate that CA issued, for
  any host, was accepted. The patch is upstream's three hunks without comments. The Hysteria hunk is adapted to
  the pin, whose client struct also carries `ctx`. Five tests sit in the Xray tree. The pinned-CA test fails on the
  pin (a certificate for another host is accepted) and passes with the patch. The Dockerfile guards the
  verifier check and both dialer call sites. The 10-21 snapshot of prod core 1 has no `pinnedPeerCertSha256` key,
  so the bug was not live there.

On 2026-10-10 the XHTTP client races `77f98eb` and `eef6e63` were taken early too, as
`xray-xhttp-client-race.patch`. They had been waived as pending the v26.9.x pin move, because no production core
dials out over XHTTP. That waiver did not survive CI: since CI runs `make test_xray_patches` with `GOFLAGS=-race`,
upstream's own `TestDialWithRemoteAddr` failed on these races (run 37916395457).

The lower-risk items were checked against the pinned code on 2026-09-24:

- `e61eeae` is pending. It is not a config-time failure only: at the pin, a tunnel inbound that listens on a unix
  socket with no port panics on every accepted connection (`proxy/dokodemo/dokodemo.go:90-91`). The node's own API
  inbound is a TCP loopback tunnel (`backend/xray/config.go:839`), so only a panel-configured unix-socket tunnel inbound
  is exposed. The one-line dokodemo half of the fix applies cleanly if it is wanted earlier.
- `dbb1ea3` is pending. Upstream patches the post-pin `netstack.go`, but the pin has the same send-on-closed-channel
  pattern in `proxy/wireguard/gvisortun/tun.go` (`:164` and `:177`). It needs an xray WireGuard proxy on the gVisor
  netstack that is closed with a packet in flight.
- `412898f` is not applicable. The unlocked `h.dev` check it fixes came with the post-pin refactor `8626311`. At the
  pin, the check runs under `h.wgLock` (`proxy/wireguard/client.go:94-140`).
- `d42c981`, the DomainMatcher race, fixes code that the geodata refactor `82624bc` added after the pin, so it does not
  apply.

### Node state on 2026-10-10

Heads checked with `git ls-remote https://github.com/PasarGuard/node.git` on 2026-10-10 (last at 22:06 UTC):

- `dev` `f72ac0efacdbbfa155a1d491cceb8ce4908eab13`, `main` `e9a9ba286413c404854b80c847b588b620426660` (`v0.5.4`, still the
  newest of the 42 tags);
- `api-key`, `chunck`, `debug`, `fix/xray-api`, `masque`, `pr-61` and `refactor/inbound-map-storage` unchanged since
  2026-10-07.

The one new upstream commit is `f72ac0e` (#99) on `dev`. It is ported:

- **The bug.** A partial sync (`SyncUser`, `UpdateUsers`, chunked updates and `UpdateUsersAndRestart`) only marked as
  touched the users that `normalizeUsers` kept, and that function drops a user with empty `peer_ips` or with no
  WireGuard credentials. The panel sends exactly that shape when a user loses WireGuard access: its serializer
  (`app/node/user.py`) sends `peer_ips` as an empty list when the user has no WireGuard IPs, and partial syncs serialize
  every protocol. The user's peer then stayed on the device and in the peer store until the next `Start` or full sync,
  its freed IP could be given to another user while the old peer still held it, and handing its key to another user in
  the same batch failed the batch with "already assigned to user".
- **The port.** `bbc488e` adds upstream's two tests first; on `8959c50` both fail ("expected exactly one Remove for the
  stale peer, got []" for both shapes, and "already assigned to user"). `cbb63a0` takes upstream's change: every user
  with a non-empty email in the request counts as touched, and only the normalized users become desired peers. The fork
  keeps its own stats flush before a partial sync removes peers, so the removed peer's last traffic is sampled before
  its stats entry is marked deleted.
- **The interleaving test.** `4f0bbc5` adds `TestLosingWireGuardAccessConvergesUnderConcurrentSyncsFullSyncsAndStarts`.
  Eight groups hand their IP from user to user, half of them with the key; the user who loses access is sent with empty
  `peer_ips`, without WireGuard credentials, without proxies, or without the inbound; each change goes out as two
  `SyncUser` calls, one `UpdateUsers` batch, one chunked batch or `UpdateUsersAndRestart`, racing full syncs, restarts,
  stats ticks, readers and a `Start`. A fake device keeps each peer's allowed IPs the way the kernel does. After every
  phase the device and the peer store must hold exactly the desired peers with no IP held twice, removed peers' stats
  must be marked deleted, and every counted byte must be reported once.
  - On the fix's parent it fails in its first round: key handovers are refused, the old users' peers stay, the peer
    store gives each freed IP to two users, a restart hands the IP back to the stale peer, and the removed peers'
    stats stay live. The same on Linux (Go 1.26.6, kernel 5.15).
  - With the fix: 20 runs of the three tests under `-race` on darwin (60 of 60 pass), 10 runs under `-race` on linux
    (30 of 30), and the whole `backend/wireguard` package 3 times under `-race` on both, with no data race.
- **Mutants of the touched set**, each run against the three tests:
  - the touched set built from `normalizedUsers` again: all three fail;
  - only users that carry a WireGuard proxy count as touched: the interleaving test and the removal test ("no
    wireguard" shape) fail, the handover test passes;
  - only users that carry a public key count as touched: the same two fail;
  - users with an empty email count as touched too: all three pass. This mutant is equivalent: the peer store never
    holds a peer with an empty email, because every path that stores peers goes through `normalizeUsers`.
- **Not run here.** The real-kernel tests (`-tags=integration`, `make test-integration-wireguard`) need root and the
  `wireguard` kernel module. The Linux test host has no `wireguard` module loaded, and loading one on that production
  host is not done for a test; the `wireguard-integration` job of `run-tests.yml` runs them on GitHub's runner.
- **Drift check.** `DRIFT_COMPONENTS=node` reports `f72ac0e` as `UNPORTED` on `8959c50` (exit 1) and as `PORTED` on
  `4f0bbc5`, with 0 unported items.

### State on 2026-11-02

The scheduled drift run 41444668606 (job 125274699079) on `main` `b8679894` failed with 12 unported items. A full run of all five sections
on node `0dce28fd` the same day, with a fresh fetch, found 15: three new commits on upstream node `dev`, eleven Xray TUN
inbound commits and the Xray release `v26.10.31`. After the waiver changes below the same run exits 0 with
`upstream-drift: 0 unported items across [node xray sing-box sing-quic mtg]` and prints no stale-waiver note.

Heads checked on 2026-11-02 (the drift check's own fetch, `git ls-remote` and the GitHub releases API):

- PasarGuard/node: `main` `675bdaa24a3a67847f2094e518f1ae4d8460aa01` (`v0.5.6`, the newest of 44 tags and the newest
  GitHub release, published 2026-10-27; `v0.5.5` is `47857d43fe777f30f9ecc5f2ffe4ca0b037507cb`), `dev`
  `ebb0d02944bdf4f7166819d31466a224f0daf7e2`, `chunck` `c194114eb1971d2e252fa1d117d655122c356d35`, `debug`
  `8047fad98ec7e9955a405a97bf90a2411d8d6678`, `pr-61` `4eb26fbd00387c88a4bcaf5c1d9e9e8dc4604b62`. `api-key`, `fix/xray-api`,
  `refactor/inbound-map-storage` and `masque` no longer exist.
- XTLS/Xray-core: `main` `7c8dbcb4bbec7f80d16070069e0b2f7bf3aca62c` and 83 branches active since the pin; the newest
  release is `v26.10.31` `a4a3dff5b20c2faae567b742c172c7b95e75c083`, a final release published 2026-10-31. Upstream
  deleted the tags `v26.9.8` (`37ceb8b`), `v26.10.10` (`701af60`), `v26.10.17` (`92ccc93`) and `v26.10.29` (`0afec66`);
  their commits are in `v26.10.21` and `v26.10.31`, which stay waived.
- SagerNet/sing-box: `oldstable` `78d3eeedacdda487eca7f2793e29973cb2f8a86c` and 8 active branches; `stable`
  `c005f35300ce76427dc285481ec5695f5b179cd2` is `v1.14.4`, the newest final tag.
- SagerNet/sing-quic: `main` `7e0a5869a5f49ed0a685143345dfda0448bbc708`; the newest final tag is `v0.7.1`
  `8601a428f4db7fc011b3656080bf4c428ca62417`.
- 9seconds/mtg: `master` `2026e32e229f88ccb20831edc4874213e42d9e65`; no release after the pin.

Counts of the passing run: node 57 upstream commits outside the target (13 ported, 1 empty, 43 waived), 5 allowed fork
entries and 5 allowed rewritten merges, 1 waived upstream merge; xray 56 security-looking commits and 15 releases;
sing-box 27 and 11; sing-quic 5 and 4; mtg 1 and 0; one xray and one sing-box advisory.

New items and their decisions:

| item | decision | evidence |
|---|---|---|
| node `03f66e9b4817a961d3085134b3e1d532fd57862d` (#122, grpc 1.85.0) and `68e84193ace5216cbe8faf572fa3533402005cb2` (#121, gopsutil 4.26.10) | `pending` until 2026-11-30, held under the release-only rule | dependabot bumps of `go.mod` and `go.sum` only, on `dev` and in no tag. The reason says `dev-only`, so the check turns each one `UNPORTED` the day an upstream tag contains it, and it is then ported. govulncheck v1.8.0 (database of 2026-10-27) lists no grpc or gopsutil id for the node module |
| node `ebb0d02944bdf4f7166819d31466a224f0daf7e2` (WireGuard E2E AppArmor) | `superseded` | the fork fixed the same Ubuntu 26.04 `wg` profile denial in `b8679894` on 2026-10-29 by writing the client key under `/etc/wireguard`; with it the three E2E sync tests pass on ubuntu-latest (job 123832855477, no `Permission denied`). Upstream's other half unloads the `wg` and `wg-quick` AppArmor profiles from `TestMain` and from `make install_wg`; it is not taken, because it weakens the host's confinement and the fork's fix needs none of it |
| Xray `96387150473461be90372fb1a217bbcda3f47b5f`, `6b45eadf45790cd1a656a5156c496f877d4893af`, `c684201cd86db483eef5d9765c39446418d0ec9d`, `2218fec1735ce5bc9af389352e5ac901b0270c65`, `9ffa0f0552bcda4e6b3166282940db83cfde788b`, `2933b0c8d5dbc0b95752f79e73029149b57b6852`, `bb4cd4b6d38101b62ee0b92bfd399b8d99a377b2`, `468f745fc28f61a50ddc7a666b7a1f852a05a2d5` | `not-applicable`, `branch:windows-tun-wfp-all` | the eight commits of branch `windows-tun-wfp-all` (head `9638715`), matched on the word leak in `autoSystemWfpBlockLeak`. Each touches only `proxy/tun` (the Windows WFP filters in `tun_windows*.go`, the option's value parser `wfp_leak.go`, the README) and the TUN config parser `infra/conf/tun.go`, with their tests. The option came after the pin with `1f30491`; at `v26.3.27` `proxy/tun` has no WFP file and neither `infra/conf/tun.go` nor `proxy/tun/config.proto` knows the option. The node image runs Linux and `backend/xray` never emits a tun inbound |
| Xray `6cdd323ad82fe21bb9c1d06e6a5c5f909de2ffaf` (#7288) | `not-applicable` | the same TUN option, merged into `main` and released in `v26.10.31`, so it has no branch scope |
| Xray `967ade1e03f4c9458240a44e6247045da171869b` (#7315) | `not-applicable` | the same TUN option again, more values and always-allowed loopback, DHCP and neighbor discovery; on `main` at 2026-11-02T21:40Z, after main `f2712fdd`'s green drift run, and in no release yet. It touches only `proxy/tun` and one error string in `infra/conf/tun.go` |
| Xray `f2f292c90ce100093cfad5849bafadd49e873d26` and `266df8c6448ba01709be0dae7bb2ede6d258f756` | `superseded`, `branch:windows-tun-wfp-ports` | the two commits of branch `windows-tun-wfp-ports`, squash-merged as `6cdd323`. The tip `266df8c` equals `6cdd323` in every file the branch touches; the one `proxy/tun` difference, `config.pb.go`, comes from `main`'s regeneration `d1140de` and differs the same way between their parents `0afec66` and `316e07a` |
| Xray release `v26.10.31` (`a4a3dff5b20c2faae567b742c172c7b95e75c083`) | taken by the pin move; waiver row closed and removed on 2026-11-10 | 29 non-merge commits after `v26.10.21`; the only security-looking one is `6cdd323`, which keeps its own `not-applicable` row. Its HTTP inbound change `bc7c895` (#7298) edits `proxy/http/server.go`, which the fork no longer patches: `xray-http-100-continue.patch` was deleted with the `v26.10.31` pin move and `bc7c895` is itself an ancestor of the pin (28 ahead, 0 behind). The pin is now `v26.11.9` (`676eaf66f8f0`), which contains `a4a3dff5b20c` (GitHub compare on 2026-11-10: 24 ahead, 0 behind), so by the Releases rule ("Moving the pin past it removes it") the drift check no longer reports the release and the row waived nothing (see "State on 2026-11-10: the Xray pin moves to the `v26.11.9` tag commit") |

Waivers removed because the run matched nothing for them (the check's own instruction):

- node `2ae8ca9`, `d09e506` (`fix/xray-api`), `0c44dc6`, `72f7b4f` (`refactor/inbound-map-storage`) and `243b818`,
  `f0877ce`, `b744287` (`masque`): their branches were deleted and no upstream ref reaches them (checked with
  `git for-each-ref --contains` against every fetched head and tag). The masque work is tracked by `88d5e75`, above.
- node `3a3d5c5` and `f72ac0e`: the check marks both `PORTED` by the trailers of `53044cc` and of `bbc488e` and
  `cbb63a0`, so their `pending` waivers were no longer needed.
- node `24e2b12` (#55) and `a3d2d2f` (#101): the check marks both `PORTED` by the cherry-pick trailers of `38744465`
  and `3998a572` on main, so their `pending` waivers were no longer needed (2026-11-04). On the same day the `v0.5.6`
  version bump `675bdaa` moved from `pending` to `not-applicable`, like `47857d4` and `739eab9`, to match the panel's
  `upstream-forks/node.md`.
- Xray `37ceb8b`, `701af60` and `92ccc93`: release waivers of the tags `v26.9.8`, `v26.10.10` and `v26.10.17`, which
  upstream deleted. Their commits are in `v26.10.21` and `v26.10.31`. The fixes their reasons named keep their own
  waivers: `7da5dae`, `eddad37`, `00cde72` and `ac5d8a8`.
- Xray `b291961` (`privateip`) and `72b4d0c` (`limit-geodata-downloader`, "pb bypass"): both branches were deleted.
  The `infra/conf/xray.go` hunk of `b291961` is the same as that of `43c29f8` (#7249), and the `app/geodata` checks of
  `72b4d0c` are carried by `48f62b8` (#7267); both are on `main` and in `v26.10.31`, whose waiver names them. Neither
  is reachable at the pin: `requiresTransportSecurity` came with `d7fa207`, and `app/geodata` and
  `infra/conf/geodata.go` do not exist in `v26.3.27`. That closes the reachability question that NODE-MISC-UPX held
  them for.

Pending waivers that fall due soon (none is extended here; the one later date move, the #58 fold of 2026-11-03, is
named in its entry):

- 2026-11-06: the three `masque` waivers, removed above, so nothing falls due that day.
- 2026-11-08: eight node `v0.5.5` items, `47857d4` (the version bump), `24e2b12`, `bb40094`, `8ad52fe`,
  `d309483`, `1549c96`, `bd745b5` and `d359a8f`, owned by NODE-SYNC-055. `946ab6a` (#114) and `71466f2` (#113, ported
  by `c2ed9854`, pushed to main on 2026-11-03 in `26bba5a8`) are ported by commits whose `Upstream:` trailer names
  them, so their waivers are gone.
- 2026-11-10: node `a3d2d2f` (NODE-WG) and Xray `8d0a7cf` (the SS2022 races on branch `ss2022`, a decision owed by
  NODE-MISC-UPX).
- 2026-11-20: node `e03754d` (#64, NODE-WG), which also carries the xray WireGuard parts of `33ab5fb` (#58): the
  Wireguard peers case of the config snapshot, and the wg inbound, `wireguardUser` and peer assertions of
  `TestToBytesWritesSyncedClientsAndPeers` and `TestToBytesWritesEmptyListsWithoutUsers`. They rewrite the WireGuard
  peer serialisation that #64 adds and the fork does not have, so they go in with the #64 port. The rest of #58 is
  ported by `797adcf0` (the config snapshot serialisation), `9c99b8a1` (`TestToBytesConcurrentCalls` and
  `TestToBytesWhileCloning`), `83932cb0` (`counterDelta` and the xray log scanner buffer pool, RED `f7891b13`) and
  `0687f7e3` (the other seven tests of upstream `config_tobytes_test.go`).
  `TestSnapshotInboundCopiesEveryExportedField` is ported against the fork's `(*Inbound).snapshotLocked`, which
  copies the exported `Inbound` fields by hand as upstream's `snapshotInboundForSerialization` does, and fails when
  one copy is dropped. On 2026-11-03 the main session folded the separate `33ab5fb` waiver (NODE-LEAD, due
  2026-11-10) into the `e03754d` one, so these WireGuard parts are now due on 2026-11-20; the commit that removed
  that waiver carries `33ab5fb`'s `Upstream:` line, and the drift check counts #58 as ported.

### State on 2026-11-03: the sing-box pin moves to v1.13.21

The Dockerfile's `singbox-builder` stage moves from `SINGBOX_COMMIT` `4a87f503d6c1279a81c8c0ec7eb6a8ff1c7af44c`
(`SINGBOX_BRANCH` `v1.13.14-hotreload`, 2026-09-14) to `3f35dc15e0b408aa75343944a984a0c295b562d4`, the head of
Free-Guy-IR/sing-box `main` on 2026-11-03: 37 commits ahead of the old pin and 0 behind it. `SINGBOX_VERSION` moves
from `v1.13.14` to `v1.13.21`: the fork has no tags, and its commit `f533a6ba6` imports upstream `v1.13.21`
(`628cb31ffa79cffffd34c2f9cde6cae044e4fc12`), so the variable names that upstream tag as the rule above requires. The
fork's `go.mod` now requires sing-quic `v0.6.5` (`38ed9a3f2`), the version its `third_party` copy carries.

What the move brings to the image:

- sing-quic Hysteria2 fixes taken into the fork's `third_party` copy: client handshake hang and dead connection leak
  (`8522d2ab2`), server handshake not bounded (`8c28cd5c8`), dead connection leak (`bb472a10f`), Salamander key race
  (`fc9108ed5`), UDP sessions not closed on connection close (`cd90536b0`), and the vectorised Salamander write
  (`216f614ea`, upstream sing-quic `88be83fe62a55baa4277ea3f6862c5f92daff9dc`).
- sing-quic `e702a73535d54797eac67075f1464bb4c4e7a9f3` (fork `cabf51734`, with its bounds tests in `6edbfc24f`): before
  it, an authenticated Hysteria2 client could crash the server with a crafted request.
- Hysteria2 authentication published once, atomically, per session (`f493fd0dc`), and an authentication registered
  before a removal can miss it (`d21dff6cd`).
- The protocol input validation fixes of upstream sing-box `52f9bad034d291fc16869a396bf812508d50ecd6` (1.14 line,
  ported to 1.13 as `a930417d2`), sing-vmess `9b95ab8`, sing-shadowsocks, sing-shadowsocks2 and sing-shadowtls, and the
  fork's dependency raise of x/net, x/crypto, x/text and grpc past their reachable advisories (`18a8e225b`).
  `52f9bad0` is a partial port, although `d189e942` names it in an `Upstream:` line: `a930417d2` carries only its
  sing-box source hunks, and the library halves of the same fix, SagerNet/sing `8d939df03478` (`common/domain/matcher.go`),
  sing-mux `caf09fe32475` (`brutal.go`, `h2mux.go`, `protocol.go`) and sing-tun `0bdadeb4c934` (`flow_*.go`,
  `stack_*.go`, `ping/ping.go`), are missing from the image: the fork's `go.mod` at `3f35dc15e0b4` takes sing
  `v0.8.14`, sing-mux `v0.3.5` and sing-tun `v0.8.15` from the module proxy with no `replace`, and each of the three
  commits is ahead of that tag (GitHub compare, 2026-11-03). The drift check does not watch these three repositories,
  so this entry is their record: NODE-LEAD owns them, to be taken with the next sing-box pin move and no later than
  2026-11-20 (finding F-VSB-1). NODE-VERIFY judged from their file lists and the production config (one Hysteria2
  inbound, one direct outbound) that none of the three is on a path the node reaches; no live config dump was checked.

Evidence for the move:

- The fork tree at `3f35dc15e0b4` builds with the image's tags for linux/amd64, linux/arm64 and darwin/arm64 with Go
  1.26.10, and `sing-box version` reports `v1.13.21`, revision `3f35dc15e0b4`.
- `make build_singbox` builds the pin the way the Dockerfile does, from the Dockerfile's own `ARG` values. The `test`
  job of `run-tests.yml` now builds it and runs the live Hysteria2 tests against it under the race detector:
  `TestLiveSmoke_SingBoxProcessStartsAndReportsStats`, `TestAnEmptyHysteria2PasswordIsNeverAccepted` and
  `TestSharedHysteria2PasswordBillsTheSameUserEveryTime`. The job fails when any of them does not pass, so a skip
  cannot pass for a run. Before this change no CI job had a sing-box binary, and every live test skipped.
- On Linux (the omnidev host, the same test binary) the three pass with the new pin. On macOS the two Hysteria2 tests
  pass with the whole `backend/singbox` package under `-race`.
- Three other live tests, `TestLiveSmoke_ConcurrentSyncUserCoalescesIntoOneRestart`,
  `TestQueueUser_TightSequentialCallsCoalesceIntoOneRestart` and `TestSyncUser_UnchangedUserSetSkipsRestart`, fail
  the same way with the old pin `4a87f503d6c1` and with the new one: they look for the user in the generated config
  file or for a new file mtime, while a hot-reloaded user change goes through the clash API and never rewrites the
  file. They are Linux-only and had never run in CI. They are tracked as finding F-R5-SB-1 and are not part of the CI
  step until they are rewritten for the hot-reload path.
- F-R5-SB-1 is known test debt that predates the move, owned by NODE-LEAD. Evidence: NODE-VERIFY ran the three on
  Linux (omnidev) with one test binary against both pins, `3f35dc15` and `4a87f503`, and all three fail on both. The
  normalised failure lines of the two runs are identical apart from the version and goroutine count lines of the
  passing smoke test; the first two fail at their `expected generated config to contain ... user` assertions, and the
  third (`TestSyncUser_UnchangedUserSetSkipsRestart`) measures restarts by the config file's mtime, which the
  hot-reload path does not change (verdict `node-sbpin-nodeverify.md`, check 4). CI does not run them:
  `backend/singbox/coalesce_test.go` is `//go:build linux`, the live step's `-run` pattern names only the three
  Hysteria2 tests, and the race step of the same job (`go test -race ./controller/... ./backend/...`) sets no
  `SINGBOX_SMOKE_BINARY` and has no `/usr/local/bin/sing-box`, so `discoverSingBoxBinary` skips them there; no other
  workflow runs `backend/singbox`. They stay unchanged until NODE-LEAD rewrites them to check the users the core
  reports through the clash API instead of the config file.

Drift check on the moved pin (all five sections, a fresh fetch on 2026-11-03): sing-box has 16 security-looking
commits and 5 releases after `v1.13.21`, sing-quic 0 and 2 after `v0.6.5`, all waived, 0 unported. The 24 waivers
that named sing-box commits up to `v1.13.21` and sing-quic commits up to `v0.6.5` matched nothing and are removed:
sing-box `6766b17`, `bd602b6`, `f260e77`, `d763884`, `890544e`, `ee808c4`, `7067276`, `0f17638`, `63d4cdf`,
`c639c27`, `d5c6c6a`, `3708fa1`, `17ec3c7`, `45ca32d`, `b5ebaa1`, `56f91df` (`v1.13.20`) and `628cb31`
(`v1.13.21`); sing-quic `b767090`, `35e2070`, `9bc0c88`, `8cdd427`, `2afc335`, `39c8586` and `d83826c` (`v0.6.5`).
The same run found the new mtg release `v2.3.0`, which is recorded in its own commit.

### mtg v2.3.0 commits in the pin

Historical, as of 2026-11-03. The MTProto backend and the mtg dependency were removed on 2026-11-10; the paths under
`backend/mtproto` named below no longer exist and the node no longer links or pins mtg.

The node took mtg through the `replace` of `github.com/9seconds/mtg/v2` to Free-Guy-IR/mtg main
`1563871b36dd518970490c8d018bdd2325d75e31`. `950d39a9` moved the pin to `7f8c04762e3b` (upstream release `v2.3.0`
merged with the fork's fixes); `1563871b36dd` is its one child on Free-Guy-IR/mtg main, which rejects a connection whose
remote address has no TCP IP instead of panicking. Every upstream
commit below is on 9seconds/mtg and is an ancestor of that pin (GitHub compare of the commit against the pin: ahead,
behind 0, checked on 2026-11-03). None needs a node-side port: the node links the pinned packages directly.

| Upstream 9seconds/mtg commit | Change | In the fork pin | How it reaches the node |
|---|---|---|---|
| `e660dc1c22ed4d74e643fad93dd2853fed9a80b7` | do not stop accepting connections on transient errors (`mtglib/accept.go`, `mtglib/proxy.go`, plus `internal/utils` and `internal/cli`) | ancestor of `1563871b36dd` (pin ahead 89, behind 0) | `mtglib.Proxy.Serve`, which `backend/mtproto/supervise.go` `serveOnce` calls on every instance's listener; the `internal/` parts are mtg CLI code the node does not link |
| `7931f81468868a6f5c543e5914d4c7020f8d470f` | retry accept(2) errors of the accepted connection on Linux (`mtglib/accept.go`, `mtglib/accept_errno_linux.go`) | ancestor of `1563871b36dd` (ahead 85, behind 0) | the same `mtglib.Proxy.Serve` accept loop, in the Linux build of the node |
| `7d0e7d40c2bf6af6c5174a52347c01b04c95607c` | log connections dropped because socket options cannot be set (`internal/cli/run_proxy.go`, `internal/logthrottle`, `internal/utils/net_listener.go`) | ancestor of `1563871b36dd` (ahead 87, behind 0) | not linked: the node builds its listeners with `net.ListenTCP` in `backend/mtproto`, not with mtg's `internal/utils` listener; carried in the pin only |
| `0df3d4d4227713e78b1538581a7b68f479ec9f4b` | an ordinary stop is not an accept-loop failure (`internal/cli/run_proxy.go`) | ancestor of `1563871b36dd` (ahead 88, behind 0) | not linked: mtg CLI only; the node's own stop and accept-loop supervision is `backend/mtproto/supervise.go` |
| `27246c2a7e431b7d63ac0749fd1575a84e68c6b0` | preserve the v2 network constructor signature (`network/v2/network.go`) | ancestor of `1563871b36dd` (ahead 71, behind 0) | `network/v2`: `buildNetwork` in `backend/mtproto/mtproto.go` calls `networkv2.NewWithTCPNotSentLowat` with `DefaultTCPNotSentLowat` (`950d39a9`) |
| `63049fa39c43cac9059343f8840fc75b4f9edd62` | preserve the sign of Telegram DC ids (`mtglib/obfuscation/handshake_frame.go`, `mtglib/proxy.go`) | ancestor of `1563871b36dd` (ahead 89, behind 0) | the `mtglib` handshake on every stream; behaviour change recorded in `950d39a9`: a dd (plain) media request for DC -N reaches Telegram as -N, so one node must pass a real-traffic media check through a dd link before the fleet rollout |

### State on 2026-11-03: the sing-box pin moves to `899005e1b8bf`

`SINGBOX_COMMIT` moves from `3f35dc15e0b408aa75343944a984a0c295b562d4` to
`899005e1b8bf093c6bc9dd83dd8e147f6b02609b`, the head of Free-Guy-IR/sing-box `main` on 2026-11-03: 9 commits ahead of
the old pin and 0 behind it (GitHub compare). `SINGBOX_VERSION` stays `v1.13.21`, and the fork's `go.mod` is unchanged,
so sing-quic stays `v0.6.5`.

- The 9 commits touch only `third_party/sing-vmess/vless`. Fork `c0ff5ba0281c` is a verbatim port of upstream
  SagerNet/sing-vmess `a0c58542bd9d99b00ea0c3cfacce6f03cf8a4017` ("Fix vision close after direct write",
  `vless/vision.go`, +12 -4): after a direct write, `VisionConn.Close` now closes the underlying `netConn` too. The
  other 8 add `vision_close_test.go`, `vision_close_fill_unix_test.go` and `vision_close_fill_other_test.go`, which
  cover Close after a direct write and Close with a write stuck on a real connection.
- CI on the fork for `899005e1b8bf`: Fork Verify run `41631171010` and Fork Vulncheck run `41631171118`, both
  `completed`/`success`.
- The node commit that moves the pin carries `Upstream: a0c58542bd9d99b00ea0c3cfacce6f03cf8a4017`. The drift check
  does not watch sing-vmess, so that line and this entry are its record.
- F-VSB-1 is not fixed by this move: the fork's `go.mod` at `899005e1b8bf` still takes sing `v0.8.14`, sing-mux
  `v0.3.5` and sing-tun `v0.8.15` from the module proxy with no `replace`. It stays open, owned by NODE-LEAD, due
  2026-11-20.

### State on 2026-11-03: the sing-box pin moves to `5a7c1f1a31cd`

`SINGBOX_COMMIT` moves from `899005e1b8bf093c6bc9dd83dd8e147f6b02609b` to
`5a7c1f1a31cd11998ad249f00216f3a7add47d2b`, the head of Free-Guy-IR/sing-box `main` on 2026-11-03: 11 commits ahead of
the old pin and 0 behind it (GitHub compare). `SINGBOX_VERSION` stays `v1.13.21`. The only `go.mod` change is the
`require` label of sing-vmess, from `v0.2.8-0.20250909125414-3aed155119a1` to `v0.2.9-0.20261019223527-a0c58542bd9d`;
the `replace` to `./third_party/sing-vmess` is unchanged, so the build still uses the vendored copy, and sing-quic stays
`v0.6.5`.

- The 11 commits touch only `third_party/sing-vmess` and `go.mod`; no Hysteria2 or sing-quic file changes. Three are
  verbatim ports of upstream SagerNet/sing-vmess, line for line identical to the upstream patches:
  - `16c45bead5fd` is `40a1d62fd3a9377f7aeb9e819f7ee316b36e88c8` ("Fix reshaping buffer maybe too long in vision",
    `vless/constant.go`, +10 -4): `reshapeBuffer` now splits a padded vision write into pieces under the 8171 byte
    limit in a loop, instead of one split that could leave a piece too long for the 16-bit padding length.
  - `b6e03b6ee27b` is `2a5002728353ef1a75f3695516ecf6eb45a63ffc` ("Skip empty chunk write", `chunk_length_aead.go`
    and `chunk_length_stream.go`, +7 each): an empty `Write` or `WriteBuffer` on a VMess chunk writer is a no-op
    instead of a zero-length chunk, which the peer reads as end of stream.
  - `6335d5d0f70e` is `31ec11e8790c48a4bf11711806a61e929ee6b89d` ("Add reader overhead", `protocol.go`, `client.go`,
    `service.go`, `packetaddr/conn.go`): VMess client and server conns and packetaddr conns report `ReaderOverhead`,
    which sing `v0.8.14` adds to the read buffer size in `ReadWaitOptions` when the MTU is above 0.
- `b7153ab31d77` changes the sing-vmess `require` label above. With these three and the earlier ports of `9b95ab8` and
  `a0c58542bd9d`, the vendored copy holds all 5 upstream commits after `3aed155119a1` up to `a0c58542bd9d` (GitHub
  compare).
- The other 7 add fork tests: `vless/vision_reshape_test.go`, `chunk_length_empty_test.go`,
  `reader_overhead_test.go` and `packetaddr/conn_test.go`.
- CI on the fork for `5a7c1f1a31cd`: Fork Verify run `41653553453` and Fork Vulncheck run `41653553556`, both
  `completed`/`success`.
- The node commit that moves the pin carries an `Upstream:` line for each of the three ports. The drift check does not
  watch sing-vmess, so those lines and this entry are their record.
- F-VSB-1 is not fixed by this move: the fork's `go.mod` at `5a7c1f1a31cd` still takes sing `v0.8.14`, sing-mux
  `v0.3.5` and sing-tun `v0.8.15` from the module proxy with no `replace`. It stays open, owned by NODE-LEAD, due
  2026-11-20.

### State on 2026-11-10: the Xray pin moves to the `v26.11.9` tag commit

- The Xray pin was `v26.11.9` (`676eaf66f8f05d4d558ee7a74b4736623d3feeb9`), the release tag commit itself, until the
  binary was held on `v26.3.27` on 2026-11-15 (see [State on 2026-11-15](#state-on-2026-11-15-the-xray-binary-is-held-on-v26327-for-the-v0825-rollout))
- Upstream released `v26.11.9` on 2026-11-09 at `676eaf66f8f0`, which is also the head of XTLS/Xray-core `main`. The
  drift check reported the release and its TUN IPv6 commit `2d287bbdee1e` (#7341) as `UNPORTED`; `git for-each-ref
  --contains 2d287bbdee1e refs/tags/` answers `v26.11.9`, so both are released items and the pin move ports them.
- `git rev-list --count 556767e40baa..676eaf66f8f0` is 20. The previous pin `556767e40baa` sat 4 `main` commits past
  `v26.10.31` only to hold `golang.org/x/net` `v0.62.0`; `v26.11.9` still requires `golang.org/x/net v0.62.0`,
  `golang.org/x/crypto v0.58.0`, `google.golang.org/grpc v1.85.0` and `golang.org/x/text v0.43.0`, so every
  Dockerfile floor assertion holds unchanged and the pin is back on a tag commit.
- All 17 `patches/xray-*.patch` apply to `676eaf66f8f0` in the Dockerfile's order, and
  `scripts/xray_guard_replay.py` reports `BASELINE ok: every patch applies, every guard passes and ./main builds for
  linux/amd64`, then removes each of the 19 non-test file diffs one at a time with 0 uncaught.
- Artifact proof, not pin-file proof: `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-s -w
  -buildid=" -o xray ./main` on the patched tree, then `go version -m xray`, prints
  `mod github.com/xtls/xray-core v0.0.0-20261109052709-676eaf66f8f0+dirty` with
  `build vcs.revision=676eaf66f8f05d4d558ee7a74b4736623d3feeb9` and `build vcs.modified=true`.
- `core/core.go` at the tag declares `Version_x 26`, `Version_y 11`, `Version_z 9`, so `xray version` in the image
  prints `26.11.9` and `ARG XRAY_VERSION` names the version the binary really is.
- `go.mod` moves with the binary, to `github.com/xtls/xray-core v1.260327.1-0.20261109052709-676eaf66f8f0`, which
  also moves `github.com/refraction-networking/utls` to `v1.8.3-0.20261108164504-a13c59ffe98b` and
  `github.com/xtls/reality` to `v0.0.0-20261108101329-4bb46b2afd8b`, drops `github.com/andybalholm/brotli` and adds
  `github.com/molecule-man/go-brrr`. `go build ./...` and `go vet ./...` pass on the moved module.
- `make install_xray` downloads the `v26.11.9` release binary, which is the tag commit and therefore the same commit
  the image builds, but without the patches. It installs a local development binary and is not what the image ships.
- The geo-assets stage no longer takes `geoip.dat` and `geosite.dat` from the `v26.10.31` release zip, which ships
  the lite files. It downloads Loyalsoldier/v2ray-rules-dat `202610202206` and checks each file by sha256 (`bb40094`,
  ported). `make install_xray` runs `install_geofiles` and `check_geofiles` with the same pins, read from the Dockerfile.
- `scripts/xray_pin_label.sh` fails CI when this `Xray pin` line does not name the Dockerfile `ARG XRAY_VERSION` and
  the full `ARG XRAY_COMMIT`, either as the tag commit itself or as the tag plus N `main` commits. It fetches both
  commits from XTLS/Xray-core and checks the tag sha, that the build commit descends from the tag, and that N is
  `git rev-list --count` between them. It also refuses a second `ARG XRAY_VERSION` or `ARG XRAY_COMMIT` line.
- Two Xray release waivers were closed as satisfied and removed from `.github/upstream-waivers.txt`, because the pin
  now contains both and the Releases rule says moving the pin past a release removes it. GitHub compare against
  `676eaf66f8f0` on 2026-11-10: `v26.10.21` (`1b1647cd9ddf`) 53 ahead, 0 behind; `v26.10.31` (`a4a3dff5b20c`) 24
  ahead, 0 behind. Everything those two rows carried is accounted for: `6cdd323` keeps its own `not-applicable` row,
  and `0afec66`, `bc7c895`, `061c2df`, `43c29f8` and `48f62b8` are all ancestors of the pin (34, 28, 58, 43 and 42
  ahead, 0 behind), so the pin takes them. The two commits of the branches upstream deleted, `b291961` (`privateip`)
  and `72b4d0c` (`limit-geodata-downloader`), are still not in the pin (diverged, 2 and 5 behind) and are reachable
  from no upstream ref any more, so the check cannot see them; the hunks they carried arrive with `43c29f8` (#7249)
  and `48f62b8` (#7267), which the pin has.
- The waiver file's pin references were moved off the retired `556767e40baa` onto `676eaf66f8f0`, and the two
  containment claims they rest on were re-measured on the new pin: it still contains `345c76f` (233 ahead, 0 behind)
  and still does not contain `3af7f252b0d5` (diverged, 172 ahead, 1 behind), so both rows keep their verdicts.

### State on 2026-11-10: node v0.5.7, and the waiver cliff on 2026-11-21

Upstream node heads resolved with `git ls-remote` rather than a fetch, because `git fetch upstream --tags` refuses
`v0.0.5` to `v0.5.3` with "would clobber existing tag": the fork reused those tag names on its own line.

- Upstream `main` `739eab94a9343d9f0035baf7162796844109f4c4`, which is `v0.5.7`, the newest of 45 tags; `dev`
`9ccd2638c7feb65e62c5350fba38b94809554b50`.
- `v0.5.7` itself is tracked: its release commit only sets `controller.NodeVersion` to `0.5.7`, so it is waived
`not-applicable`, and every change it contains is tracked commit by commit. The fork runs its own line,
`NodeVersion` in `controller/controller.go`, pinned by `controller/base_info_test.go`, and makes no
upstream version claim. It was `0.6.23` when this section was written and is `0.6.24` after the cliff pass below.
- The gate is green today. The run on this commit reports `0 unported items across [node xray sing-box sing-quic]`.
- The gate goes red on 2026-11-21, and that is measured, not predicted. `DRIFT_TODAY=2026-11-21 bash
scripts/upstream_drift.sh` over all four components, with a live fetch, exits 1 with `16 unported items across
[node xray sing-box sing-quic]`: 2 on node, 12 on sing-box, 2 on sing-quic, 0 on xray. 30 waivers carry
`until:2026-11-20` and 2 carry `until:2026-11-30`.
- The two node items are genuinely owed, not bookkeeping. `e03754dec4fc` (#64, WireGuard peers through Xray's
inbound `UserManager`, 21 files, 1106 insertions) and `25a8d7405142` (#105, applying routing and outbound changes
without restarting Xray, 16 files, 1149 insertions) both turn `UNPORTED` the day their waiver expires. Neither was
ported in that pass. They need a port or a fresh decision before 2026-11-21; until then the ledger states the date
rather than letting them expire unannounced. `25a8d7405142` was settled later the same day: its waiver row is gone and
it is ported in part, with the live-apply half refused
(see [Ported in part: #105](#ported-in-part-105-routingservice-taken-live-apply-refused)).
- The `8d0a7cf856fa` waiver was removed. It scoped the SS2022 inbound races to upstream branch `ss2022`, a branch
upstream has since deleted, so the commit is reachable from no upstream ref and the check reported `note: waiver
8d0a7cf856fa18da240f0eb913c1fd0237afba82 matches nothing this run checked; remove it`. Its `until:` was 2026-11-10,
so it would have expired the next day while waiving nothing. If upstream re-lands that work it arrives on a new ref
and the check raises it again.
- The check still asks for 61 further waiver rows to be removed, each with the same `matches nothing this run
checked` note, down from 64 before the three rows closed in this pass. They are not all dead: the note means
the row matched nothing *this run*, which also covers a component or an advisory the run did not reach. Each needs
its own decision and none is touched here.

### govulncheck on the patched Xray build

govulncheck v1.8.0 was run with `GOOS=linux` on `./main/...` of the pinned v26.3.27, with every 0.6.21 patch applied
(the patches as of node commit `d18d291`), on 2026-09-24.

- Before the 0.6.21 bumps, six ids were symbol-reachable: GO-2026-6443, GO-2026-6348 and GO-2026-6061 in grpc
  1.79.3, GO-2026-5970 in x/text, and GO-2026-5026 and GO-2026-4918 in x/net. `xray-grpc-1.83.2.patch` clears all
  six.
- GO-2026-6354 and GO-2026-6355 (x/crypto/ssh, fixed in 0.56.0) were module-level only. `xray-x-net-0.59.0.patch`
  takes upstream `24e6f6d`'s x/crypto 0.57.0 and clears them.
- On 2026-10-10 (database of 2026-10-08), the same run with that patch and Go 1.26.6 found 12 symbol-reachable ids:
  GO-2026-6617, 6612, 6611, 6610 and 6603 in x/net 0.59.0 and the standard library, and 6613, 6609, 6608, 6607, 6605,
  6600 and 6599 in the standard library. `4f358c2` renames the patch to `xray-x-net-0.60.0.patch` and moves Xray to
  x/net 0.60.0, and the builder image moves to Go 1.26.9. With both, the run finds none at symbol or package level.
- Two ids are still listed at module level. Neither has a symbol-level or a package-level result:

| id | module | fixed version | state |
|---|---|---|---|
| GO-2026-5932 | `golang.org/x/crypto`, package `openpgp` | none: the package is unmaintained | not reachable per the govulncheck call graph on the patched build tree at node `d18d291` (2026-09-24): no package in the build imports `x/crypto/openpgp`. There is no fix to take |
| GO-2026-5841 | `github.com/klauspost/compress` v1.17.4 (indirect), package `s2` | v1.18.7 | not reachable per the govulncheck call graph on the patched build tree at node `d18d291` (2026-09-24): no package in the build imports `s2`. Upstream Xray `main` (`60e2a0c`) still requires v1.17.4, so there is no upstream bump to take. Gone since 2026-11-22: `xray-zstd-brotli-cert-decompression.patch` moves compress to v1.20.2 |

- These are recorded here because `.github/upstream-waivers.txt` accepts only a 40-hex commit sha or a GHSA id, and the
  drift check matches only Xray's own advisories, not dependency advisories. A GO- id in the waiver file would be
  refused or reported as matching nothing.
- The final gate re-runs govulncheck and prints this list.
- GO-2026-6278 (gorilla/websocket client masks from `math/rand`) was symbol-reachable in the node module and in
  the Xray binary on 2026-11-28. The node `go.mod` and `xray-gorilla-websocket-mask-key.patch` move both to the
  fixed pseudo-version; see
  [State on 2026-11-28](#state-on-2026-11-28-go-2026-6278-in-the-node-and-the-xray-build).

### State on 2026-11-15: the sing-box pin moves to `f92b2cdb67bc`

`SINGBOX_COMMIT` moves from `dbd00be874a06d9870b2602dd92885367384c779` to
`f92b2cdb67bcb5e14b3b404f6fc5e43286c2688d`: 5 commits ahead of the old pin and 0 behind it (GitHub compare).
`SINGBOX_VERSION` stays `v1.13.21`, and the fork's `go.mod` keeps sing-quic `v0.6.5`.

- Outside the separate `test` module and `.github`, the 5 commits change only the root `go.mod`, `go.sum` and the
  test file `protocol/tuic/hotreload_attribution_test.go`. The `go.mod` change is two lines:
  `github.com/andybalholm/brotli` `v1.1.0` to `v1.2.7` (GO-2026-6888, fixed in `v1.2.7`) and
  `github.com/klauspost/compress` `v1.18.0` to `v1.20.2` (GO-2026-6865, fixed in `v1.20.2`).
- govulncheck `v1.8.0` built with go1.27.4, source mode on `./cmd/sing-box` with `GOOS=linux GOARCH=amd64
  CGO_ENABLED=0` and the image's tags `with_quic,with_utls,with_clash_api,with_v2ray_api,http2legacy`: at
  `dbd00be874a0` it reports GO-2026-6888 (brotli `v1.1.0`) and GO-2026-6865 (klauspost/compress `v1.18.0`) as called
  and exits 3; at `f92b2cdb67bc` it reports no vulnerabilities and exits 0.
- `scripts/singbox_http2_guard.sh` with the same tags and go1.27.4 passes on `f92b2cdb67bc`: x/net `v0.60.0` compiles
  its own `server.go`, `transport.go` and `frame.go`, and the three early-reset and CONTINUATION tests pass.
- CI on the fork for `f92b2cdb67bc`: Fork Verify run `43626442978` and Fork Vulncheck run `43626442903`, both
  `completed`/`success`. The fork's `main` is now `97f04d3843c9`, one commit later, which changes only
  `.github/workflows/fork-vulncheck.yml`: a matrix entry that scans the node image's build (Go 1.27.4, the tags above).
  Its run `43628221391` passed all three jobs, including that entry.
- `transport/v2raygrpclite/conn.go` and `transport/v2rayhttp/conn.go` are identical at both pins, so the reason of the
  `18b0317` waiver still holds and now names `f92b2cdb67bc`.
- F-VSB-1 is not touched by this move: the fork's `go.mod` at `f92b2cdb67bc` still takes sing `v0.8.14`, sing-mux
  `v0.3.5` and sing-tun `v0.8.15` from the module proxy with no `replace`.

### State on 2026-11-15: the Xray binary is held on `v26.3.27` for the v0.8.25 rollout

- Xray pin: `v26.3.27` (`d2758a023cd7f4174a5a5fa4ff66e487d4342ba0`), the release tag commit itself
- The v0.8.25 image builds the Xray binary from `d2758a023cd7` again. This is an owner-approved hold: `v26.11.9` refuses
  the production chain links, which are VLESS outbounds without TLS or VLESS encryption. The refusal is upstream
  `d7fa2076` (#6303). Its `validateOutboundTransportSecurity` in `infra/conf/xray.go` fails the outbound's `Build` with
  "vless without TLS or other encryption is prohibited unless the server address is a private IP or domain". At
  `676eaf66f8f0` the check reads no option and no environment variable; only stream security, VLESS encryption or a
  private address passes it. `git tag --contains d7fa2076` starts at `v26.7.11`, a GitHub pre-release, and `v26.10.21`,
  the first final release after `v26.3.27`, carries it too. The hold ends once the chain links are encrypted (an owner
  item), and the `v26.11.9` line comes back in a later image.
- Checked on 2026-11-15 with the real binaries (darwin/arm64, go1.27.4), not with the production config: a socks inbound
  and one VLESS outbound to `203.0.113.10:443` with `"security": "none"` and `"encryption": "none"`. `xray run -test`
  exits 0 (`Configuration OK.`) on this image's patched `v26.3.27` build, and exits 23 with the error above on a stock
  `v26.11.9` build. With the address `10.20.30.40` it exits 0 on `v26.11.9` as well. That the production chain links are
  refused is the rollout's own observation and is not re-run here.
- Only the `xray-builder` stage moves. Its `ARG XRAY_COMMIT`, its patch `COPY` lines and its apply and guard chain are
  those of v0.8.22 (`e4b18be7`), with two of main's Xray fixes kept:
  - `xray-commander-message-size.patch` keeps the fix of `a9bf8fda` (only `grpc.MaxRecvMsgSize`, no
    `grpc.MaxSendMsgSize`), regenerated against `d2758a023cd7`, and the stage keeps main's
    `! grep -q "MaxSendMsgSize"` check. `patches/commander_message_size_test.go` passes on it.
  - `xray-udp-conn-cancel-race.patch` stays, because the race is in `v26.3.27` too. On v0.8.22's patch chain,
    `TestUDPConnCancelIsPublishedUnderTheWorkerLockBeforeCleanClosesIt` fails under `-race` without the fix (the
    `conn.cancel = cancel` write in `udpWorker.callback` races the read in `udpConn.Close`, which `clean` calls) and
    passes `-race -count=3` with it. The patch is regenerated against that chain and applied last, as on main.
  - `xray-grpc-1.83.2.patch`, `xray-http-100-continue.patch`, `xray-ss2022-singbridge-close-race.patch` and
    `xray-x-net-0.60.0.patch`, which the `v26.10.31` move dropped, are back. The 14 patches that move rebased are back at
    their v0.8.22 content, and `xray-validator-credential-owner.patch` is the same in both. The singbridge close-race
    deviation that [Fork deviations in the Xray build](#fork-deviations-in-the-xray-build) records as retired at the
    `v26.10.31` move is in force again while the hold lasts.
  - The stage still builds on main's `golang:1.27.4-alpine` digest, not on v0.8.22's `golang:1.26.10`, and
    `ARG XRAY_VERSION` is `v26.3.27`. The builder, singbox-builder, geo-assets, filter-assets and final stages are main's.
- `go.mod` and `go.sum` are not touched. The node agent still compiles against
  `github.com/xtls/xray-core v1.260327.1-0.20261109052709-676eaf66f8f0`, because `backend/xray` imports `proxy/masque`
  and the 26.11.9 WireGuard peer fields, so in this image the agent and the binary are on different Xray lines.
  `d2758a023cd7` has no `proxy/masque`, and its WireGuard `Server` has no `AddUser` or `RemoveUser` (they came with
  `345c76f`, #6360, first in the `v26.6.27` pre-release). MASQUE inbounds and WireGuard peers managed through the inbound
  user manager therefore need the `v26.11.9` binary.
- Artifact proof: `make build_xray` applies every patch with no offset, and `go version -m` on the binary prints
  `mod github.com/xtls/xray-core v0.0.0-20260327174540-d2758a023cd7+dirty`,
  `build vcs.revision=d2758a023cd7f4174a5a5fa4ff66e487d4342ba0` and `build vcs.modified=true`, built with go1.27.4.
  `xray version` prints `Xray 26.3.27`. The tags `v26.3.27` and `v1.260327.0` (the Go module tag) both point at
  `d2758a023cd7`. A linux/amd64 build with the Dockerfile's flags prints the same `mod` and `vcs.revision` lines.
- `make test_xray_patches` names the 26.3.27 tests again (the singbridge close-race tests,
  `TestInvalidDestinationIsRejectedWithoutPanic` and v0.8.22's WireGuard close tests), plus main's UDP cancel race
  test. `go test -list` finds every name in the patched tree, and all 21 lines pass with `GOFLAGS=-race` (go1.27.4,
  darwin/arm64).
- `scripts/xray_guard_replay.py` prints `BASELINE ok: every patch applies, every guard passes and ./main builds for
  linux/amd64` and catches all 67 non-test file diffs (seven `XRAY_GUARD_ONLY` batches, 0 uncaught). The shipped-patches
  case in `scripts/test_xray_guard_replay.py` now describes this patch set, which parks no test file.
- `scripts/toolchain_floor.sh` exits 0. The binary's `golang.org/x/net` is `v0.60.0` by patch order, at the floor.
- govulncheck `v1.8.0` built with go1.27.4 (database of 2026-11-11), source mode on `./main/...` with `GOOS=linux
  GOARCH=amd64 CGO_ENABLED=0`, finds two symbol-reachable ids in the patched `v26.3.27` tree: GO-2026-6888
  (`github.com/andybalholm/brotli` `v1.0.6`, fixed in `v1.2.7`, reached through `utls.UConn.Handshake`) and
  GO-2026-6865 (`github.com/klauspost/compress` `v1.17.4`, fixed in `v1.20.2`). In main's patched `v26.11.9` tree it
  finds GO-2026-6865 alone (`v1.20.1`). The hold brings GO-2026-6888 back into the Xray binary, and neither binary is
  free of GO-2026-6865. The govulncheck CI job scans the node module, not the Xray binary, so CI sees neither. This
  image does not change it; it is an open decision for the rollout. Closed on 2026-11-22: the held build now takes
  brotli `v1.2.7` and klauspost/compress `v1.20.2`, and CI scans the Xray binary; see
  [State on 2026-11-22](#state-on-2026-11-22-security-fixes-in-the-held-xray-build).
- Drift: with the pin at `d2758a023cd7` the xray section reports the 16 releases from `v26.4.13` to `v26.11.9` and five
  security-looking commits as unported. The 19 rows v0.8.22 had for them are back, rewritten as `rejected` with the
  hold's reason, and `598bde74` (the Router API race, which `patches/xray-router-race.patch` fixes in the binary) as
  `superseded`. v0.8.22's reasons were `pending ... until:2026-11-20` and named a pin move that has since happened and
  been undone; kept as they were, they would expire on 2026-11-21 while the hold lasts. `676eaf66f8f0` (`v26.11.9`) is
  added as `rejected`, and its TUN commit `2d287bbdee1e` (#7341, only `proxy/tun/README.md` and
  `proxy/tun/tun_windows.go`, which is `//go:build windows`) as `not-applicable`. `13188021` and `f0877ce6` now name the
  pins this image has. Moving the pin back to `v26.11.9` removes these rows again. Each component run on its own on
  2026-11-15 reports `0 unported items` for `xray`, `node`, `sing-box` and `sing-quic`.
- `NodeVersion` is `0.6.25`, pinned by `TestNodeVersionIsPinned`.

### State on 2026-11-22: security fixes in the held Xray build

The pin stays `d2758a023cd7` (`v26.3.27`). Seven patches are added, all checked on a darwin/arm64 host with go1.27.4
and, where a network is involved, on 127.0.0.1 only:

| patch | source | what it fixes | red before, green after |
|---|---|---|---|
| `xray-zstd-brotli-cert-decompression.patch` | fork (go.mod/go.sum) | brotli `v1.0.6` to `v1.2.7` (GO-2026-6888) and klauspost/compress `v1.17.4` to `v1.20.2` (GO-2026-6865), used only by utls `decompressCert` | govulncheck below; through `zstd.NewReader` and `Read`, klauspost's own regression input panics `v1.17.4` in the decoder goroutine (`index out of range [33077] with length 32768`) and is refused by `v1.20.2`; the brotli allocation was not reproduced |
| `xray-listener-mptcp-off.patch` | upstream `6ea0ab5` (#7291), comment lines left out | Go 1.24+ makes TCP listeners MPTCP by default; listeners are plain TCP unless `tcpMptcp` is set | Go level only: built from a go 1.27.3 module, `ListenConfig.MultipathTCP()` is true by default and false with `GODEBUG=multipathtcp=0`; the Linux `SO_PROTOCOL` test runs in CI, not on this host |
| `xray-upgrade-handshake-deadline.patch` | upstream `c320e89` (#6463), comment line left out | the HTTPUpgrade request read had no deadline and no size limit, and the accept loop stopped on the first error | a half-sent request stays open past 9 s and a 16 KiB header gets `101` before; closed after 4 s and refused after, an 8 KiB header still upgrades |
| `xray-udp-dispatcher-closed-race.patch` | upstream `b1905088` (#7411) | data race on `connEntry.closed` between the timer and the dispatch path | `DATA RACE` under `-race` before, clean `-count=3` after |
| `xray-xhttp-upload-queue.patch` | upstream `f496437` (#6372), comment left out | the 31st packet-up POST to a session nobody reads blocked `Push` while holding the mutex `Close` needs, so the session was never freed | on a real server the 31st POST to a fresh session gets no answer in 45 s before and `500` after 30 s, when the reaper closes the session; the XHTTP lab is byte-exact before and after |
| `xray-freedom-local-host.patch` | fork | user inbounds reached loopback ports through names that resolve to 127.0.0.1 | see [the deviation](#fork-deviation-freedom-refuses-the-local-host-for-user-inbounds-patchesxray-freedom-local-hostpatch) |
| `xray-zz-reality-e1986a4d31ca.patch` | fork (go.mod/go.sum) | REALITY's target probe sliced past a cut post-handshake record and the panic took xray down | an xray REALITY inbound whose target cuts that record exits with `slice bounds out of range [450:116]` within 7 s before and stays up after |

- **Order.** The dependency patches apply last: `xray-zstd-brotli-cert-decompression.patch` after the grpc and x-net
  patches whose go.mod and go.sum it extends, and the REALITY patch after it, on its go.sum lines. Both names sort
  last, so `make build_xray`'s glob applies the 28 patches in the Dockerfile's order, with no offset.
- **Dependency floors.** After `go build` the xray-builder stage reads the build info in `/out/xray`, the `dep` lines
  `go version -m` prints, with `grep -a`: the build fails unless a brotli line at `v1.2.7` or later and a compress line
  at `v1.20.2` or later exist and every `dep` line of either module is at or above its floor. The drift check and the
  toolchain floor accept only `grep`, `test`, `git apply` and `go build` in that stage, which is why the check reads
  the binary with `grep` rather than running `go version -m`. `scripts/xray_guard_replay.py` runs the same checks on
  the binary it builds, so `make test_xray_guards` exercises them in CI.
- **CI scans the Xray binary.** A step of the govulncheck job builds Xray with `make build_xray
  XRAY_LDFLAGS=-buildid=`, scans it with `govulncheck -mode=binary` and runs `scripts/govulncheck_gate.py` on the
  result with its own, empty waiver file `.github/govulncheck-xray-waivers.txt`. The scanned build keeps its symbol
  table: govulncheck v1.8.0 cannot read symbols from a `-s -w` binary and then reports every vulnerable symbol of
  every module version in the build info, which flags x/net html (GO-2026-6860, GO-2026-6866) and x/crypto openpgp
  (GO-2026-5932), packages the binary does not contain. The gate now reads `scan_mode` and wants the binary progress
  message for a binary scan. On a copy of the tree without the brotli/compress patch the step fails with GO-2026-6888
  and GO-2026-6865 called; at the head of this work it passes with those three ids module-level only.
- **GODEBUG.** The final stage sets `ENV GODEBUG=multipathtcp=0`, which also covers the agent's own gRPC listener and
  sing-box: the agent starts Xray with `os.Environ()` and sing-box with no environment of its own, so both inherit it.
  `scripts/toolchain_floor.sh` allows exactly that line in the final stage.
- **Drift.** Three upstream `main` commits after `v26.11.9` appeared after the 2026-11-15 run: `b1905088` is ported
  above, `02cf0f60` (compress `v1.20.4` for CVE-2026-116591, which is GO-2026-6865) is waived as superseded by the
  brotli/compress patch, and `82b5b76b` (XMC finalmask, absent at the pin) as not-applicable. `xray`, `node`,
  `sing-box` and `sing-quic` each report 0 unported items.
- **Labs.** XHTTP: real xray server and client, TLS h2 packet-up, TLS h2 stream-up and HTTP/1.1 packet-up, each with
  3 sequential and 3 parallel 8 MiB uploads and downloads checked by SHA-256, 36 of 36 byte-exact with and without
  the upload-queue patch, xmux carrying the 24 TLS sessions over 6 connections in both. REALITY: with a local TLS 1.3
  target the handshake works and an unauthenticated client gets the target's certificate; with a local proxy to
  `www.cloudflare.com:443` that cuts the first record after the client's ChangeCipherSpec, the old REALITY panics
  and the new one does not. `xray run -test` exits 0 on the rendered 2026-11-11 snapshots of cores 1, 16 and 17.
- **Not covered.** No Linux host was used, so the MPTCP listener test and an `ss -HlM` count of MPTCP listeners run
  only in CI or on a lab Linux host; nothing was tried on a production host. The REALITY crypto/tls fixes that need
  REALITY `3c98159` or later, and with it Xray `0f127f9`, stay out while the hold lasts.

### State on 2026-11-28: GO-2026-6278 in the node and the Xray build

The vulnerability database last modified GO-2026-6278 on 2026-11-23. The govulncheck job of run `46173803375`
(2026-11-28, branch `ci-v0826-billing`) fails on it, and the same scan of `main` (`92a8aa57afcf`, v0.8.25) fails
locally the same way.

**GO-2026-6278 (GHSA-w67g-5rqw-f597).** gorilla/websocket draws client frame masks from `math/rand`. Affected are
versions below v1.5.1 and from v1.5.3 below `v1.5.4-0.20240701034025-d67f41855da4`; no gorilla tag after v1.5.3
exists, so the fix is that pseudo-version, the one the database names. Upstream Xray `v26.11.9` and `main`
(`ded8443fee25`) still require v1.5.3.

- The node module required v1.5.3 through xray-core. govulncheck v1.8.0 reported 10 call paths, each through an
  interface or function-value call (`io.Reader`, `io.Writer`, `io.Closer`, `http.Handler`, a `browser_dialer` init
  closure) that the static call graph resolves to gorilla or to xray-core's websocket transport, for example
  `Xray.GetOutboundsLatency` -> `cnc.Connection.Close` -> `websocket.connection.Close` -> `Conn.WriteControl`.
  `go.mod` now requires the fixed pseudo-version. The Xray binary the image builds failed the same id at 24 call paths
  in `make build_xray` plus `govulncheck -mode=binary`, a step CI never reached because the module step failed first;
  `xray-gorilla-websocket-mask-key.patch` moves it too (see [the
  deviation](#fork-deviation-gorillawebsocket-d67f41855da4-in-the-xray-build-patchesxray-gorilla-websocket-mask-keypatch)).
  Both scans now report it nowhere, and `scripts/govulncheck_gate.py` passes with empty waiver files.
- **Who masks.** Only a websocket client masks. A temporary test, run with `-coverpkg=github.com/gorilla/websocket`,
  called the real `Xray.GetOutboundsLatency` while a real Xray child, the v1.5.3 build, probed a vless+ws outbound
  through its observatory: the child sent masked client frames to a capture server, and `newMaskKey` ran 0 times in
  the node process. In the same test binary a control test that dials with gorilla's `Dialer` ran it once. The node
  reads latency from the child's `/debug/vars` over HTTP and never dials a websocket itself; the Xray child masks for
  every ws outbound, observatory probes included.
- **How weak the masks were.** The masks of the v1.5.3 build's first client frames, captured over three separate runs:
  with `GODEBUG=randautoseed=0` the first mask was `76090e70` in every run, and the next two were `020bb56c` and
  `0ca3d3af` in both runs that captured them, so they come from `math/rand`; with the image's own
  `GODEBUG=multipathtcp=0` different masks every run, because go1.27.4 serves unseeded `math/rand` from the runtime's
  ChaCha8 generator. The fixed build gives different masks every run in both settings. The image sets no other GODEBUG
  and `scripts/toolchain_floor.sh` refuses one, so the shipped masks were not reproducible from outside; the defect
  was real code, its practical reach was small.
- **Nothing breaks.** On both builds the Xray websocket transport tests pass under `-race` (6 of 6, the fork's three
  included), and two real Xray 26.3.27 processes carry 20 parallel vless+ws streams of 256 KiB each, echoed intact.
  One visible change: a request to the ws path with `Connection: Upgrade` but no `websocket` token in `Upgrade`
  gets 426 with `Upgrade: websocket` instead of 400; a plain request without the upgrade token still gets 400.
  Upstream's `TestTLSOverWebSocket` scenario fails on both builds, because `xray-freedom-local-host.patch` refuses the
  scenario's 127.0.0.1 target from a vmess inbound. `make test_xray_guards` with `XRAY_GUARD_ONLY` set to the new
  patch's two diffs: the baseline passes, dropping the go.mod diff is caught by the chain and dropping the go.sum diff
  by the build. CI runs the full replay.

### State on 2026-11-28: the drift items of 2026-11-24

The scheduled drift run on `main` (`92a8aa57afcf`, v0.8.25) has been red since 2026-11-24. Run `46147135863` of
2026-11-28 lists 19 unported items and no node commit among them; a local run on `92a8aa5` the same day lists the same
19. Every item is decided in `.github/upstream-waivers.txt`:

| item | verdict |
|---|---|
| Xray `862e59a2f2f8` (#7482, TUN files and `wfp_leak.go` renamed) | `pending` until 2026-12-12: on Xray `main` only, in no tag; held under the release-only rule, and its waiver says unreleased, so it turns `UNPORTED` the day a release carries it. Expected verdict `not-applicable`: TUN code the pin does not have |
| Xray `dfad7776ee00` (`SECURITY.md` exceptions) | `pending` until 2026-12-12, on the same terms; no code |
| sing-box `060f54a9a57c`, `298d6b7e3652`, `97f996fac099` | `not-applicable`: cronet-go (naive outbound), DHCP DNS and Snell are not in the build; `go list -deps ./cmd/sing-box` at `f92b2cdb67bc` with `SINGBOX_TAGS` for linux/amd64 lists no cronet, dhcp or snell package |
| sing-box `3b4ea5cc8349`, `ef3c5a4f0a4d`, `9e27f3413b08` | `not-applicable`: the code they change (`store_darwin.go`, the interface-follow listener, the direct outbound's own `ping.NewPort`) is not in the 1.13 build; its ICMP flows go through sing-tun v0.8.15's 1024-entry, timed `DirectRouteMapping` |
| sing-box `e012b572121c` | `superseded`: it only moves x/crypto, x/mod, x/net, x/text and x/tools, and the fork already requires newer versions of all five |
| sing-box `b3548ad89d35`, `ef408a1e10bd`, `c95deb2ee86d`, `f0fbf236f83e` | `pending` until 2026-12-10 with the 1.14 move: the pre-fix code ships, and only panel-supplied config (a tproxy inbound, a vless or trojan outbound with TLS disabled, `rule_set` rules) reaches it |
| sing-box `fde8bf924955`, and `474aa5b5` re-decided | `pending` until 2026-12-10 with the 1.14 move: bbolt runs only for `experimental.cache_file`; the node does not set it, but `backend/singbox` passes a panel-supplied one through, and on 2026-11-29 a node-rendered config made the fork build create and open `cache.db`. Only a `cache.db` damaged on disk reaches the fixed code, found by reading the code and not reproduced |
| sing-box `bb9fdd5cf158`, `f1a71152bad4`, `f6b7c85ca215` | `pending` until 2026-12-10 with the 1.14 move, and reachable through inbound types `backend/singbox` manages, found by reading the code and not reproduced: the legacy `RoutePacketConnection` of the shadowsocks inbound leaves a goroutine blocked after a routing error; `bufio.CachedConn` can release its buffer under a racing Read, and is made by trojan only on its fallback path and for mux streams with buffered bytes, by tuic for streams with buffered request bytes and by the router only for sniffed buffers, so hysteria2 reaches it only through a `sniff` rule action; UDP-over-TCP does not release payload buffers on non-vectorised connections, on the server side of the vless, vmess, tuic, shadowsocks, anytls, mixed, naive, http and socks inbounds and on the client side of the shadowsocks, socks, anytls and tuic outbounds |
| sing-box `v1.14.5` (`a6844a780ba1`), `v1.14.6` (`a713aee3058f`) | `pending` until 2026-12-10: the 1.14 line, and not a legal target, because both require sing-quic `v0.7.2-0.20261126024618-6fa4bb84d0bd`, a commit in no sing-quic release (newest `v0.7.1`) |

- All 15 sing-box commits are in the tags `v1.14.5` and `v1.14.6` of 2026-11-27, so none of them is unreleased.
  `oldstable` has no release after `v1.13.21`, so there is no 1.13 release to move to.
- **Port first.** `bb9fdd5c` changes only sing-box's `route/route.go`; a port is a Free-Guy-IR/sing-box commit and a
  `SINGBOX_COMMIT` move whose node commit carries the `Upstream:` line. The `f1a71152` and `f6b7c85c` fixes live in
  sagernet/sing (`dcc5d99d7554`, `88ca72637655`), which no sing tag contains, so porting them means carrying sing in
  the fork. Either is due before a sing-box node with a shadowsocks, trojan, tuic, vless or vmess inbound is turned on
  ahead of the 1.14 move.
- The rest of the two releases rides on their release rows: `b384461e` (shadowsocks users misattributed after user
  updates) is already handled by the fork's `inbounduser.Identity`, the Hysteria2 and QUIC changes only move sing-quic
  to 0.7.2 pseudo-versions and sagernet/quic-go to `v0.61.0-sing-box-mod` builds, `9766191e` touches only
  sing-shadowsocks2's client side, and v1.14.6's `5c03f548` bounds the http and mixed inbound headers, which the node
  does not manage (the ground of `bea01fe8`).
- The run's notes about 34 waivers that match nothing were left alone; they do not change the exit code.
- **Corrected on 2026-11-29 after review.** `fde8bf92` was first waived `not-applicable` on the ground of `474aa5b5`,
  that the node never sets `experimental.cache_file`. The node does not set it, but `backend/singbox` keeps a
  panel-supplied `experimental` block and only overwrites `v2ray_api` and `clash_api` in it, and the fork build then
  creates and opens `cache.db`: a temporary test rendered a config with `cache_file` enabled through `NewConfig`,
  `ApplyAPI` and `ToBytes`, the key survived, and the `f92b2cdb67bc` binary made a 65536-byte `cache.db` from it.
  Both rows are `pending` now. The reach paths of `f1a71152` and `f6b7c85c` were narrowed and widened to what the
  code shows; their verdicts did not change.

### Not covered

- **SagerNet/sing, sing-vmess, grpc-go and other Go dependencies.** The sing-box fork vendors or requires them. The
  govulncheck CI job scans the node module and, since 2026-11-22, the Xray binary, but not sing-box, so it does not
  cover them. On 2026-10-10, govulncheck v1.8.0 with
  Go 1.26.9 on `./cmd/sing-box` at `SINGBOX_COMMIT` `4a87f50`, with the image's build tags, found no standard library
  id. It found 20 symbol-reachable ids in x/net 0.50.0, x/crypto 0.48.0 (ssh), x/text 0.34.0 and grpc 1.79.1. The
  node binds the sing-box gRPC and clash APIs to 127.0.0.1 and serves Hysteria2 over QUIC, so their HTTP/2 server paths
  are reachable only from the host itself. Moving the sing-box fork's dependencies is a separate, open decision.
- **Open pull requests on contributors' forks** (listed above).
- **Pre-release tags** (alpha, beta, rc). Their commits are covered by rule 2 on the active branches.
- **Alpine packages.** Since 0.6.21 the alpine and golang base images are pinned by digest, and the geo data comes from
  the v26.3.27 release zip with sha256 checks in the Dockerfile (U6 u6-6). The apk packages installed on top of the
  base still float.

## Fork deviations in the Xray build

The xray-builder stage of the Dockerfile applies every `patches/xray-*.patch` and greps the result after each one, so
a patch that is missing, reordered or edited down fails the image build. `make test_xray_guards` proves that the
guards cover every fix: it runs the stage's apply-and-guard chain on the pinned commit, then drops the diff of one
non-test file from one patch at a time and requires the chain or the linux/amd64 build to fail. On 2026-09-30 all 55
removals fail; before the guards for `sessionrevoke/config.proto`, `sessionrevoke/operation.go`, `singbridge/pipe.go`,
`shadowsocks_2022/outbound.go` and `wireguard/bind.go` were added, those five applied, passed every guard and built
(r2-B review). On 2026-10-11, at node `125a51e`, all 56 removals fail; the 56th is the `packet.go` diff of
`xray-ss2022-singbridge-close-race.patch`.
A rename that parks a test file under a name Go never builds, such as `headers_test.go` to
`headers_test.go.upstream`, is a test-file diff too: the replay does not drop it. Dropping both such renames of
`xray-xff-trusted-header.patch` leaves the linux/amd64 `./main` binary byte-identical (sha256 checked on 2026-11-07),
and `go test` of the two packages, which `make test_xray_patches` runs, then fails to compile on redeclared test
functions. At the `v26.10.31` pin all 19 removals fail. On 2026-11-22, at the held `v26.3.27` pin with 28 patches, all
76 removals fail, and the baseline also runs the Dockerfile's checks on the built binary's dependency floors.

Every `go test` line of `make test_xray_patches` states its own race mode: `-race` with `CGO_ENABLED=1`, or
`-race=false`. CI runs the target as `CGO_ENABLED=1 GOFLAGS=-race make test_xray_patches`. A `-race` or `-race=false`
on the command line wins over `GOFLAGS`, so CI and a plain local run use the same mode on every line, and `GOFLAGS`
cannot switch a line's mode without anyone noticing. Only the two router stall tests,
`TestAddingALargeDomainRuleDoesNotStallRoutePicking` and `TestRemovingAWebhookRuleDoesNotStallRoutePicking`, run with
`-race=false`. They bound route-pick latency (200 ms and 500 ms), and those bounds were set without the race
detector. The router's race freedom is covered by the `-race` line for `TestRuleAndBalancerUpdatesRaceWithRoutePicking`
and `TestConcurrentRuleWritersLoseNoUpdateWhileRoutesArePicked`.

### FORK DEVIATION: trusted forwarder CIDRs and the trusted header's own value (patches/xray-xff-trusted-header.patch)

- **Builds on:** upstream 711aea4e34b0a00073d2fea6577f28a5d7c9b5eb (#6309), carried as patches/xray-trusted-xff.patch. The new patch applies after it in lexical order (Makefile glob and Dockerfile).
- **Upstream behaviour (711aea4):** when a header named in `streamSettings.sockopt.trustedXForwardedFor` is present, WebSocket, HTTPUpgrade, XHTTP (splithttp) and gRPC (Tun/TunMulti) take the client address from the FIRST `X-Forwarded-For` entry. The trusted header only gates that choice. Cloudflare appends to a client-sent `X-Forwarded-For`, so behind CF the first entry stays client-controlled. Anyone can also send the trusted header straight to the port.
- **Pinned v26.3.27 without any XFF patch:** `sockopt.trustedXForwardedFor` is already parsed (infra/conf/transport_internet.go:1079, config.proto field 23). With the list empty, the websocket, httpupgrade and splithttp hubs honour `X-Forwarded-For` unconditionally (websocket/hub.go:68-78). gRPC honours `x-real-ip` metadata with no setting at all.
- **Fork behaviour (this patch):**
  - A header is trusted only when BOTH conditions hold: (a) `sockopt.trustedXForwardedFor` names a header that is present, and (b) the environment variable `XRAY_TRUSTED_FORWARDER_CIDRS` is set and the TCP peer IP is inside one of its CIDRs. IPv4-mapped IPv6 peers are unmapped first.
  - With the variable unset or empty, no header is trusted, even when `trustedXForwardedFor` is configured, and the TCP peer is always used. This fails closed for relay and direct inbounds.
  - Once trusted, the address comes from the trusted header's own value, for example `CF-Connecting-IP`, which Cloudflare always overwrites. The first `X-Forwarded-For` entry is never used.
  - A value that is not exactly one valid IP (non-IP text, a comma list, or repeated header lines) falls back to the TCP peer, never to `X-Forwarded-For`. When `X-Forwarded-For` itself is the trusted key, a single-value header is accepted and a list falls back to the peer.
  - With no trusted list, the TCP peer is used. gRPC no longer reads `x-real-ip`; that removal is already part of 711aea4.
- **Environment parsing:**
  - The variable is read once per process (sync.OnceValue) from `XRAY_TRUSTED_FORWARDER_CIDRS`, the xray platform env flag `xray.trusted.forwarder.cidrs`.
  - Entries are comma-separated. Whitespace around each entry is trimmed, and empty entries between commas are ignored. A value made only of separators counts as empty, so nothing is trusted.
  - Any entry that is not a valid CIDR makes the whole setting fail closed: no header is trusted, and exactly one error is logged ("XRAY_TRUSTED_FORWARDER_CIDRS is not a valid CIDR list, so no trusted header will be honoured"). The core does not panic.
  - A bare IP without a prefix length counts as invalid.
  - An entry written as an IPv4-mapped IPv6 prefix, for example `::ffff:127.0.0.1/128`, counts as invalid too, with
    its own error log naming the entry. Peers are unmapped before the check, so such an entry could never match; before
    this rule it parsed without error and silently trusted nothing (F-r2B-4). Write the IPv4 form, `127.0.0.1/32`.
  - A peer on a unix socket listener is reported as `0.0.0.0` (Xray's `UnixConnWrapper`), so it is trusted only by an
    entry that contains `0.0.0.0`, such as `0.0.0.0/32` or `0.0.0.0/0`.
- **Why the environment and not config:** the node starts xray with `cmd.Env = append(os.Environ(), ...)` (backend/xray/core.go:269), so the container environment reaches the core with no Xray proto or panel change. The variable is per node and applies to every inbound of that node's xray.
- **Residuals:**
  1. On CF-fronted inbounds that sit behind a local socat TLS terminator (the Cloudflare-fronting recipe), the TCP peer xray sees is 127.0.0.1. The CIDR check cannot tell Cloudflare from a direct client that connects to socat. Those ports must be firewalled to Cloudflare's published ranges at the host.
  2. Rollout: every inbound that relies on `trustedXForwardedFor` today reports the TCP peer after this patch until `XRAY_TRUSTED_FORWARDER_CIDRS` is set on that node's container. For socat-fronted ports the value is 127.0.0.1/32 (see residual 1). For inbounds reached directly by Cloudflare it is Cloudflare's ranges.
  3. `ApplyTrustedXForwardedFor` keeps its name and its upstream doc comment. The comment still says "overridden by X-Forwarded-For"; the code now takes the trusted header's value. Under the no-comment rule the comment was left untouched.
  4. `ParseXForwardedFor` stays in common/protocol/http/headers.go (from the 711aea4 carry). No transport calls it, and the build guard fails if one does.
- **Tests:**
  - `testing/trustedheader` holds 16 scenarios, among them two lists with an IPv4-mapped entry that must fail closed, run in websocket, httpupgrade, splithttp, grpc/encoding (Tun and TunMulti) and common/protocol/http. Each scenario re-executes the test binary with its own `XRAY_TRUSTED_FORWARDER_CIDRS`.
  - `TestInvalidCIDRListLogsOnce` covers 32 concurrent first uses; it passes under `-race`.
  - `TestRepeatedOrListTrustedHeaderFallsBackToThePeer` (from the r2-B review) sends the trusted header as repeated
    lines, as a comma list, empty, and repeated `X-Forwarded-For` lines as the trusted key; each must give the TCP peer.
    It fails when the single-value check `len(found) == 1` is loosened to `>= 1`.
  - The upstream `TestDialWithRemoteAddr` (ws, httpupgrade, splithttp), `TestApplyTrustedXForwardedFor` and `TestRemoteAddrFromContext` now expect the TCP peer when the variable is unset.
  - All of these run in `make test_xray_patches`.
- **Removal condition:** drop this patch only when upstream Xray takes the address from the trusted header's value and gates it on the peer address, or when the owner decides to accept upstream's first-entry behaviour.

### FORK DEVIATION: routing API data race fixed at the pin (patches/xray-router-race.patch)

- **Upstream:** `598bde74122f5f0207c7c6a56ccb74fbbbe33fca` (#6678) fixes the race with a refactor of `app/router` that
  does not apply to the pinned v26.3.27. The fork carries its own fix in the same shape. The patch deliberately has no
  `Upstream:` line, and the commit stays waived as `pending` for the parts of the refactor that are not carried.
- **The race at the pin:**
  - `pickRouteInternal` ranged over `r.rules` without a lock, while `ReloadRules` (`AddRule`) appended to it and
    `RemoveRule` replaced it under `r.mu`.
  - The balancer API (`GetPrincipleTarget`, `SetOverrideTarget`, `GetOverrideTarget`, `OverrideBalancer`) read the
    balancers map while `ReloadRules` wrote it. A concurrent map read and write is a fatal runtime error.
  - The node calls `AddRoutingRule` and `RemoveRoutingRule` through `RoutingService` (`backend/xray/routing.go:60-73`)
    while traffic is routed.
- **The first 0.6.21 fix stalled routing (F-r2B-2, fixed):** it made every route pick and balancer lookup take a read
  lock, while `ReloadRules` built conditions and balancers and `RemoveRule` and `ReloadRules` closed webhooks under the
  write lock. Every routing decision on the node then waited for the whole `AddRoutingRule`: with a 400000-domain rule
  the slowest concurrent pick took 315 ms on a darwin test machine (the review measured 4.7 s against 112 ms on the pin),
  and removing a webhook rule whose endpoint was slow held every pick for up to the webhook client's 5 s timeout
  (1.9 s in the test).
- **The fork fix**, in `app/router` only:
  - the rules and balancers are one immutable table published through an `atomic.Pointer`. `PickRoute` takes one
    snapshot and uses it for both passes; `ListRule`, `RuleExists` and the balancer lookups read the current table.
    None of them takes a lock;
  - `r.mu` stays a `sync.Mutex` and is taken only by `ReloadRules`, `RemoveRule` and `Close`, so concurrent writers
    cannot lose each other's rules or balancers. A writer builds a new table from the current one, including the domain
    matchers and balancers, and publishes it with one store. No published slice or map is ever written again;
  - the webhooks of replaced (`ReloadRules` without append) or removed rules are closed after the mutex is released;
  - a failed `ReloadRules` publishes nothing and closes the webhooks it created. At the pin a failed append kept the
    balancers it had added, and a failed replace left an empty rule set;
  - `Init` builds its table the same way and keeps the pin's semantics: no duplicate `ruleTag` check at startup.
- **Not carried from upstream:** the inline webhook sweep and the removal of `OverrideBalancer`. Upstream closes the
  old webhooks while it still holds the mutex; the fork closes them after releasing it.
- **Kept from the pin:** a notifier that a route pick loaded just before its rule was removed may still be fired after
  it is closed. That window exists at the pin and upstream as well.
- **Tests**, all in `make test_xray_patches`:
  - `TestRuleAndBalancerUpdatesRaceWithRoutePicking` runs `AddRule` (a rule plus a balancer), `SetOverrideTarget` and
    `RemoveRule` 300 times against four readers of `PickRoute`, `GetOverrideTarget` and `ListRule`, under `-race`.
  - `TestConcurrentRuleWritersLoseNoUpdateWhileRoutesArePicked` runs eight writers that add 60 rules and balancers each
    and remove every other rule, plus eight concurrent adds of one contested `ruleTag`, against four readers, under
    `-race`. After each `AddRule` or `RemoveRule` returns, the writer's own pick must see the change. At the end exactly
    one contested add has succeeded and no rule or balancer is lost or duplicated. With the writer mutex removed it
    fails with lost balancers and eight accepted contested adds.
  - `TestAddingALargeDomainRuleDoesNotStallRoutePicking` (from the r2-B review) adds a 400000-domain rule while picks
    run: the slowest pick took 315 ms with the read-lock fix and at most 9 ms over six runs with this one (limit
    200 ms).
  - `TestRemovingAWebhookRuleDoesNotStallRoutePicking` (from the r2-B review) removes a rule whose webhook POST is
    held by the endpoint: an unrelated pick took 1.9 s with the read-lock fix and passes with this one (limit 500 ms).
    It fails again when the webhooks are closed before the mutex is released and picks take the mutex.
  - The full `app/router` suite passes with and without `-race`.
- **Mutants:** the pin's `slices.Clip` line, an equivalent mutant in the review, no longer exists. Every writer now
  copies the rules into a new slice, so a published slice is never appended to.
- **Removal condition:** drop the patch when the pin moves to a release that contains `598bde7` (v26.9.x).

### FORK DEVIATION: a revoked user's UDP flows are cut too (patches/xray-session-revoke.patch)

- **Upstream:** Xray has no session revoke. `RemoveUserOperation` removes a user from the inbound, and every
  connection or flow the user already has keeps running. The fork's `RevokeUserOperation` (package
  `app/proxyman/sessionrevoke`) closes them, and the node sends it when a user is removed or its credential changes.
- **The gap in the first 0.6.21 patch (F-r2B-1, fixed):** only the TCP and unix socket workers passed their
  dispatcher through the revocable wrapper. A UDP flow never registered with the revoke registry, so a revoke closed
  nothing on UDP. The Shadowsocks (AEAD, not 2022) server keeps the user it decoded from a source's first packet and
  checks the later packets of that source against that user only, and the UDP worker keeps a flow until it has been
  idle for 2 minutes. A client that kept sending therefore kept its UDP flow after its user was removed or rotated:
  40 and 39 echoes in 4 s after `SyncUser` in the r2-B node test.
- **The fork fix:**
  - the UDP worker wraps its dispatcher per flow like the TCP worker, so the flow's first dispatch binds it to its user
    and a revoke cancels the flow's context and closes it. A new flow that still carries a revoked user object is
    refused at dispatch;
  - the Shadowsocks UDP loop stops reading and dispatching once the flow's context is cancelled, so the packets
    already queued in the flow are dropped and not forwarded;
  - when a flow ends, the worker removes it from its table only if the table still points to that flow, under the
    worker lock. Before, the cleanup of a revoked flow could remove the newer flow the same source had already opened;
  - a released session is never registered again (U-N15). Shadowsocks 2022 dispatches a UDP flow from the goroutine
    that sing's NAT table starts for it, so that dispatch can land after the flow's `Process` returned and the worker
    called `Release`. The first version of this fix then registered the session with nothing left to release it: 47
    of 50 such flows stayed in the registry for the life of the process, and every revoke of the user walked them.
    `Release` now marks the session and a later dispatch on it is not registered. The revoke checks still run first,
    so a released session whose user was revoked is still refused and closed.
- **Stock core:** unchanged. On the stock Xray core a removed or rotated Shadowsocks AEAD user keeps an open UDP flow
  until it has been idle for 2 minutes; the r2-B test reproduces this on the stock v26.3.27 core as well.
- **Residuals:**
  1. A UDP flow is bound to the first user that dispatches on it. Shadowsocks AEAD decodes a source with one user
     only, so this is exact there. For Shadowsocks 2022 several users could share one source address only behind a
     relay that multiplexes them onto one UDP socket; revoking the first of them then cuts the shared flow, and it
     forms again on the next packet with the users that remain.
  2. Shadowsocks 2022 UDP flows were already cut before this fix by its own user update; hysteria runs over QUIC and is
     not handled by the UDP worker.
  3. The two Shadowsocks 2022 late-dispatch tests ran without `-race` until F-SINGBRIDGE-RACE was fixed: the same late
     dispatch tripped a data race in `common/singbridge/packet.go`, where `PacketConnWrapper.Close` released `cached`
     while `ReadPacket` wrote it. That code comes from upstream through `xray-ss2022-dispatch.patch`. It was fixed by
     `xray-ss2022-singbridge-close-race.patch` (see its own section below), which the `v26.10.31` pin move retired
     because the pin no longer carries `common/singbridge`; both tests still run under `-race`.
- **Tests:**
  - `TestRevokeCutsAUDPFlowAndKeepsTheSourcesNextFlow` (`app/proxyman/inbound`): a revoke closes the flow, the next
    flow with the revoked user is refused and removed, a later flow of the same source with the new credential is kept
    when the old flow's cleanup runs, and no session stays registered.
  - `TestRevokeRacingUDPPacketsNewFlowsAndReAddsCutsOnlyRevokedGenerations`, under `-race`: 16 sources send packets
    without pause while one user's credential is revoked 31 times, with a new credential added between most revokes;
    every flow of a revoked generation ends, the other
    user's flows stay open, and each source ends with exactly one live flow, which is the one the worker routes to.
  - `TestAUDPFlowStopsDispatchingOnceItsContextIsCancelled` (`proxy/shadowsocks`): packets read after the cancel are
    not dispatched.
  - Each of the four fix lines has its own failing mutant: the unwrapped UDP dispatcher, the cleanup without the
    identity check, the missing `Release`, and either Shadowsocks context check.
  - The node test `TestRotatingOrRemovingAShadowsocksUserCutsItsUDPFlow` (`backend/xray`, from r2-B) runs the real
    core: it fails on the core without this fix and passes with it.
  - `TestADispatchThatOutlivesItsUDPFlowLeavesNoSessionRegistered` (`app/proxyman/inbound`), under `-race`: a proxy
    dispatches only after its `Process` returned and the worker released the flow, and no session may stay registered.
    It fails 10 of 10 on the first version of the fix.
  - `TestAShadowsocks2022UDPFlowEndedByAnInvalidPacketLeavesNoSessionRegistered` and
    `TestAShadowsocks2022UDPFlowEndedByADuplicatedDatagramLeavesNoSessionRegistered`: 50 real Shadowsocks 2022 flows
    each, ended by a bad or a replayed datagram. 48 to 50 of 50 stayed registered on the first version, none now.
  - `TestLateDispatchesRacingRevokeLeaveNoReleasedSessionRegistered` (`app/proxyman/sessionrevoke`), under `-race`:
    4000 dispatches that arrive after their release race a revoke loop; all 4000 stayed registered on the first
    version.
  - `TestALateDispatchOfARevokedUserIsRefusedAfterItsFlowWasReleased` fails when the released check is moved above
    the revoke checks, which would let a revoked user's late dispatch through.
- **Removal condition:** none while the node relies on `RevokeUserOperation`; it goes with the session revoke patch.

### Retired at the v26.10.31 pin move: singbridge Close no longer releases the datagrams ReadPacket is using (was patches/xray-ss2022-singbridge-close-race.patch)

This section is history. The patch was deleted in `5464902a` with the `v26.10.31` pin move, on its own removal
condition below: the pin passed `65e853e` (GitHub compare against `676eaf66f8f0` on 2026-11-10: 128 ahead, 0 behind)
and `common/singbridge` no longer exists at the pin (`GET /repos/XTLS/Xray-core/contents/common/singbridge?ref=676eaf66f8f0`
answers 404). Nothing in `patches/` carries this deviation now; the rest of the section describes what it did while it
shipped.

- **Upstream:** no upstream branch or tag fixes this race. On 2026-10-10 all 116 branches and 135 tags of
  XTLS/Xray-core were checked (`main` `701af60772cda123492f86e383e1fdba066614a9`, which is `v26.10.10`). Wherever
  `common/singbridge/packet.go` exists, it is one of three blobs: `fef955e` (before the pin), `d4dccb4` (the pin) or
  `fde4bed` (`d878fc8`, which the fork carries as `xray-ss2022-dispatch.patch`). Upstream removed `common/singbridge`
  with the SS2022 refactor `65e853ed845e822b818386f0aeac93f5622dc41a` (#6831, first released in `v26.9.30`), which
  does not apply to the pin. So the patch has no `Upstream:` line.
- **The race at the pin plus `xray-ss2022-dispatch.patch`:**
  - sing's `bufio.CopyPacketConn` runs the two copy directions as one `task.Group` with `FastFail`. When one direction
    ends, it calls `Close` on both conns while the other direction can still be inside `ReadPacket`, and only then waits
    for it.
  - `PacketConnWrapper.Close` released `w.cached` while `ReadPacket` split it and wrote it back, with no
    synchronisation (`packet.go:105` against `:54` and `:74`). Besides the data race, `ReadPacket` could copy a
    datagram out of a buffer that `Close` had already returned to the pool. The datagram then reached the client empty,
    with the flow's default address instead of its source, or with the bytes of whatever reused that buffer. A buffer
    that both released at once could enter the pool twice, and two later users would then share one backing array.
  - The Shadowsocks 2022 inbounds (`inbound.go`, `inbound_multi.go` and `inbound_relay.go`) and the Shadowsocks 2022
    outbound reach it on every UDP flow that ends while a reply is being read.
- **The fork fix**, in `common/singbridge/packet.go` only:
  - `cached` and a new `closed` flag are guarded by a mutex. The mutex is never held across the blocking link read;
  - `Close` marks the wrapper closed, releases what is cached and drops the slice. A second `Close` is a no-op;
  - a `ReadPacket` after `Close` returns `io.ErrClosedPipe` without reading the link. sing's `IsClosedOrCanceled`
    counts that error as a normal close;
  - a read that comes back from the link after `Close` releases what it got and returns `io.ErrClosedPipe` instead of
    caching it;
  - concurrent reads merge what is left of their batch into the cache instead of replacing it, so no datagram is
    dropped unreleased. sing reads each wrapper from one goroutine, so this changes nothing on that path.
- **Kept from upstream:** `ReadPacket` still ignores the error of the link read, as `d878fc8` does. On a link error it
  returns an empty datagram with no address and a nil error. That behaviour is out of scope here, and the fix does not
  change it.
- **Tests**, `common/singbridge/packet_close_race_test.go`, run under `-race` by `make test_xray_patches`:
  - `TestReadPacketRacingCloseOnTheSameWrapper`: in each of 300 rounds, one goroutine reads a three-datagram batch
    while another closes the wrapper. Each delivered datagram must carry its own bytes and source port, and every
    datagram the wrapper took from the link must be released at the end;
  - `TestReadPacketAfterCloseNeitherReadsTheLinkNorDelivers`: after `Close`, and after a second `Close`, `ReadPacket`
    returns `io.ErrClosedPipe`, delivers nothing and does not read the link again;
  - `TestAReadHeldInTheLinkDuringCloseReleasesWhatItGetsAndDeliversNothing`: a read blocked in the link while `Close`
    runs gets a batch afterwards, delivers nothing and releases the whole batch;
  - `TestConcurrentReadsWritesAndClosesNeverUseAReleasedBuffer`, the interleaving test: in each of 40 rounds four
    readers, three writers and two closers share one wrapper. Each datagram is delivered at most once and intact, every
    datagram taken from the link is released, every reader ends with `io.ErrClosedPipe`, and every upload reaches the
    link;
  - `TestAShadowsocks2022UDPFlowEndedByAnInvalidPacketLeavesNoSessionRegistered` and
    `TestAShadowsocks2022UDPFlowEndedByADuplicatedDatagramLeavesNoSessionRegistered` run the real Shadowsocks 2022 path
    and now run under `-race` as well.
- **Measured on 2026-10-10 and 2026-10-11:**
  - Before the fix, at node `dd782ad` (the pin, the earlier patches and these tests), each of the four new tests failed
    in 10 of 10 separate `-race` processes. The racing and interleaving tests reported the race at `packet.go:105`
    against `:57` and `:74`. Re-run with the 1-minute load below 20, the racing test failed 10 of 10 at `-count=10`.
  - The two Shadowsocks 2022 tests under `-race` before the fix: the invalid-packet test failed in 8 of 10 processes at
    a load near 100 and in 9 of 10 at a load below 20; the duplicated-datagram test failed 10 of 10 at both. Every
    failure reported the race at `packet.go:105` against `:54` or `:74`.
  - With the fix, at node `125a51e`: the four tests at `-race -count=20` passed 80 of 80 with no race report, and
    the interleaving test at `-race -count=10` passed 10 of 10. Both Shadowsocks 2022 tests at `-race -count=10`
    passed 10 of 10 with no race report. Each of these held at a load near 130 and again at a load below 20.
  - Mutants, each run with the four tests at `-race -count=3`. Reverting the whole fix fails 12 of 12. A `Close`
    without the mutex and a cached branch read without it both bring the race back. Dropping the closed check before
    the link read fails 9 of 12, including `TestReadPacketAfterCloseNeitherReadsTheLinkNorDelivers`. Dropping the
    closed check after the link read fails 8 of 12, including
    `TestAReadHeldInTheLinkDuringCloseReleasesWhatItGetsAndDeliversNothing`. Replacing the cache instead of merging
    into it fails the interleaving test 10 of 10 at `-count=10`.
  - One mutant survives and is equivalent: dropping `w.cached = nil` after the release in `Close`. `ReleaseMulti` has
    already set every element to nil, and the closed flag stops every later read before it reaches the cache, so the
    line changes no behaviour. It is kept so that a closed wrapper does not hold the slice.
- **Patch order:** the patch extends the `packet.go` that `xray-ss2022-dispatch.patch` writes. Its name sorts right
  after that patch, so `make build_xray`'s glob applies it in the same order as the Dockerfile. Named
  `xray-singbridge-close-race.patch`, it would sort before `xray-ss2022-dispatch.patch` and fail to apply.
- **Removal condition:** drop the patch when the pin moves past `65e853e`, which removes `common/singbridge`.

### Adapted backport, not a deviation: stats GetOrRegister races (patches/xray-stats-register-race.patch)

- It carries upstream `0bafca94868a4ec38cd3dba0f2ba7ec6f44bbf18` with its `Upstream:` line. The Manager methods, the
  interface and the call sites are upstream code.
- **Differences:**
  - hunks for code that does not exist at the pin are left out: the `trackOnlineIP` helper, TUN inbound stats, and the
    restructured WireGuard client and server;
  - the pin names the online map field `onlineMap`, not `onlineMaps`;
  - the interface keeps the pin's doc comment for `UnregisterOnlineMap`.
- **Test:** `TestPerUserStatsCountEveryByteOnceUnderConcurrentFirstTrafficAndReset` starts 16 connections per user at
  once through `dispatcher.WrapLink`, with a `QueryStats` reset poller running throughout. It checks that every byte is
  counted exactly once and that every IP reaches the online map, over 200 rounds under `-race`.
  - On the pin, round 0 counted 56000 of 64000 bytes.
  - With the fix, 5 runs of 200 rounds pass.

### Adapted backport, not a deviation: XHTTP client races (patches/xray-xhttp-client-race.patch)

- It carries upstream `77f98eba0978cbcb425e2f8ec3cec86bd5aa8444` (#6665) and `eef6e63bc16d6e97fd98178556d49aad7978809a`
  (#6694) with their `Upstream:` lines. Every changed line of `transport/internet/splithttp/client.go` and `dialer.go`
  is upstream code.
- **The races at the pin:**
  - `WaitReadCloser.Set` wrote the embedded reader while `Read` checked it without synchronization (`client.go:179`
    against `:189`). `Close` and `Set` both closed the wait channel and relied on `recover`.
  - `DefaultDialerClient.closed` was a plain bool. A failed stream-down or packet POST wrote it, and XMUX read it
    through `IsClosed()` on other dials.
  - `uploadWriter.Write` read `buff.Len()` after `WriteMultiBuffer` had handed the buffer to the uploader, which clears
    it once it is posted (`dialer.go:614`). Besides the race, `Write` could report fewer bytes than it wrote.
- **Difference:** only the hunk context. The pin does not carry `986c512`, `9d9eaf3` or `1e036ce`; the first two keep
  their own pending waivers.
- **Reach:** client side only. No production core dials out over XHTTP (checked 2026-09-25), so the port mainly makes
  the -race CI run honest and protects a future XHTTP outbound. The server-side XHTTP code is untouched.
- **Why now:** CI runs `make test_xray_patches` with `GOFLAGS=-race`. Upstream's own `TestDialWithRemoteAddr` failed on
  these races (run 37916395457), and the splithttp `TestTrustedHeaderScenarios` line hits the same two families.
- **Tests:** `client_race_test.go` is fork code, committed before the fix (`08475ef`).
  - One -race test for each race: `TestAStreamDownBodySetWhileAReadWaitsIsDeliveredWhole`,
    `TestAFailedStreamDownMarksTheClientClosedWhileOthersPollIt`,
    `TestUploadWriterCountsEachWriteWhileTheUploaderReleasesItsBuffers` and
    `TestUploadWriterDeliversLargeWritesExactlyOnceToAConcurrentUploader`.
  - `TestAStreamClosedBeforeItsResponseClosesTheLateBodyOnce` holds the close-before-response behaviour: the late
    body is closed exactly once and a read returns no data.
  - `TestConcurrentClosesRacingTheResponseCloseItsBodyOnceAndWakeTheWaitingRead` (`10c22bd`, added after a review)
    covers the path eef6e63 made safe: in each of 50 rounds a Read waits while two goroutines close the stream as the
    response arrives. The Read must return only bytes of this stream's body, and the body must be closed exactly
    once.
  - The interleaving test `TestConcurrentStreamsOpenReadAndCloseWithoutLosingOrDuplicatingData` runs 96 stream-down,
    early-close, failed, stream-up and packet-up requests at once on one client while another goroutine polls
    `IsClosed`. It checks that each stream reads exactly its own body and that every response body is closed exactly
    once. It waits for each scripted body before counting closes (`b93ea8e`): an early-close stream returns before
    its body exists, and without the wait one `-test.count=10` iteration in ten failed with no data race.
  - On the pin with every fork patch, under -race, in separate processes: `TestDialWithRemoteAddr` failed 20 of 20 runs
    and the splithttp `TestTrustedHeaderScenarios` 5 of 5, all with data races. Five of the six new tests failed 10 of
    10 with data races; the close-before-response test passed, as designed. The concurrent-Close test, added later,
    failed 10 of 10 there with data races.
  - With the fix, on 2026-10-11 at a 1-minute load of 3.7 to 9.2 (`go1.26.6`, -race, separate processes):
    `TestDialWithRemoteAddr` passed 20 of 20 and the splithttp `TestTrustedHeaderScenarios` 10 of 10. The four
    one-race tests and the close-before-response test passed 20 of 20 each. The interleaving test passed 20 runs and
    10 runs of `-test.count=10`, and the concurrent-Close test 20 runs and 5 runs of `-test.count=10`. All of them
    together passed 3 runs of `-test.count=10`. No run reported a data race.
  - Mutants of the fixed code, one change each:
    - the old `WaitReadCloser`: `TestDialWithRemoteAddr`, the Set test, the interleaving test and the concurrent-Close
      test each failed 10 of 10, and `TestTrustedHeaderScenarios` 3 of 3, all with data races;
    - the plain `closed` bool: the closed-flag test and the interleaving test each failed 10 of 10 with data races;
    - the length read after `WriteMultiBuffer`: both upload tests failed 10 of 10, `TestTrustedHeaderScenarios` 3 of
      3, and `TestDialWithRemoteAddr` 9 of 10, with data races;
    - without `Set`'s `wait.Done` check, or without `Close`'s first `wait.Close`: the close-before-response test and
      the concurrent-Close test each failed 5 of 5, because the late body was never closed.
  - Each of those five mutants also fails a Dockerfile guard.
  - `CGO_ENABLED=1 GOFLAGS=-race make test_xray_patches` passes all 18 recipe lines (28 package runs, no data race)
    on this branch merged with the singbridge fix. Without that fix, the run stops at the earlier SS2022 line on the
    singbridge `PacketConnWrapper` race. `make test_xray_guards` removes 57 non-test file diffs on this branch, and 58
    with the singbridge patch; none is left uncaught.
- **Not changed, upstream as well:** the `GotConn` trace callback in `OpenStream` writes the returned addresses. If an
  HTTP/2 retry calls it again after `OpenStream` has returned, that write races the caller. This is the same in the pin
  and in upstream `main`, and it is to be reported upstream, not forked.
- **Removal condition:** drop the patch when the pin moves past `eef6e63`.

### FORK DEVIATION: WireGuard outbound dials through the tunnel taken under the lock (patches/xray-wireguard-client-close.patch)

- **The bug at the pin:** `Process` in `proxy/wireguard/client.go` called `processWireGuard` under `h.wgLock`, then
  read `h.net` again after unlocking it (`:210` and `:225`).
  - `Close` runs a goroutine that closes `h.net` and sets it to nil under the lock, so an in-flight `Process` raced it:
    a data race, and a nil `h.net` panicked.
  - After a `Close`, the next `Process` rebuilt the device and called `netBind.Close` a second time, which panicked
    with "close of closed channel".
- **Upstream:** the refactor `8626311` (#6287) removed this structurally, and it does not apply to the pin. `412898f`
  fixes a race that the refactor itself added, so it is not applicable. There is no smaller upstream fix to carry, so
  the patch has no `Upstream:` line.
- **The fork fix:**
  - `processWireGuard` returns the tunnel it read under the lock, and `Process` dials through that value only;
  - a closed handler refuses new work;
  - `netBind.Close` tolerates a second close.
- **Reach:** the node never configures an xray WireGuard outbound by itself. The panel can push any xray config, so a
  WireGuard outbound (for example WARP) is possible, and the handler is closed when the core stops or restarts.
- **Test:**
  - `TestProcessAfterCloseDoesNotPanic`.
  - `TestProcessWhileClosingDoesNotRaceOrPanic`: four workers run the real `Process` while the handler is closed 50
    times, under `-race`. On the pin it reported "close of closed channel", and then a data race at `client.go:87`
    against `:225`. With the fix, 10 runs pass under `-race`.
  - Pins for each fix line, added after the r2-B review found them unpinned; each fails on its own mutant:
    `TestAClosedHandlerNeverBuildsANewTunnel` (without the `h.closed` check a Process after Close builds a tunnel that
    nothing closes), `TestADialAfterCloseUsesTheTunnelProcessTookUnderTheLock` (a DNS lookup held open while the
    handler closes; a TCP or UDP dial through `h.net` then panics on the nil tunnel), `TestClosingABindTwiceDoesNotPanic`
    (without the tolerant close, "close of closed channel"), and `TestProcessTCPWhileClosingDoesNotRaceOrPanic`, the
    TCP twin of the race test.
- **Removal condition:** drop the patch when the pin moves past `8626311`.

### FORK DEVIATION: a removed user never takes another user's credential (patches/xray-validator-credential-owner.patch)

- **The bug at the pin (F-REJECT-VLESS-TROJAN):**
  - `proxy/vless/validator.go` keys users by `ProcessUUID(id)`, which zeroes bytes 6-7. `Add` stores the key with the
    last writer winning, and `Del` deletes the removed user's key whoever holds it now.
  - `proxy/trojan/validator.go` does the same with the hex SHA-224 of the password.
  - `proxy/vmess/validator.go` adds every user's AEAD decoder under its command key, the last writer winning, and
    `Remove` deletes the decoder of the removed user's key whoever holds it now.
  - So two emails on one credential (a VLESS id equal after bytes 6-7 are zeroed, the same Trojan password, the same
    VMess id) authenticate as one user, and removing either one locks the other out until a full restart.
- **Upstream:** no XTLS/Xray-core branch has an ownership-aware `Add` or `Del` in these validators. Checked on
  2026-10-12 on every upstream branch (main `2bea2df6a1f4`): the VLESS and Trojan validators differ from the pin only
  in one `var` line, and the VMess validator and `aead/authid.go` are identical to the pin. The patch has no
  `Upstream:` line.
- **The fork fix:**
  - VLESS and Trojan: `Add` uses `LoadOrStore` and refuses a key that a registered user of another email holds,
    rolling back its own email entry; an add whose email a concurrent `Del` removed does not keep the key; `Del`
    removes the email entry and the key with `CompareAndDelete`, so only what still belongs to the removed user goes.
  - VMess: `Add` refuses a command key whose decoder belongs to a user of another email; `Remove` deletes the decoder
    only while it belongs to the removed user (`AuthIDDecoderHolder.Holder` and `RemoveUserHeldBy`); the handler
    drops the email entry of a user its validator refused.
  - Users without an email keep the pin's last-writer behaviour.
- **Behaviour change:** an inbound whose static config lists two emails on one credential no longer starts. The node
  never writes such a config: it keeps one holder per credential when it builds the config (see
  `backend/xray/credential.go`).
- **Tests:** `TestAUserWhoseCredentialAnotherUserHoldsIsRefused`, `TestRemovingAUserLeavesACredentialAnotherUserHolds`,
  `TestEveryHeldUserAuthenticatesAsItselfUnderChurn`, `TestAUserReaddedWithItsOwnCredentialKeepsIt` and
  `TestUsersWithoutAnEmailMayShareACredential` in `proxy/vless`, `proxy/trojan` and `proxy/vmess`, plus
  `TestAUserTheValidatorRefusesLeavesNoEmailEntry` and `TestRefusedAddsRacingARemoveAndReaddKeepEveryEmailEntryTrue`
  in `proxy/vmess/inbound`. On the pin the first three fail in all three packages and both handler tests fail.
  `make test_xray_patches` runs them under `-race`.
- **Removal condition:** drop the patch when an ownership-aware `Del` (and the matching `Add` refusal) reaches an
  Xray release the fork pins.

### FORK DEVIATION: freedom refuses the local host for user inbounds (patches/xray-freedom-local-host.patch)

- **Why:** the node's port-only API guard closes the API and metric ports, but a user could still reach any other
  loopback port, such as the sing-box extras' v2ray_api and clash_api ports that FindFreePort picks at runtime,
  through a name that resolves to 127.0.0.1 when a panel rule matches in the first routing pass.
- **What:** freedom refuses a loopback (127.0.0.0/8, `::1`, IPv4-mapped loopback) or unspecified (`0.0.0.0`, `::`)
  destination for connections from the vless, vmess, trojan, hysteria, wireguard and shadowsocks inbounds, the names
  those inbounds set in `session.Inbound` at the pin. It checks a literal or freedom-resolved address before dialing;
  after dialing it closes, before any payload, a connection whose remote end is loopback, which covers names the
  system resolver or sockopt resolved; UDP packets addressed per packet are dropped when they resolve to the local
  host. Private ranges, `100.64.0.0/10` and link-local stayed reachable until
  [the private-target guard](#fork-deviation-freedom-refuses-private-destinations-for-user-inbounds-patchesxray-freedom-private-guardpatch),
  and dokodemo-door, socks and http inbounds are unchanged. A dialerProxy connection reports `0.0.0.0:0` as its remote end, so the after-dial check reads only
  loopback.
- **Upstream:** `v26.11.9` blocks private destinations per inbound type through freedom `finalRules` (310b764, 4e87f59,
  d52f150, 958eb9e, 63ca2e0), built on the geodata refactor 82624bc, which the pin does not have.
- **Evidence:** on the pin's freedom.go a vless connection to a loopback listener is opened; with the patch the five
  fork tests pass under `-race`. In the node-apiguard lab, a name probe to an unguarded loopback port is reached
  before and closed after in every scenario, with "refused ... it is the local host address" in the server log; with
  freedom AsIs and a name the system resolver maps to 127.0.0.1 the probe is closed after the TCP handshake, before
  any data. `example.com:80` answers through the lab before and after.
- **Residual:** an AsIs freedom completes the TCP handshake with a loopback listener before it closes the connection.
- **Retire when:** the pin moves to a release whose freedom has the default safe policy and the node's cores are
  checked against it.

### FORK DEVIATION: freedom refuses private destinations for user inbounds (patches/xray-freedom-private-guard.patch)

- **Why:** the held `v26.3.27` freedom has neither upstream's `ipsBlocked` default (`v26.4.15`) nor its `finalRules`
  default rule (`v26.5.3`), and the local-host patch refuses only the local host. A user of an inbound with its own
  routing rule (the inbound-specific rules of cores 1, 17, 19 and 21, the `india` rule of core 16) reached private,
  CGNAT, link-local and unique-local addresses, cloud metadata among them, through a public name that resolves to
  one: the rule matches in the domain pass, before routing's `geoip:private` block sees an address. Core 16 has no
  private block at all.
- **What:** for the inbounds the local-host patch guards, freedom refuses an address of `geoip:private` in the shipped
  geoip.dat (18 prefixes written into the patch) unless the outbound's `finalRules` (upstream's JSON shape, first match
  decides, read for private addresses only) or its `privateAllow` entries allow it; the local host stays refused
  whatever an allow says. A `privateAllow` entry names a routing rule and that rule's explicit private addresses, and
  allows one of them only when xray's router, asked at dial time with that address as the target
  (`(*Router).MatchingRule`, the rules' first match without their webhooks or balancer picks), lands on that rule and
  the rule sends to this same outbound; an earlier block, another outbound or another inbound's, user's or source's
  rule keeps the address refused. It checks a literal or freedom-resolved address before the dial. On the path every
  production freedom takes (the default system dialer directly) it resolves nothing itself: a connect check in the
  dial context runs first in `DefaultSystemDialer`'s `net.Dialer.Control` before every connect attempt, on the exact
  address (zone stripped, IPv4-mapped unmapped, an unparsable address refused), and on a UDP destination after its
  one resolution; a refusal there ends the dial without retries. Off that path (`proxySettings`, `dialerProxy`,
  another TCP transport, an alternative system dialer) it resolves a name once, refuses on any refused answer or a
  failed lookup, and dials only the checked addresses. It checks the remote end of the dialed connection (except the
  unspecified address chained dials report), drops UDP datagrams per packet (an XUDP flow is detached with
  `context.WithoutCancel` instead of a background context, so it keeps the session values the check needs), and
  the outbound handler's UDP-over-TCP socket drops
  refused datagrams through the same check, judged as UDP. A name freedom resolves itself takes its random answer
  among the dialable ones. A refusal is logged at warning with the inbound's protocol and tag. The node strips a
  panel-written `privateAllow` from every outbound whose protocol key, in any letter case, names freedom. The node owns
  `privateAllow`: `backend/xray/private_target_allow.go` tags each routing rule that sends literal private addresses
  to a freedom outbound (its own `ruleTag`, or `PG_NODE_PRIVATE_ALLOW_<n>` in the rendered routing) and lists
  `{ruleTag, ip}` on that outbound, minus the ranges the node's sibling guard keeps user inbounds off; the core 1
  layout gets `[{"ruleTag": "PG_NODE_PRIVATE_ALLOW_1", "ip": ["100.64.0.0/10"]}]` on `DIRECT` and nothing else.
- **Upstream:** `310b764811aa` (`v26.4.15`, `ipsBlocked`), `4e87f59628ff` and `958eb9ea8f1c` (`v26.5.3`, `finalRules`
  and `blockDelay`), built on the geodata refactor 82624bc. Upstream's default set is wider than `geoip:private`
  (NAT64, 6to4, Teredo and others) and blackholes a blocked stream for 30 to 90 s; this patch refuses at once, as the
  local-host patch does.
- **Evidence:** `specs/006-xray-private-target-guard`. On a darwin/arm64 host: the patch tests fail on the 28 patches
  (the private listener accepts the connection and its payload, a datagram is delivered, the dialer is called) and
  pass with the patch under `-race`; the built-in set equals `geoip:private` of the shipped geoip.dat. Through the
  node and a real `xray run` of a core 1 and a core 16 layout, a name that the core's DNS resolves to a private
  listener through an inbound-specific `DIRECT` rule, and a private literal of core 16, carry about 1.5 GB in one
  second on the 28-patch build and nothing on the patched one, with no handshake. A private route that an earlier
  block shadows, and a route only one inbound's rule makes, stay closed to another inbound's names; dropping the
  router check opens both (about 1.4 and 1.7 GB arrive). The first form of the allow, pushed as `7c1e0cab`, already
  scoped entries by inbound but let the shadowed route through. Hostile review round 1 on `6597d6e1` (BLOCK) showed
  that its pre-dial lookup and the dialer resolved separately: a rebinding name, a failed first lookup and a zoned
  link-local name in brackets reached private listeners, SYNs went into an interface-bound tunnel, a closed private
  port answered a second later than an open one, and each connection paid a second lookup; porting those tests also
  found that UDP-over-TCP reached any address. The 22 new freedom tests fail on `6597d6e1` where it was exposed (15)
  and pass on the fix; 26 mutants of the new code are caught; the CI harness job compares the guarded core with the
  same core built without the guard on Linux (rebinding, a dummy tunnel, the zoned Host, UDP-over-TCP, latency).
  Hostile round 2 on `d6da520b` (BLOCK, no bypass) found that every XUDP datagram an allow covers was dropped,
  because freedom swaps an XUDP flow's context for a background one before the per-packet check read it; XUDP to
  `100.64.0.0/10` through rule#2 and `DIRECT` delivered nothing until the flow was detached with
  `context.WithoutCancel`, which keeps the session values. The harness
  now sends XUDP flows (to the CGNAT listener, and a public then a private datagram) and a name with a public and a
  private answer through `DIRECT`.
- **Residual:** NAT64, 6to4, Teredo, IPv4-compatible `::a.b.c.d`, `fec0::/10` and the node's own public addresses
  are not refused, and UDP replies from private sources on a full-cone flow are accepted; `finalRules` ignore
  upstream's `delay` and `logLevel`; one warning line per refused connection; a chained freedom, another TCP transport or an
  alternative system dialer is handed a checked address instead of the name; on the system path a name with a public
  and a private answer may still connect to the public one; an allowing rule that also matches on a non-empty domain
  list never applies; rules added at run time through the RoutingService are not listed until the next render.
- **Retire when:** the pin moves to `v26.5.3` or later; the node must then render the derived allows as `finalRules`,
  or the CGNAT route of core 1 breaks there. Upstream `main` renamed freedom's `finalRules` to `firewall` in
  `7daa8e4b6adb` (2026-11-18, #7281), 11 commits after `v26.11.9` and in no release on 2026-11-28; a pin that carries
  it needs the derived allows under that key instead.

### FORK DEVIATION: Dockerfile.xray removed

- **Upstream file:** PasarGuard/node's `Dockerfile.xray` builds the node and ships the prebuilt upstream Xray release
  that `make install_xray` downloads through `install_core.sh`.
- **Why the fork removed it:** no workflow builds it, and every image built from it would carry an Xray core without
  any of the fork's Xray patches: the commander message size, session revoke, the QUIC sniffer, trusted X-Forwarded-For,
  the trusted header, the HTTP 1xx, DNS, SS2022, stats and router fixes, and the grpc, x/crypto and x/net bumps. The
  only supported image is `Dockerfile`, whose xray-builder stage builds the pinned commit with every patch.
- **Upstream changes to it:** on 2026-09-24 no upstream commit outside the fork head touches `Dockerfile.xray` (checked
  on every upstream branch and tag). A later upstream change to it is waived as `not-applicable`, citing this entry.
- **Kept:** the Makefile's `install_xray` target, which CI uses for the stock xray, and `Dockerfile.wireguard`, which
  has no Xray.
- **Residual:** `.specify/memory/constitution.md` still names `Dockerfile.xray` in its 1.1.1 sync report, as a record of
  that amendment.

### FORK DEVIATION: gorilla/websocket d67f41855da4 in the Xray build (patches/xray-gorilla-websocket-mask-key.patch)

- **Why:** the held pin requires gorilla/websocket v1.5.3, whose `newMaskKey` uses `math/rand` (GO-2026-6278). No
  gorilla release has the fix, so the patch moves `go.mod` and `go.sum` to `v1.5.4-0.20240701034025-d67f41855da4`, the
  commit the Go vulnerability database names as fixed. No Go source changes.
- **What else moves:** that commit is 14 commits after v1.5.3. For Xray: masks come from `crypto/rand`; a request with
  `Connection: Upgrade` but no `websocket` token in `Upgrade` gets 426 instead of 400; the hijack goes through
  `http.NewResponseController`, which returns the same connection for the `net/http` writer the ws inbound gets; the
  dialer keeps its `NetDial` and `NetDialTLSContext` order; the proxy dialer moves to `golang.org/x/net/proxy`, which
  Xray never reaches because it sets no `Dialer.Proxy`; Xray sets no `Upgrader.Subprotocols`, so the new subprotocol
  order does not apply.
- **Order:** applied after `xray-freedom-local-host.patch` and before `xray-grpc-1.83.2.patch`, in the Dockerfile and
  in the `make build_xray` glob alike; no other patch touches its lines.
- **Guards:** the chain greps the new requirement in `go.mod` and refuses a remaining v1.5.3 line; after `go build`
  the stage reads the binary's build info and fails unless every gorilla/websocket `dep` line is the fixed
  pseudo-version.
- **Evidence:** see [State on 2026-11-28](#state-on-2026-11-28-go-2026-6278-in-the-node-and-the-xray-build).
- **Upstream:** Xray `v26.11.9` and `main` (`ded8443fee25`) still require v1.5.3, so no upstream commit carries this.
- **Retire when:** the pin moves to an Xray release that requires the fix or a newer gorilla/websocket.

## The drift check

`scripts/upstream_drift.sh` runs four sections: `node`, `xray`, `sing-box` and `sing-quic`. The node section
fetches every PasarGuard/node branch and tag, pruning deleted ones, into `refs/upstream-drift/node/heads/*` and
`refs/upstream-drift/node/tags/*`. It then lists every non-merge upstream commit that is reachable from any of them and
not from the checked commit. The label on each line names the branches that contain the commit, or its tags when no
branch does. Each commit is classified:

| status | meaning |
|---|---|
| `PORTED` | a fork commit has the same `git patch-id --stable` (a verbatim cherry-pick), or a commit message in the fork's history has an `Upstream: <sha>` trailer or a `(cherry picked from commit <sha>)` line naming it (7 to 40 hex digits, prefix match), or a `patches/*.patch` header has such a line |
| `EMPTY` | the upstream commit changes no file, so there is nothing to port |
| `WAIVED` | `.github/upstream-waivers.txt` lists it with a reason |
| `ALLOWED` | a fork commit with an upstream parent (see below) that the waiver file allowlists as `allowed-merge` |
| `DEVONLY` | none of the above, and no upstream release tag and not upstream `main` reach the commit: it lives on `dev` or on a side branch. Reported in its own dev-only column and counted nowhere else, because only the released version decides parity; it turns `UNPORTED` the day a release carries it |
| `UNPORTED` | none of the above; the check exits 1 |

Two more kinds of item close the ways upstream work can slip past the commit list:

- **Fork commits with an upstream parent** (`node entry`). A fork-authored commit whose parent is an upstream commit
  brings upstream history into the fork without porting it. A `git merge -s ours` of an upstream head looks exactly
  like this, and it would hide every upstream commit it reaches. Every such commit must be listed in the waiver file as
  `<fork sha> allowed-merge: <reason>`, after checking that it really carries the upstream changes; otherwise it is
  `UNPORTED`. On 2026-09-25 there are four: the fork-point merge `9267b04` of `v0.5.4`, and three merges from 2024
  that come before the fork point.
- **Merges that rewrite the automatic result** (`node rewritten merge`).
  - Scope: every merge in the target history that no upstream tag contains, and whose recorded result differs from
    what git merges on its own (`git show --remerge-diff`). This means a conflict resolution, or a merge that drops one
    side, as `git merge -s ours` does.
  - Each one must be allowlisted as `allowed-merge` after review.
  - It is checked even when an upstream ref also contains the merge. The entry check above cannot see such a merge,
    for example after a fork branch with an ours-merge in it has been contributed upstream.
  - On 2026-09-29 there are three: the fork point `9267b04`, and two conflict resolutions from before the fork point,
    `bd8ceea` and `61932a4`.
- **Upstream merges with changes of their own** (`node merge`). The commit list skips merge commits. So every upstream
  merge outside the target must be ported or waived, like any other commit, when its combined diff (`git show --cc`)
  or its remerge diff (`git show --remerge-diff`) is not empty. A merge that drops one side's change has an empty
  combined diff but a non-empty remerge diff.
  - Both diffs are read in full; an earlier `| grep -q .` let git die of SIGPIPE on a large diff, so the merge was
    skipped.
  - A clean merge is only counted.
  - The check needs git 2.36 or newer and refuses to run on an older one.

The third-party sections are described above, and they use the same `PORTED`, `WAIVED`, `DEVONLY` and `UNPORTED`
statuses, plus `FIXED` for an advisory already fixed in the pin. Merge commits are skipped, because their content is
the commits they merge. Upstream commits the fork already has through a merge, such as everything up to `v0.5.4`, are
reachable and never listed. The check exits 0 when nothing is `UNPORTED`, 1 when something is, and 2 on any error: a
failed fetch, a failed API call, a missing pin, or a malformed waiver.

The release-only rule reads one branch per component, the release line the pin tracks: `main` for Xray-core and
sing-quic, `oldstable` for sing-box, `master` for mtg, and upstream `main` for the node fork itself. A
security-looking commit after the pin that no tag of that component contains and that its release line does not carry
is `DEVONLY`: it sits on another branch, including a newer release line such as sing-box `stable`, and it blocks
nothing until a tag reaches it. Release completeness is untouched by this: a commit a tag contains stays `UNPORTED`
wherever else it lives, a commit on the pinned release line stays `UNPORTED` even before it is tagged, and an upstream
release after the pin is still an item of its own that must be taken or waived by its tag commit.

### Porting an upstream commit

Add one trailer line per upstream commit to the porting commit's message, with the full SHA:

```
Upstream: a69d7ed6811af281ffc01e11478638d922130f0d
```

`git cherry-pick -x` is always recognised through its `(cherry picked from commit ...)` line. The patch-id alone
matches only when the fork's diff equals upstream's including the unchanged context lines around each change: a
cherry-pick of `#88` onto a `go.mod` that does not yet have `#84` and `#85` applies cleanly but has a different
patch-id. A partial port, or several upstream commits folded into one, is recognised only by the trailer. So write the
trailer (or use `-x`) on every port, and record a partial port in the table above. For a third-party fix carried as a
patch file, the trailer can go in the porting commit or in the patch file's header. An advisory can be named directly
with `Upstream: GHSA-xxxx-xxxx-xxxx`.

The check trusts the trailer: it does not verify how much of the upstream commit was taken, and a port that is later
reverted still counts as ported. Reviewers check the ported part against this page.

### Waiving an upstream item

Add one line to `.github/upstream-waivers.txt`:

```
<full 40-hex upstream sha or GHSA id> <category>: <reason>
```

- The id is the full upstream commit SHA. For a release, it is the SHA of the tag's commit, which the check prints.
  For an advisory, it is the GHSA id.
- `category` is one of `rejected`, `superseded`, `pending`, `not-applicable` or `allowed-merge`. `allowed-merge` takes the
  sha of a fork commit instead of an upstream one (see the node entry check above).
- A `pending` waiver must carry exactly one `until:YYYY-MM-DD`: zero-padded, no space after the colon, a real calendar
  date, and at most 30 days after today. A missing, second, spaced, unpadded or impossible date makes the line
  malformed, and the check exits 2.
  - An issue reference `issue:<owner>/<repo>#<number>` is optional. It must be well formed, and it never replaces the
    date, so no waiver is permanent.
  - After its `until:` date, the waiver no longer waives anything. Its item turns `UNPORTED`, and the run lists it under
    `EXPIRED WAIVERS`.
  - Extending a date is a decision, not a formality. A waiver that hides a live bug in shipped code gets a fix or an
    owner, not a new date.
  - `DRIFT_TODAY=YYYY-MM-DD` sets today's date for tests.
- The reason is mandatory and must say why, for example
  `superseded: the fork fixed this in <fork sha>` or `not-applicable: upstream release tooling`. A `pending` reason
  names the release or project that will take it.
- A waiver for work that lives only on a branch must say so with a `branch:<ref>` token (for example `branch:pr-61`).
  The node commit and node merge checks, and the security-looking commit check of every third-party component, then
  grant `WAIVED` only while every upstream ref that contains the commit is one of the named branches. The day upstream merges that branch into another ref, deletes it and tags a release, the
  commit becomes reachable from a mainline ref or a tag, and the item turns `UNPORTED` with a message naming the refs
  that now reach it. Several `branch:` tokens are allowed. The scope is required, not optional: a waived commit
  that no tag and no release-line branch reaches (node: `main`, `dev`; third party: the line branch and any branch
  named `main`, `master`, `dev`, `stable`, `testing`, `unstable` or `oldstable`) is `UNPORTED` until its waiver names
  the branches that do, whatever the reason says. Bot branches (`renovate/*`, `dependabot/*`) never break a scope,
  because they only rebase onto other branches; a commit that only bot branches reach is still branch-only, and its
  waiver names them. A waiver whose reason says the
  upstream work is unmerged (`not merged`, `never merged`, `revisit if upstream merges`) but carries no `branch:`
  token is also a malformed line; the check exits 2. A malformed `branch:` token also exits 2. A token is read even
  when punctuation wraps it, as in `(branch:pr-61),`. And whatever its tokens, a waiver whose reason says the work is
  unmerged or still open (`unmerged`, `not merged`, `not yet merged`, `never merged`, `still open`, `open pull
  request`, `awaiting upstream merge` and similar) turns its item `UNPORTED` once a release line or a tag carries
  the commit, because its reason is then false. In the same way, a waiver whose reason says the work is unreleased
  (`dev-only`, `unreleased`, `not yet released`, `... release contains it`) turns its item `UNPORTED` once an
  upstream tag contains the commit: under the release-only rule a released commit is to be ported, so the waiver
  has to be rewritten.
- The file has no comments and no blank lines; every line is a waiver. The check refuses a malformed line or a
  duplicate id.
- When a waived item later turns out to be ported, the check prints a note that the waiver can be removed.
- Every run ends with a `PENDING WAIVERS (N)` block. It lists each waived item whose category is `pending`, across all
  five sections, with its component, id and reason. Pending items stay waived and do not change the exit code; the
  block is there so they are never forgotten.
- On a full run, a waiver that matches nothing checked also gets a note: its branch was deleted, or the pin moved past
  it. Remove it.

### Running it locally

```
bash scripts/upstream_drift.sh
```

- It needs `git`, `curl` and `jq`. The GitHub API allows 60 unauthenticated requests an hour. A full run makes at least
  10, one pair per component. With `GITHUB_TOKEN` set, it sends that token instead.
- `DRIFT_COMPONENTS="node xray"` runs only the named sections. The default is all five.
- `DRIFT_CACHE=<dir>` keeps the third-party repositories and the advisory answers in `<dir>`, instead of a temporary
  directory. `UPSTREAM_FETCH=0` then skips every fetch and API call, and it reuses the node refs and that cache.
- `DRIFT_TARGET=<ref>` checks another branch or commit instead of `HEAD`.
- `DRIFT_MAX_API_PAGES` (default 50) bounds the advisory paging.
  - The check follows the `rel="next"` Link header of each response, the cursor pagination both advisory endpoints
    use. An earlier `&page=N` was ignored by the API, and it looped forever at 100 or more advisories.
  - A next link outside the API URL, or a listing longer than the bound, stops the run with an error.
- `make test-drift` runs both synthetic suites: `scripts/upstream_drift_test.sh` and the independent verifier's
  `scripts/upstream_drift_bypass_test.sh`, which holds the Dockerfile-reading and branch-scope bypasses. Each file
  guards its own case count.
- `bash scripts/upstream_drift_test.sh` runs the check against synthetic repositories: ours-merges, evil and
  side-dropping merges, waiver dates, patch scoping, the Dockerfile apply shapes (shell comments, heredoc bodies, a
  no-op `SHELL`, a moved `WORKDIR`, a `cd`, reverse applies and refetches, an exec-form revert, a binary copied from
  another stage), branch-scoped waivers before and after a merge, a large patch, and advisory paging through a stubbed
  curl. It needs no network, and each case runs under `CASE_TIME_LIMIT` seconds (default 60). The harness counts the
  cases it declares against the cases it runs and fails loudly if it stops early, so a silent abort can never read as a
  pass.
- `UPSTREAM_URL`, `UPSTREAM_SLUG` and `UPSTREAM_WAIVERS` override the defaults.
- A shallow clone is refused, because commits behind the shallow boundary are invisible, which makes the result wrong
  in both directions. `DRIFT_ALLOW_SHALLOW=1` runs anyway with a warning, for a quick local look only. Some local
  checkouts are shallow: if `git rev-parse --is-shallow-repository` says `true`, run the check in a full clone.

### In CI: a red drift check blocks image builds and releases

`.github/workflows/upstream-drift.yml` runs the check daily, on demand, on every pull request to `main`, and on every
push to `main`, to a `release/**` branch or of a `v*` tag. It has read-only repository permissions. It passes only the
job's own read-only `GITHUB_TOKEN`, for the API rate limit, and it pushes nothing. A pull request from a fork gets the
same read-only token, so the check needs no secret.

`upstream-drift.yml` and `run-tests.yml` are also reusable workflows (`workflow_call`). `run-tests.yml` holds the test
suite, the controller and backend tests under the race detector, the Xray patch tests under the race detector, the
replay of the image build's Xray patch guards (`make test_xray_guards`), the real-kernel WireGuard tests,
govulncheck and the workflow policy check. Every
workflow that publishes something calls both of them first, on the same commit, and its publishing jobs `needs:` both:

| workflow | trigger | gated jobs | what it publishes |
|---|---|---|---|
| `image-branch.yml` | push to a branch whose name has no `/` | `image` | `ghcr.io/free-guy-ir/node:<branch>`, moved only while the branch still points at the built commit |
| `image-manual.yml` | run by hand | `image` | `:edge` from `main`, the branch-named tag from another branch, or a custom tag; never `:latest` or a release-like tag |
| `publish-release.yml` (Publish Release) | run by hand from a release tag on `main` or a `release/**` branch | `assets`, `image`, `publish`, `latest` | the draft release's zips and checksums and `:<tag>`, then the release itself, then `:latest`, pointed at the image of GitHub's latest release |

So a red drift check blocks every image build and every release, by design: nothing ships while an upstream item is
neither ported nor waived, even when the commit being built did not cause the drift. A new upstream commit turns every
build red until someone ports or waives it. The failing job ends with an annotation that names the case:

- **Unported upstream items (exit 1).** Port or waive them in their own pull request. A re-run checks the same commit
  again and stays red, so build from a commit that has the port or the waiver: push the branch again, or tag that
  commit as the next release.
- **The check could not complete (exit 2, or any other failure).** A fetch, an API call, a pin, the waiver file or the
  script failed, so parity is unknown. Fix the error, or re-run the workflow if it was a transient network or API
  failure.

A red run on a pull request that did not touch upstream code means upstream moved, in the same way. A newer run of the
same workflow for the same event and ref cancels an older drift job that is still running, and the older build then
does not run. A release stays a draft, with no assets and no image tag, until Publish Release has passed every gate on
its tag; the Releasing section of `README.md` describes the steps.

### State on 2026-11-10 (later): the 2026-11-21 cliff cleared

The cliff recorded in [State on 2026-11-10](#state-on-2026-11-10-node-v057-and-the-waiver-cliff-on-2026-11-21) was
cleared the same day. The run that proved it red was repeated after the work: `UPSTREAM_FETCH=1
DRIFT_TODAY=2026-11-21 bash scripts/upstream_drift.sh` now exits 0 with `0 unported items across [node xray sing-box
sing-quic]`, and the run with the real date still exits 0. Every one of the 16 items is accounted for below, and
`git diff --quiet HEAD -- scripts/upstream_drift.sh` was clean before each verdict, so no run was taken on a modified
checker.

**The two node items are settled by code.**

- `e03754dec4fc` (#64) is **ported**, together with `bd745b540bd5` (#118), which fixes the `SyncUser` path #64 adds,
and the Xray WireGuard parts of `33ab5fb3` (#58). The port was possible because the Xray pin had already moved to
`676eaf66f8f0`, which carries `345c76f` and therefore `proxy/wireguard` `Server.AddUser`/`RemoveUser`, so `go.mod` and
`go.sum` are unchanged. Upstream's `removeBeforeAdd` optimisation is deliberately **not** taken: the fork's
`stageAccountLocked` already returns `coreReplace` on any account change, so it revokes before adding in every case
upstream does and in three more (a changed, added or removed pre-shared key, and changed allowed IPs). What **is**
taken is #64's retry after a failed removal, adapted: Xray keys WireGuard users by public key while `RemoveUser`
resolves by email, so a rotated key whose revoke failed would leave the old peer authorised for the life of the core.
`addLeavesStaleWireguardPeer` holds the add back instead, and the email stays unsettled until the revoke succeeds.
- `25a8d7405142` (#105) is **ported in part**, with the live-apply half refused; see
[Ported in part: #105](#ported-in-part-105-routingservice-taken-live-apply-refused). The gate counts the sha as
ported, so that section is the only record of what was refused and why.

**A security hole the #64 port opened, found and closed in the same pass.** Putting WireGuard peers through the
inbound `UserManager` routes a `*api.WireguardAccount` into `credentialClaim` (`syncUserLocked` calls `admitUser` for
every inbound, and `isActiveInbound` returns the WireGuard account for a WireGuard inbound). `credentialClaim` had no
WireGuard case, so it returned no claim and two peers sharing a public key were both admitted, where VLESS, VMess and
Trojan would have had one refused and queued. That matters because Xray stores WireGuard users keyed by public key
and `RemoveUser` resolves an email by scanning for an arbitrary match, so removing one of two colliding users can
remove the peer the other is using. `credentialClaim` now claims the public key and `credentialConflictReason` names
it. Allowed IPs are deliberately **not** claimed: they are routing, not an authentication credential, an overlapping
prefix is legitimate, and a refused claim queues the user, so claiming them would take correct configurations offline
to prevent a lesser fault. `backend/xray/credential_wireguard_test.go` pins all four behaviours.

**The 14 third-party items are settled by decision, not by a pin move, because no legal pin move exists.**
`git ls-remote --tags` shows `v1.13.21` (`628cb31ffa79`) is the newest `v1.13.x` release upstream, and it is exactly
the pin, so there is no release-only-legal move inside the oldstable 1.13 line; the only move available is onto 1.14.

Five of the seven sing-box commits became permanent `not-applicable` rows, each on a proof that the code cannot run in
this build rather than on a statement about the production config:

- `42cae14c` — `common/tls/apple_client_platform.go` and its Objective-C half do not exist at the pin, and the node
builds `CGO_ENABLED=0` for linux.
- `6a7f11fc` — the fix bounds `skipJSONString` in `sagernet/sing`; the pinned `sing v0.8.14` has no such function and
filters comments with a state machine that does no slicing.
- `474aa5b5` — the bbolt database is opened only under `experimental.cache_file.enabled`, which `backend/singbox`
never sets. Corrected on 2026-11-29: `backend/singbox` passes a panel-supplied `cache_file` through and the fork
build opens it, so the row is `pending`; see
[State on 2026-11-28: the drift items of 2026-11-24](#state-on-2026-11-28-the-drift-items-of-2026-11-24).
- `f90999708232` — `JudgeFlow`, `PreMatchResult`, `PreMatchBypass`, `tun.FlowVerdict` and `tun.Port` exist neither at
the pin nor in the fork build; the 1.14 flow-verdict architecture postdates the pin.
- `288411b0` — this row's **reason was wrong and was rewritten**. It cited interface-bound rules and DHCP DNS and
omitted `protocol/direct/outbound.go`, which is the path that actually makes the unguarded call and is exactly what
the node runs. The verdict survives on a different fact: `sing-tun v0.8.15` `NewNetworkUpdateMonitor` fails only under
`runtime.GOOS == "android"`, so `InterfaceMonitor()` can never be nil on linux.

Two sing-box commits stayed `pending`, with their reasons corrected from an impossibility claim to a configuration
claim. `bea01fe8` and `18b03170` were both waived as "production runs only Hysteria2", but the build tags
`with_quic,with_utls,with_clash_api,with_v2ray_api,http2legacy` exclude only `dns/transport/dhcp`,
`protocol/tailscale` and `service/derp`: `protocol/http`, `protocol/mixed`, `protocol/socks`, `transport/v2rayhttp`
and `transport/v2raygrpclite` are all in the shipped binary, `backend/singbox` passes any other inbound through
untouched, and for `18b03170` the pre-fix code demonstrably still ships. Those are reachability arguments about the
panel's config, not build-level impossibilities, so they are held rather than called `not-applicable`. Each names its
own cheaper closure: refusing `http` and `mixed` inbounds, or refusing a v2ray `http` or `grpc` transport, would make
them provably inapplicable without the 1.14 move.

The five sing-box releases and both sing-quic releases stayed `pending` with dated reasons. The sing-quic pin is not
independently movable: the fork's sing-box requires `sing-quic v0.6.5` only as a label and `replace`s it with the
in-tree `third_party/sing-quic`, and requiring `v0.7.1` in a copy of `v1.13.21` fails to compile because MVS drags
`sing` forward and `sing-tun v0.8.15` breaks. Of the five 1.14 releases **only `v1.14.1` keeps both components on real
releases** — v1.14.0 wants `sing-quic v0.7.0-beta.4` and v1.14.2 to v1.14.4 want unreleased sing-quic commits — so
v1.14.1 is named as the target. It cannot be taken today: the fork's socket-buffer work does not apply to the 0.7
tree, sing-quic 0.7.0 deletes `congestion_bbr1` and `congestion_bbr2` and changes `NewBrutalSender`'s signature, and
upstream 0.7.x sizes the UDP buffers itself at 8 MiB without the kernel-grant check the fork added at 16 MiB.
Hysteria2 upload on Iranian consumer lines has to be re-measured before that rollout.

**14 further expired rows were removed as satisfied, not as inconvenient.** Every row whose reason was the xray
"breaking" project (`d7fa207` and the REALITY minimum-client changes) was checked against the current xray pin with
the GitHub compare API: `14e8ecfa`, `1bdb488c`, `228f1e13`, `45cf2898`, `50231eaf`, `52a412d9`, `5ca6f4b7`,
`7da5dae6`, `94ffd500`, `b26a91de`, `b4650360`, `b4f08981`, `b99c3e56` and `c5edc122` all report `behind` against
`676eaf66f8f0`, meaning the pin already contains them. The pin move took the work those rows were deferring, so they
waive nothing and are gone. The waiver file went from 128 rows to 111.

#### A security item the gate structurally cannot see

`GHSA-vvgj-x9jq-8cj9`, "quic-go: HTTP/3 QPACK Trailer Expansion Memory Exhaustion", medium, published 2026-06-03,
affects `github.com/quic-go/quic-go` up to 0.59.0 and is fixed in 0.59.1. The node's sing-box builds against
`github.com/sagernet/quic-go v0.59.0-sing-box-mod.4`, inside that range, and the pinned source still has the
unbounded path: `http3/headers.go` `parseHeaders` takes a `sizeLimit` and accounts for it, but `parseTrailers` takes
no limit and appends every field, and the `validateHeaderFieldNameAndValue` and `validateRegularHeaderField` helpers
the fix adds are absent. The node's Hysteria2 service runs an `http3.Server`, whose request path decodes trailers.

This was found by reading the advisory, the 0.59.1 fix and the pinned module's source. **It was not reproduced**, and
no exploit was attempted against a live endpoint, so the reachability claim is a code reading rather than a
measurement.

The gate cannot raise it on its own: advisories are keyed to the module path `github.com/quic-go/quic-go`, while the
build uses `github.com/sagernet/quic-go`, and no advisory is keyed to the sagernet path. `govulncheck` has the same
blind spot. Moving to sing-box `v1.14.1` would carry the fix in, through quic-go 0.61, which is a further reason to
prefer that release as the 1.14 target. Teaching the advisory query to follow a fork's upstream module path is a
separate change and is not made here; it is recorded so it is not lost.

### State on 2026-11-11: upstream #100 and #114 carried in upstream's own form

Upstream node heads checked with `git ls-remote` on 2026-11-11: `main` `739eab94a9343d9f0035baf7162796844109f4c4`
(`v0.5.7`, still the newest tag), `dev` `9ccd2638c7feb65e62c5350fba38b94809554b50`.

The panel's fork tracker counts a security fix as ported by design only if a fork commit it names carries at least one
of upstream's changed blocks as upstream wrote them. #100 was on main only in the fork's own form, and #114's two
`config_tobytes_test.go` tests only as copies rewritten with fork helpers in another file; both relied on an owner
decision that ends on 2026-11-20. Both now carry upstream's code.

- **#100** (`3be63e131890`, released in v0.5.5). `9f89151e` carries upstream's three `config/config_test.go` tests and
`4675fbcf` upstream's `API_KEY` block, both with upstream's author and date and its cherry-pick line. `Load` again
returns the config together with the error, as upstream does, and the fork's `fromEnv` split is gone. That contract was
checked against every caller of `config.Load`: `cmd/node/main.go` calls `log.Fatal` on the error before it reads the
config, `controller/rpc/preauth/apikey_test.go` returns on it, and `NewTestConfig` never looked at the error. In every
error case `ApiKey` is `uuid.Nil`, which both transports still refuse. With comment lines left out,
`config/config.go` now differs from upstream `v0.5.7` only by the fork's sing-box, OpenVPN and gRPC stream settings.
Evidence on go1.27.3, darwin/arm64: upstream's two rejection tests fail on `c807ed05`, the fork before `88162e2`
(`Load` accepts an unset, empty, malformed and all-zero key), and on main `7b1e62ba` only on the contract (no config
returned, a different message); all three pass on `4675fbcf`, and `TestLoadAcceptsValidAPIKey` passes on all three
commits. Removing the all-zero check makes `TestLoadRejectsInvalidAPIKey/all_zero` fail again. The node binary built at
`c807ed05` gets past `config.Load` with each bad key and stops only at the missing TLS certificate; built with this
change it exits 1 with `invalid API_KEY: API_KEY is not set`, `invalid API_KEY: invalid UUID length: 10` or
`invalid API_KEY: must not be the all-zero UUID`. The drift check reports `3be63e131890` as ported by its cherry-pick
line and said its waiver was no longer needed, so the row is gone.
- **#114** (`946ab6a5eb9d`, released in v0.5.5). `e49cbbae` renames `config_tobytes_race_test.go`, which held
`TestToBytesConcurrentCalls` and `TestToBytesWhileCloning`, to upstream's `config_tobytes_test.go`. `c936200a`
carries upstream's hunks of that file as upstream wrote them, with upstream's author, date and cherry-pick line: the
two import lines, the Shadowsocks 2022 fixture, `buildShadowsocksInbound` and
`TestToBytesStartsEmptyShadowsocks2022InboundsMultiUser`. `f02a59ac` adds `TestToBytesWritesOnlyRealShadowsocks2022Users`
with its key literal written `example-user-one-key`, because the pre-push secret guard refuses upstream's line,
whose key literal is user-one-password with no example marker (probed on 2026-11-11: `PASSWORD-LIKE`). The fork's
rewritten copies in `shadowsocks2022_tobytes_test.go` are gone; that file keeps the fork's placeholder lifecycle test.
With upstream's literal put back for one local run, the block from the fixture to the end of the file equals
upstream's #114 text line for line, comment and blank lines aside, and both tests pass. Removing the placeholder from
`wireClientsLocked` makes `TestToBytesStartsEmptyShadowsocks2022InboundsMultiUser` fail (`built as
*shadowsocks_2022.ServerConfig, want a multi-user server`) and makes the real-core
`TestShadowsocks2022InboundStartedWithoutUsers` fail: against the pinned, patched Xray 26.11.9 built for darwin/arm64
with `make build_xray`, the bare server key opened a connection and received data (2029865124 bytes in that run) and
the first `AddUser` failed. Restored, all three pass.

Three stale records were corrected in the same pass:

- The `36dc7a4` waiver said the fork had not taken #64. `c755202a` ported #64 on 2026-11-10 without upstream's
`.gitlab-ci.yml`, and no commit on main has added one.
- #105 (`25a8d7405142`) was written as released in `v0.5.6`. `git for-each-ref --contains` on the upstream tags lists
`v0.5.5`, `v0.5.6` and `v0.5.7`.
- The #121 and #122 rows still said `dev-only`. `v0.5.7` (`739eab9`, 2026-11-03) contains both, and `62059d0a` and
`bdd91efe` ported them the same day, after the release, with their `Upstream:` lines.

### State on 2026-11-28: upstream dev #136, #138 and the SIGHUP reload, and 81af68e

Upstream node heads on 2026-11-28 (`git fetch` of `main`, `dev` and the `v0.5.7` tag): `main`
`739eab94a9343d9f0035baf7162796844109f4c4` (`v0.5.7`, still the newest tag), `dev`
`3fa41478012f1f4d264dc69bf2f25f8addfbc6b4`. `dev` is five commits ahead of `main`: #120 (`689f2665`) and #124
(`9ccd2638`), already waived as dev-only, and three that no record named by SHA until now:

- `aa1c3ebe3081` (#136), golang.org/x/sys 0.49.0 to 0.50.0;
- `aba2d8108e1e` (#138), private node backends behind external TLS termination (`TLS_ENABLED`);
- `3fa41478012f`, the REST and gRPC TLS certificates reloaded on SIGHUP.

All three are dev-only. Under the release-only rule they are held, not ported: each has a row in the table above and a
`pending: dev-only` waiver until 2026-12-27, and the drift check turns each `UNPORTED` once an upstream tag contains
it. The check also reports two dependabot branch commits as `DEVONLY`, for information: `9208d106d1c9`, the branch
commit of #136, and `a35be6e8be91`, docker/login-action 4.7.0 to 4.8.0, merged nowhere upstream. Neither needs a
record until a release carries it. `DRIFT_COMPONENTS=node bash scripts/upstream_drift.sh` on this branch reports
`0 unported items across [node]`, with `81af68e5` `PORTED` and the three commits above `WAIVED`.

`81af68e5` (v0.5.7's dependency refresh) had no row either. The drift check counts it as ported through the
`Upstream:` line of `3bf215e8`, which took every module the commit bumps that was in the fork's graph on 2026-11-03.
That is no longer the whole commit: the xray-core module moves since `5464902a` brought seven of its modules into the
graph below upstream's versions, all linked into `cmd/node` (the table row lists them). This record states the gap;
it does not raise the modules, which belongs to a dependency change with its own govulncheck run.

Upstream Xray `main` renamed freedom's `finalRules` to `firewall` in `7daa8e4b6adb` (2026-11-18, #7281), 11 commits
after `v26.11.9`, the newest release on 2026-11-28. The private-target guard renders `finalRules` and `privateAllow`
for the held `v26.3.27` build, so nothing changes now; its `Retire when` entry names the rename for the pin move that
carries it.
