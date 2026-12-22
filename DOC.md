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
Storage, the session resource, push, files and mail methods belong to the
application.

Call.Respond appends implicit method responses under the same call ID.
Use it synchronously, for example after EmailSubmission/set succeeds.
