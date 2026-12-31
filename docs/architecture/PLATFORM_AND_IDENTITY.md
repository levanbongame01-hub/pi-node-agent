# Platform and Identity Architecture

## Cross-platform requirement

The Agent must build, test, and run on Windows and Linux. Shared protocol and business logic stay in Go packages. OS-specific hardware and secure-memory code must be isolated behind narrow interfaces and build-tagged implementations where required.

## Identity lifecycle

1. Enrollment selects exactly one supported identity anchor.
2. The selected source identifier is persisted as public metadata.
3. On every startup, the Agent reads only that selected anchor.
4. PTA-HWID-1 canonicalization and HKDF-SHA-256 derive the Ed25519 seed.
5. The identity helper derives the keypair and exposes only the public key and typed signing operations.
6. Startup compares the derived public key byte-for-byte with the enrolled public key.
7. Any missing anchor, mismatch, secure-memory failure, or missing/corrupt enrollment metadata leaves signing disabled.

## Security boundaries

Hardware serials and firmware identifiers are not secrets and may be spoofed or copied. Derivation provides repeatability, not proof of an unclonable physical device. Secure-memory locking reduces paging exposure but does not defend against a compromised kernel, administrator, firmware, or debugger.

## SoloHost/Docker open constraint

The deployment must establish how a container receives the real host anchor. Do not substitute container identity or silently fall back to a different source. Until the host-to-container access mechanism is validated on both Windows and Linux, the production hardware reader remains disabled.
