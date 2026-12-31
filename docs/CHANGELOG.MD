# Changelog
All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](http://keepachangelog.com/en/1.0.0/)
and this project adheres to [Semantic Versioning](http://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added

- Add password-only `tokens create`, `tokens list`, and `tokens revoke` commands for server automation credentials. The new secret appears once outside the CLI message log.
- Add `jobs all` and `jobs result` commands to inspect retained Agent task history and correlated output. Retrieved output is displayed without entering the CLI message log. Requires a server with the new RPC contract.

### Changed

- Update the gRPC client dependency to v1.86.0 to match the patched server transport for transfer RPCs.
- Breaking: upload/download require message v1.5.0, server v2.4.0, Agent v2.7.0 and CLI v1.4.0 supporting `merlin-file-transfer/1`, with no legacy fallback. Publish the message contract first, then server and Agent, then the CLI.
- Upload staging runs in the background and reads the CLI-host source incrementally. Add `--chunk-size BYTES` and `--` path handling to upload/download, plus `transfers`, `transfer JOB_ID`, and `transfer cancel JOB_ID` for staging, confirmed delivery and cleanup status. Downloads remain on the server.

### Fixed

- The `ja3` command accepts an optional failed-send rollback count, defaults to three, and supports `0` to disable automatic rollback for that change.

### Security

- Schedule weekly Dependabot checks for Go modules and GitHub Actions, with version-update pull requests targeting `dev`.
- Updated Go to 1.27.5 and golang.org/x/net to 0.65.0 to address reachable vulnerabilities in the CLI and its TLS gRPC dependency path.

## 1.1.5 - 2025-04-17

### Changed

- Upgraded the minimum version of go to v1.23
- Upgreaded the following libraries:
  - google.golang.org/grpc v1.63.2 => v1.71.1
  - google.golang.org/protobuf v1.33.0 => v1.36.6
  - github.com/fatih/color v1.16.0 => v1.18.0

## 1.1.4 - 2024-04-23

### Changed

- Upgraded golang.org/x/sys v0.18.0 => v0.19.0
- Upgraded google.golang.org/genproto/googleapis/rpc v0.0.0-20240401170217-c3f982113cda => v0.0.0-20240415180920-8c6c420018be
- Upgraded google.golang.org/grpc v1.63.0 => v1.63.2
- Upgraded github.com/rivo/uniseg v0.4.4 => v0.4.7

### Security

- [CVE-2023-45288](https://cve.mitre.org/cgi-bin/cvename.cgi?name=CVE-2023-45288) - Upgraded `golang.org/x/net` to v0.24.0

## 1.1.3 - 2024-04-04

### Changed

- upgraded github.com/google/uuid v1.5.0 => v1.6.0
- upgraded google.golang.org/grpc v1.60.1 => v1.63.0

### Security

- [CVE-2024-24786](https://cve.mitre.org/cgi-bin/cvename.cgi?name=CVE-2024-24786) - Upgraded `google.golang.org/protobuf` to v1.33.0

## 1.1.2 - 2023-12-26

### Added

- Added a Dockerfile for the CLI

### Changed

- Makefile used `DIR` variable and builds artifacts into a `bin` directory
- Upgraded:
  - `github.com/fatih/color` to `v1.16.0`
  - `github.com/google/uuid` to `v1.5.0`
  - `google.golang.org/grpc` to `1.60.1`
- Updated GitHub Action workflows

## 1.1.1 - 2023-12-14

### Added

- Attempt to recover broken gRPC message stream if lost

## 1.1.0 - 2023-11-04

### Added

- Added a `parrot` command to the CLI

## 1.0.0 - 2023-10-29

- Initial release
