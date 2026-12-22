# Changelog

## [Unreleased]

Validate Blob/upload sources and select Blob/get properties and ranges (RFC 9404).

Add ParseSort for JMAP comparators and the Quota and Blob capability URIs.

Add ParseFilter and Filter.Match for bounded, typed query filters (RFC 8620).

Prepare PushVerification and StateChange POST requests with optional
aes128gcm content coding and per-message keys (RFC 8291).

`jmap` dispatches JSON Meta Application Protocol method calls with ordered responses, creation IDs and result references.

Return implicit responses in method order with Call.Respond.

Expose the RFC 8621 vacation response capability as `Vacation`.
