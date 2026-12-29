# jmap

## HTTP boundary

Authenticate the request and verify its content type before Process. Set
Capabilities to the extra URNs you implement. Enforce authorization and
capability use inside Handle for each call. A Problem aborts the whole
request before any calls. Otherwise return Response as JSON. Core/echo
is built in. A nil result and nil error signals an unknown method.

The envelope is read strictly. Property names are case-sensitive, and a
repeated `using`, `methodCalls` or `createdIds` is rejected as notJSON, so
no two parsers can disagree about the calls in a request. Unknown top-level
properties are ignored. A request need not list the core capability.
Core/echo is answered only when it does. Check `Call.Using` in Handle
before serving a method of any other capability. Problems carry status
400, or 413 for a request over MaxBytes.

## Method arguments

Call.Args uses JSON types, including json.Number for numbers. Top-level
keys beginning with # are replaced using results from earlier calls.
References accept RFC 6901 escapes and the JMAP array wildcard. Store new
IDs in Call.Created. Use Resolve only for properties defined as IDs.
A referenced value is copied, so a handler may alter its arguments without
changing an earlier response. One response read by several calls is
converted once per request.
A batch does not imply a database transaction. Check rights and state
again before changing a record.

## Query filters

Use `ParseFilter` on the filter value after resolving result references.
The decoder checks the fields allowed by the current method and returns
a typed condition. A missing filter is decoded as an empty condition.
Every branch is validated even when an earlier clause always matches.
By default the complete tree may contain 64 nodes and 12 levels. Set
`FilterLimits` to select a smaller budget for an expensive search.

Evaluate `Match` only on objects visible to the current account. A NOT
operator matches if none of its children match. Empty AND and NOT match,
and empty OR does not. The parser also exposes the tree for backends that
evaluate the conditions directly in their store.

## Sorting

Use `ParseSort(call.Args["sort"], 0)` for the shared syntax in RFC 8620.
The default limit is 16 comparators. Validate each property and any extra
`Arguments` against the method. Ignore the collation for numbers, booleans
and dates. A final comparison by object ID keeps page boundaries stable.

`Quota` (RFC 9425) and `Blob` (RFC 9404) are capability identifiers. They
are only advertised and handled when enabled by the application.

## Blob access

Use `ParseBlobSources` for each Blob/upload creation. Resolve each
`BlobID` with `Call.Resolve` and check permission before reading. Combine
sources in order. Reject the creation if `Range.Bounds` reports truncation
or the assembled size exceeds the storage limit.

For Blob/get, `ParseBlobGet` validates the projection and byte range.
Use `NeedsData` to skip content reads on metadata-only requests.
`Result` takes the full size and exactly the selected octets. It reports
truncation, selects the right text or binary representation and calculates
only the requested digests. Advertise `BlobDigests()` in the account
capabilities. Bound read and response costs across the whole batch.

## Bounds

By default the request is limited to 1 MiB and 16 calls. Keep responses and
property sets bounded in the handler. MaxResultBytes covers reference
expansion per call: the values put in place of its references, counted on
the encoded size without string escapes. The responses they are taken from
are not counted. This package implements the request layer of RFC 8620.
Storage, the session resource, push delivery, files and mail methods belong to the
application.

Call.Respond appends implicit method responses under the same call ID.
Use it synchronously, for example after EmailSubmission/set succeeds.

## Push notifications

NewPushRequest prepares an HTTPS POST for a PushVerification or StateChange
object. Set the lifetime in seconds. A nil PushKeys sends JSON over TLS and
is appropriate only for a trusted recipient. Otherwise pass the validated
p256dh and auth strings from the client. Encryption uses a new application
server key and salt per request. The single RFC 8291 record takes up to
3993 JSON bytes. An invalid key always fails, without a plaintext fallback.

Bind subscriptions to the authenticating credential. Keep URLs, keys and
verification codes private. Use a destination policy such as goloop/netguard
with no redirects, rate limits and a short timeout. Deliver one verification
request. Wait for a valid code before sending any further request. Stop when
the credential is revoked or expired. The package does not contact a server.
