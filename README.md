# Pi Node Agent

Pi Node Agent is a cross-platform agent project. The required runtime platforms are **Windows and Linux**.

## Development status

The repository is being rebuilt from the current project requirements and the reviewed identity design in the legacy `Pi_Tracker_Agent` repository. Legacy implementation files are references only; they are not copied wholesale.

Current milestone:
- Go project scaffold.
- Windows/Linux CI matrix.
- Platform detection based only on Go's runtime platform information.
- Identity remains `NOT_ENROLLED` until a hardware anchor is enrolled and its derived public key is verified.

## Build and test

Requires Go 1.23 or newer.

```sh
go test ./...
go vet ./...
go build ./...
```

Run the development binary:

```sh
go run ./cmd/pi-node-agent
```

## Identity safety rules

- The Agent's cryptographic identity is its Ed25519 public/private key pair; there is no separate Agent ID.
- The hardware identity derivation design follows PTA-HWID-1 from the legacy project documentation.
- One enrolled hardware anchor is pinned for an identity. Startup must not silently switch to another anchor.
- Container IDs, hostnames, MAC addresses, IP addresses, CPU descriptions, and other mutable metadata are not substitute hardware anchors.
- If the enrolled anchor cannot be read or the derived public key does not match the enrolled public key, identity is unavailable and signing must fail closed.
- HKDF does not turn public hardware identifiers into secrets and does not prevent a capable attacker from cloning or spoofing those identifiers.

## Deployment constraint still under verification

A SoloHost/Docker container may not be able to read host SMBIOS or physical-disk serials by default. The hardware-reader implementation must only be enabled after the actual SoloHost deployment contract provides a verifiable, supported way to obtain the selected host anchor. The Agent must not fabricate an anchor when that access is unavailable.

## Supported operating systems

- Windows
- Linux

Platform-specific hardware access and secure-memory implementations will live behind OS-specific adapters while preserving one Go codebase and common protocol behavior.
