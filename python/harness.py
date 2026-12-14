"""Exercise every method on the published salable-sdk package.

Modes:
  pinned              Salable(api_key) — SDK pins version v1
  explicit-v1         Salable(api_key, version="v1")
  no-version-header   same pin, version header removed before the request is sent
"""

from __future__ import annotations

import asyncio
import dataclasses
import enum
import importlib
import inspect
import os
import re
import sys
import typing
from collections.abc import Callable
from typing import Any

import httpx
from kiota_abstractions.api_error import APIError
from kiota_abstractions.base_request_configuration import RequestConfiguration
from kiota_abstractions.multipart_body import MultipartBody
from salable import PINNED_API_VERSION, ErrorResponseBody, Salable

HTTP_METHODS = {"get", "post", "put", "patch", "delete"}
MISSING_ID = "00000000-0000-0000-0000-000000000000"
REQUIRED_TEMPLATE = re.compile(r"\{([A-Za-z_][A-Za-z0-9_]*)\}")


class HeaderProbe(httpx.AsyncBaseTransport):
    def __init__(self, strip: bool) -> None:
        self.strip = strip
        self.versions: list[str | None] = []
        self._inner = httpx.AsyncHTTPTransport()

    async def handle_async_request(self, request: httpx.Request) -> httpx.Response:
        if self.strip:
            request.headers.pop("version", None)
        self.versions.append(request.headers.get("version"))
        return await self._inner.handle_async_request(request)

    async def aclose(self) -> None:
        await self._inner.aclose()


def load_api_key() -> str:
    value = os.environ.get("SALABLE_API_KEY", "").strip()
    if value:
        return value
    try:
        handle = open(".env", encoding="utf-8")
    except OSError:
        return ""
    with handle:
        for line in handle:
            line = line.strip()
            if not line or line.startswith("#") or "=" not in line:
                continue
            key, raw = line.split("=", 1)
            if key.strip() == "SALABLE_API_KEY":
                return raw.strip().strip("'\"")
    return ""


def status_of(error: BaseException) -> int:
    if isinstance(error, (ErrorResponseBody, APIError)):
        code = getattr(error, "response_status_code", None)
        return int(code) if isinstance(code, int) else 0
    return 0


def one_line(text: str) -> str:
    text = text.replace("\n", " ")
    return text[:180]


class Report:
    def __init__(self, mode: str) -> None:
        self.mode = mode
        self.api_version = ""
        self.versions: list[str | None] = []
        self.results: list[dict[str, Any]] = []

    def add(self, name: str, error: BaseException | None) -> None:
        if error is None:
            self.results.append({"name": name, "status": 200, "kind": "ok", "detail": ""})
            return
        status = status_of(error)
        kind = "fail" if status == 0 else "reached"
        self.results.append(
            {"name": name, "status": status, "kind": kind, "detail": str(error)}
        )

    def print(self) -> None:
        ok = reached = fail = 0
        for item in self.results:
            if item["kind"] == "ok":
                ok += 1
            elif item["kind"] == "reached":
                reached += 1
            else:
                fail += 1
                print(f"  FAIL  {item['name']:<48} status={item['status']} {one_line(item['detail'])}")
            if item["status"] == 401 or item["status"] >= 500:
                print(f"  NOTE  {item['name']:<48} status={item['status']} {one_line(item['detail'])}")
        headers = []
        for value in self.versions:
            if value not in headers:
                headers.append(value)
        print(
            f"  methods={len(self.results)} ok={ok} reached={reached} fail={fail} "
            f"version-headers={headers}"
        )


def _unwrap(annotation: Any) -> Any:
    origin = typing.get_origin(annotation)
    if origin is typing.Union:
        args = [item for item in typing.get_args(annotation) if item is not type(None)]
        if len(args) == 1:
            return args[0]
    return annotation


def _placeholder(annotation: Any) -> Any:
    annotation = _unwrap(annotation)
    origin = typing.get_origin(annotation)
    if origin in (list, typing.List):
        inner = typing.get_args(annotation)
        return [_placeholder(inner[0])] if inner else []
    if isinstance(annotation, type) and issubclass(annotation, enum.Enum):
        return next(iter(annotation))
    if annotation in (str, Any) or annotation is inspect.Signature.empty:
        return "beta-sdk"
    if isinstance(annotation, type):
        try:
            return annotation()
        except TypeError:
            return "beta-sdk"
    return "beta-sdk"


def _query_config(builder: Any, method: Callable[..., Any], subscription_id: str | None = None) -> Any:
    template = getattr(builder, "url_template", "") or ""
    required = {
        name
        for name in REQUIRED_TEMPLATE.findall(template)
        if name not in {"baseurl", "id"}
    }
    if not required:
        return None
    try:
        hints = typing.get_type_hints(method)
    except Exception:
        return None
    config_type = hints.get("request_configuration")
    if config_type is None:
        return None
    args = typing.get_args(config_type)
    if not args:
        return None
    query_type = args[0]
    if not dataclasses.is_dataclass(query_type):
        return None
    try:
        field_types = typing.get_type_hints(query_type)
    except Exception:
        field_types = {}
    query = query_type()
    mapper = getattr(query, "get_query_parameter", None)
    for field in dataclasses.fields(query_type):
        mapped = mapper(field.name) if callable(mapper) else field.name
        if subscription_id and "invoices" in template and mapped == "id":
            setattr(query, field.name, subscription_id)
            continue
        if mapped not in required and field.name not in required:
            continue
        setattr(query, field.name, _placeholder(field_types.get(field.name, str)))
    return RequestConfiguration(query_parameters=query)


def _snake(name: str) -> str:
    return re.sub(r"(?<!^)(?=[A-Z])", "_", name).lower()


def _model(class_name: str, method: Callable[..., Any]) -> Any:
    module_name = getattr(method, "__module__", "") or method.__func__.__module__
    parts = module_name.split(".")
    snake = _snake(class_name)
    candidates = []
    for index in range(len(parts), 1, -1):
        parent = ".".join(parts[:index])
        candidates.append(f"{parent}.{snake}")
    candidates.append(f"salable.sdk.models.{snake}")
    for name in candidates:
        try:
            module = importlib.import_module(name)
        except ModuleNotFoundError:
            continue
        factory = getattr(module, class_name, None)
        if isinstance(factory, type):
            return factory()
    raise ModuleNotFoundError(class_name)


def _body(method: Callable[..., Any]) -> Any:
    raw = inspect.signature(method).parameters["body"].annotation
    if not isinstance(raw, str):
        raw = getattr(raw, "__name__", str(raw))
    text = raw.strip().replace(" ", "")
    if text.startswith("Optional[") and text.endswith("]"):
        text = text[len("Optional[") : -1]
    if text in {"MultipartBody"}:
        body = MultipartBody()
        body.add_or_replace_part("file", "application/yaml", "name: beta-sdk\n")
        return body
    if text.startswith(("list[", "List[")) and text.endswith("]"):
        return []
    if text.startswith(("dict[", "Dict[")):
        return {}
    return _model(text, method)


def _uses_listed_subscription(operation: str, method_name: str) -> bool:
    return method_name == "get" and ".subscriptions.by_id" in operation


async def _call(builder: Any, method_name: str, subscription_id: str | None = None) -> Any:
    method = getattr(builder, method_name)
    params = getattr(builder, "path_parameters", None)
    previous_id = None
    if subscription_id and isinstance(params, dict) and "id" in params:
        previous_id = params["id"]
        params["id"] = subscription_id
    signature = inspect.signature(method)
    kwargs: dict[str, Any] = {}
    for name, param in signature.parameters.items():
        if name == "self":
            continue
        if name == "request_configuration" or param.default is None:
            if name == "request_configuration":
                kwargs[name] = _query_config(builder, method, subscription_id)
                continue
        if name == "body":
            kwargs[name] = _body(method)
            continue
        if param.default is inspect.Parameter.empty:
            kwargs[name] = subscription_id or MISSING_ID
    try:
        return await method(**kwargs)
    finally:
        if previous_id is not None and isinstance(params, dict):
            params["id"] = previous_id


def _navigators(builder: Any) -> list[tuple[str, Any]]:
    found: list[tuple[str, Any]] = []
    for name in dir(builder):
        if name.startswith("_") or name in {"with_url"} or name.startswith("to_"):
            continue
        member = getattr(builder, name)
        if inspect.iscoroutinefunction(member):
            continue
        if not callable(member):
            if hasattr(member, "url_template") and hasattr(member, "path_parameters"):
                found.append((name, member))
            continue
        try:
            signature = inspect.signature(member)
        except (TypeError, ValueError):
            continue
        params = [param for param in signature.parameters.values() if param.name != "self"]
        required = [param for param in params if param.default is inspect.Parameter.empty]
        if any(param.kind in (param.VAR_POSITIONAL, param.VAR_KEYWORD) for param in params):
            continue
        if len(required) > 1:
            continue
        if required and required[0].name not in {"id"}:
            continue
        try:
            child = member(MISSING_ID) if required else member()
        except Exception:
            continue
        if child is not None and hasattr(child, "request_adapter") and hasattr(child, "path_parameters"):
            found.append((name, child))
    return found


def discover(root: Any) -> list[tuple[str, Any, str]]:
    operations: list[tuple[str, Any, str]] = []
    seen: set[str] = set()

    def visit(builder: Any, path: str) -> None:
        if path in seen:
            return
        seen.add(path)
        for name in dir(builder):
            if name not in HTTP_METHODS:
                continue
            member = getattr(builder, name, None)
            if inspect.iscoroutinefunction(member):
                operations.append((f"{path}.{name}", builder, name))
        for name, child in _navigators(builder):
            visit(child, f"{path}.{name}")

    visit(root, "api")
    return operations


def _created_id(value: Any) -> str | None:
    seen: set[int] = set()

    def walk(node: Any) -> str | None:
        if node is None or isinstance(node, (str, bytes, int, float, bool)):
            return None
        marker = id(node)
        if marker in seen:
            return None
        seen.add(marker)
        identifier = getattr(node, "id", None)
        if isinstance(identifier, str) and identifier:
            return identifier
        data = getattr(node, "data", None)
        if data is not None and data is not node:
            found = walk(data)
            if found:
                return found
        if isinstance(node, (list, tuple)):
            for item in node:
                found = walk(item)
                if found:
                    return found
        return None

    return walk(value)


async def _cleanup(client: Salable, created: dict[str, str]) -> None:
    deletes = {
        "api.products.post": lambda item_id: client.api.products.by_id(item_id).delete(),
        "api.entitlements.post": lambda item_id: client.api.entitlements.by_id(item_id).delete(),
        "api.grantees.post": lambda item_id: client.api.grantees.by_id(item_id).delete(),
        "api.groups.post": lambda item_id: client.api.groups.by_id(item_id).delete(),
        "api.webhooks.post": lambda item_id: client.api.webhooks.by_id(item_id).delete(),
    }
    for name, item_id in created.items():
        deleter = deletes.get(name)
        if deleter is None:
            continue
        try:
            await deleter(item_id)
        except Exception:
            pass


async def run_mode(mode: str, api_key: str) -> Report:
    probe = HeaderProbe(strip=mode == "no-version-header")
    kwargs: dict[str, Any] = {"transport": probe}
    if mode == "explicit-v1":
        kwargs["version"] = "v1"
    report = Report(mode)
    async with Salable(api_key, **kwargs) as client:
        report.api_version = client.api_version
        operations = discover(client.api)
        operations.sort(key=lambda item: (".subscriptions.by_id" in item[0], item[0] != "api.subscriptions.get", item[0]))
        created: dict[str, str] = {}
        subscription_id: str | None = None
        for name, builder, method_name in operations:
            listed = subscription_id if _uses_listed_subscription(name, method_name) else None
            try:
                value = await _call(builder, method_name, listed)
                report.add(name, None)
                item_id = _created_id(value)
                if name == "api.subscriptions.get" and item_id:
                    subscription_id = item_id
                if item_id and name.endswith(".post"):
                    created[name] = item_id
            except Exception as error:
                report.add(name, error)
        await _cleanup(client, created)
    report.versions = probe.versions
    return report


def compare(reports: list[Report]) -> list[str]:
    pinned, explicit, absent = reports
    problems: list[str] = []
    if pinned.api_version != PINNED_API_VERSION or explicit.api_version != "v1":
        problems.append(
            f"api_version pinned={pinned.api_version!r} explicit={explicit.api_version!r}"
        )
    counts = {item.mode: len(item.results) for item in reports}
    if len(set(counts.values())) != 1 or not counts[pinned.mode]:
        problems.append(f"method counts differ: {counts}")
    print("\nPinned vs explicit v1 status differences:")
    pinned_by = {item["name"]: item for item in pinned.results}
    explicit_by = {item["name"]: item for item in explicit.results}
    diffs = 0
    for name, item in pinned_by.items():
        other = explicit_by.get(name)
        if other is None:
            problems.append(f"missing from explicit-v1: {name}")
            continue
        if item["kind"] != other["kind"]:
            problems.append(
                f"{name} pinned={item['status']}/{item['kind']} explicit={other['status']}/{other['kind']}"
            )
        if item["status"] != other["status"]:
            diffs += 1
            print(f"  {name:<48} pinned={item['status']} explicit={other['status']}")
    if diffs == 0:
        print("  none")
    forwarded = {value for value in absent.versions}
    if forwarded != {None}:
        problems.append(f"no-version-header still sent {sorted(str(v) for v in forwarded)}")
    if "v1" not in set(pinned.versions):
        problems.append(f"pinned client did not send version v1, saw {set(pinned.versions)}")
    absent_by = {item["name"]: item for item in absent.results}
    print("\nno-version-header status differences vs pinned:")
    absent_diffs = 0
    for name, item in pinned_by.items():
        other = absent_by.get(name)
        if other and item["status"] != other["status"]:
            absent_diffs += 1
            print(f"  {name:<48} pinned={item['status']} absent={other['status']}")
    if absent_diffs == 0:
        print("  none")
    for item in pinned.results:
        if item["kind"] == "fail":
            problems.append(f"pinned {item['name']} failed ({item['status']}) {one_line(item['detail'])}")
    for item in explicit.results:
        if item["kind"] == "fail":
            problems.append(
                f"explicit-v1 {item['name']} failed ({item['status']}) {one_line(item['detail'])}"
            )
    return problems


async def main() -> int:
    api_key = load_api_key()
    if not api_key:
        print("set SALABLE_API_KEY or put it in .env", file=sys.stderr)
        return 2
    reports = []
    for mode in ("pinned", "explicit-v1", "no-version-header"):
        print(f"\n== {mode} ==")
        report = await run_mode(mode, api_key)
        print(f"  client.api_version={report.api_version!r}")
        report.print()
        reports.append(report)
    problems = compare(reports)
    if problems:
        print("\n" + "\n".join(problems), file=sys.stderr)
        return 1
    print("\nPinned and explicit v1 agree, and every method was exercised.")
    return 0


if __name__ == "__main__":
    raise SystemExit(asyncio.run(main()))
