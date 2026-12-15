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

## Java

Published artifact: `app.salable:salable-sdk` `1.0.0-beta.6` on Maven Central. Requires JDK 17.

The client pins API version `v1` unless you pass `builder.version`. The harness calls the generated operations three times: the default client, `version("v1")`, and the same client with the `version` header removed. Subscription reads, including invoices, use the first subscription returned by the list call. Other writes that would change an existing record use an id that is not in the account.

```bash
cd java
cp .env.example .env   # set SALABLE_API_KEY to a test secret key
mvn -q compile exec:java
```

`SALABLE_API_KEY` can also be set in the environment instead of `java/.env`. A non-zero exit means the SDK could not build the request, or the pinned client and the explicit `v1` client disagreed. HTTP 4xx and 5xx are printed. A 401 on one route means that key is not allowed to call it. A 5xx is the server's response.

## Python

Published package: `salable-sdk` `0.1.0b2` on PyPI, pinned in `python/requirements.txt`. Requires Python 3.12.

The client pins API version `v1` unless you pass `version`. The harness discovers every generated request-builder method and calls it three times: the default client, `version="v1"`, and the same client with the `version` header removed. Subscription reads, including invoices, use the first subscription returned by the list call. Other writes that would change an existing record use an id that is not in the account. Collection creates that return an id are deleted afterward when the SDK exposes a delete for that resource.

```bash
cd python
python3.12 -m venv .venv
.venv/bin/pip install -r requirements.txt
cp .env.example .env   # set SALABLE_API_KEY to a test secret key
.venv/bin/python harness.py
```

`SALABLE_API_KEY` can also be set in the environment instead of `python/.env`. A non-zero exit means the SDK could not build the request, or the pinned client and the explicit `v1` client disagreed. HTTP 4xx and 5xx are printed. A 401 on one route means that key is not allowed to call it. A 5xx is the server's response.

## Ruby

Published gem: `salable-sdk` `1.0.0-beta.5` on RubyGems, pinned in `ruby/Gemfile` as `1.0.0.beta.5`. Requires Ruby 3.3.

The client pins API version `v1` unless you pass `version:`. The harness discovers every generated request-builder method and calls it three times: the default client, `version: "v1"`, and the same client with the `version` header removed. Subscription reads, including invoices, use the first subscription returned by the list call. Other writes that would change an existing record use an id that is not in the account. Collection creates that return an id are deleted afterward when the SDK exposes a delete for that resource.

```bash
cd ruby
bundle install
cp .env.example .env   # set SALABLE_API_KEY to a test secret key
bundle exec ruby harness.rb
```

`SALABLE_API_KEY` can also be set in the environment instead of `ruby/.env`. A non-zero exit means the SDK could not build the request, or the pinned client and the explicit `v1` client disagreed. HTTP 4xx and 5xx are printed. A 401 on one route means that key is not allowed to call it. A 5xx is the server's response.

## .NET

Published package: `Salable.SDK` `1.0.0-beta.5` on NuGet, pinned in `dotnet/Salable.BetaTests.csproj`. Requires the .NET 10 runtime, or a newer runtime that can roll forward.

Against `1.0.0-beta.5`, all 119 operations completed with 0 client failures in the default, explicit `v1`, and no-version-header modes (34 ok, 85 reached the server). Pinned and explicit `v1` agreed. API key list, get, and create return 401. Subscription invoices reach the server and return 500. The duplicate path-and-query `id` crash is gone. The .NET release workflow fast-forwards the local branch to origin before semantic-release, so a push to beta can publish to NuGet.

The client pins API version `v1` unless you pass `version`. The harness discovers every generated request-builder method and calls it three times: the default client, `version: "v1"`, and the same client with the `version` header removed. Subscription reads, including invoices, use the first subscription returned by the list call. Other writes that would change an existing record use an id that is not in the account.

```bash
cd dotnet
cp .env.example .env   # set SALABLE_API_KEY to a test secret key
dotnet run
```

`SALABLE_API_KEY` can also be set in the environment instead of `dotnet/.env`. A non-zero exit means the SDK could not build the request, or the pinned client and the explicit `v1` client disagreed. HTTP 4xx and 5xx are printed. A 401 on one route means that key is not allowed to call it. A 5xx is the server's response.
