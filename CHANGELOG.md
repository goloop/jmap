# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [1.0.1] - 2026-12-29

### Changed
- Result references copy the referenced value directly and convert a response once per request, which makes batches with references several times faster.
- The limit problem for `maxCallsInRequest` carries status 400, as in RFC 8620. An oversized request keeps 413.

### Fixed
- A request with a repeated `using`, `methodCalls` or `createdIds` property is rejected as notJSON instead of silently using the last one.
- Top-level property names are matched exactly, not case-insensitively.
- A request that does not list the core capability is no longer rejected with unknownCapability. Core/echo requires it.

## [1.0.0] - 2026-12-23

First release.

### Added
- Bounded dispatch of JMAP method calls with ordered responses, creation IDs and result references.
- Implicit responses in method order with `Call.Respond`.
- `ParseFilter` and `Filter.Match` for bounded, typed query filters (RFC 8620).
- `ParseSort` for comparators.
- Blob/upload source validation and Blob/get properties and ranges (RFC 9404).
- PushVerification and StateChange requests with optional aes128gcm content coding (RFC 8291).
- Capability URIs for vacation responses, quotas and blobs.
