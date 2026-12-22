# jmap

## HTTP boundary

Authenticate the request and verify its content type before Process. Set
Capabilities to the extra URNs you implement. Enforce authorization and
capability use inside Handle for each call. A Problem aborts the whole
request before any calls. Otherwise return Response as JSON. Core/echo
is built in. A nil result and nil error signals an unknown method.

## Method arguments

Call.Args uses JSON types, including json.Number for numbers. Top-level
keys beginning with # are replaced using results from earlier calls.
References accept RFC 6901 escapes and the JMAP array wildcard. Store new
IDs in Call.Created. Use Resolve only for properties defined as IDs.
A batch does not imply a database transaction. Check rights and state
again before changing a record.

## Bounds

By default the request is limited to 1 MiB and 16 calls. Keep responses and
property sets bounded in the handler. MaxResultBytes covers reference
expansion per call. This package implements the request layer of RFC 8620.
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
