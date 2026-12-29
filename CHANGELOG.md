# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [1.0.3] - 2026-12-29

### Fixed
- Count only the commas between elements and use the encoded length of each boolean and number. A result reference that fits exactly within `MaxResultBytes` now succeeds.

## [1.0.2] - 2026-12-29

### Fixed
- A result reference to a null value yields null. A handler that returned a nil list or object had it turned into an empty one in the next call.
- `MaxResultBytes` counts only the values put in place of references. The size of the referenced response was charged for some Go types and not for others, and against whatever the earlier references of the same call had left, so one request could pass or fail from run to run.
- A request that repeats a top-level property this package does not use is rejected as notJSON, like a repeated `using`.
- `Core/echo` in a request that does not name the core capability is answered with unknownMethod without asking the handler.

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
