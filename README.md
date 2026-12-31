# Pi Node Agent — SoloHost hardware identity prototype

This repository currently contains the first identity-service implementation.

## Endpoints

- `GET /healthz` — process health.
- `GET /identity` — hardware fingerprint, derived Agent ID and Ed25519 public key.

## Key behavior

At each process start, the agent reads available Linux DMI identifiers from
`/sys/class/dmi/id`, derives a deterministic Ed25519 seed in memory, and
exposes only the public key. The private key is not written to disk.

The process intentionally refuses to fall back to CPU model or MAC address
alone because those values are not unique or stable enough.

## Important security limitation

DMI UUIDs and serial numbers are identifiers, not secrets. Anyone who can read
or copy them can reproduce the same key. This prototype therefore provides
repeatable hardware-based identification, **not anti-cloning proof**. Strong
anti-cloning identity requires a hardware-protected non-exportable key (for
example TPM-backed attestation), which is not guaranteed to be accessible
inside a SoloHost container.

SoloHost runs the app in a Docker container. The container may see virtual
machine or container-level DMI values instead of the physical OEM machine.
If stable host DMI values are not exposed, startup fails closed rather than
silently assigning a weak identity.

## Build

```sh
docker build -t pi-node-agent:dev .
docker run --rm -p 8080:8080 pi-node-agent:dev
```

Open `http://localhost:8080/identity`.
