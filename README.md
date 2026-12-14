# Beta SDK tests

Live checks against the Salable API for SDK builds that are candidates for a stable release.

Each language lives in its own module and installs the **published** package. It does not use a local checkout.

## Go

Published module: `github.com/salable/go-sdk` `v1.1.0` (latest tag on GitHub). That repo has no `beta` branch. Java, PHP, Python, Ruby, and .NET do.

The Go client always sends API version `v1` unless you pass `WithAPIVersion`. The harness runs every request builder method three times:

1. Default client (pinned `v1`, no `WithAPIVersion`).
2. Explicit `WithAPIVersion("v1")`.
3. Same client with the `version` header removed on the way out, so the server sees no version.

Reads use the first page of each collection, then fetch by id when one exists. Writes that would change existing subscriptions, promote a product to live, or delete someone else's records are sent with an id that is not in the account, so the call still goes through the SDK and the API. The harness creates its own product, entitlement, grantee, tier tag, group, and webhook, then deletes those.

```bash
cd golang
cp .env.example .env   # set SALABLE_API_KEY to a test secret key
go run .
```

A non-zero exit means the SDK could not build the request or decode the response, or the pinned client and the explicit `v1` client disagreed on whether a call failed that way. HTTP 4xx and 5xx are printed. A 401 on one route means that key is not allowed to call it. A 5xx is the server's response.
