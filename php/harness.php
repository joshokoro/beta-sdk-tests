<?php

declare(strict_types=1);

use GuzzleHttp\Client;
use GuzzleHttp\Exception\RequestException;
use GuzzleHttp\HandlerStack;
use Http\Promise\Promise;
use Microsoft\Kiota\Abstractions\ApiException;
use Microsoft\Kiota\Abstractions\BaseRequestBuilder;
use Microsoft\Kiota\Abstractions\Enum;
use Microsoft\Kiota\Abstractions\MultiPartBody;
use Microsoft\Kiota\Abstractions\Serialization\ComposedTypeWrapper;
use Salable\Salable;

require __DIR__ . '/vendor/autoload.php';

const MISSING_ID = '00000000-0000-0000-0000-000000000000';
const HTTP_METHODS = ['get', 'post', 'put', 'patch', 'delete'];

function loadApiKey(): string
{
    $value = trim((string) getenv('SALABLE_API_KEY'));
    if ($value !== '') {
        return $value;
    }
    $path = __DIR__ . '/.env';
    if (!is_file($path)) {
        return '';
    }
    foreach (file($path, FILE_IGNORE_NEW_LINES) ?: [] as $line) {
        $line = trim($line);
        if ($line === '' || str_starts_with($line, '#') || !str_contains($line, '=')) {
            continue;
        }
        [$key, $raw] = explode('=', $line, 2);
        if (trim($key) === 'SALABLE_API_KEY') {
            return trim($raw, " \t\"'");
        }
    }

    return '';
}

function redact(string $text): string
{
    $text = preg_replace(
        '/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/i',
        '{id}',
        $text
    ) ?? $text;

    return substr(str_replace("\n", ' ', $text), 0, 180);
}

function statusOf(Throwable $error): int
{
    if ($error instanceof ApiException) {
        return $error->getResponseStatusCode();
    }
    if ($error instanceof RequestException && $error->getResponse() !== null) {
        return $error->getResponse()->getStatusCode();
    }

    return 0;
}

/** @param list<array{name: string, status: int, kind: string, detail: string}> $results */
function printReport(array $results, array $versions): void
{
    $ok = $reached = $fail = 0;
    foreach ($results as $item) {
        if ($item['kind'] === 'ok') {
            $ok++;
        } elseif ($item['kind'] === 'reached') {
            $reached++;
        } else {
            $fail++;
            echo sprintf("  FAIL  %-48s status=%d %s\n", $item['name'], $item['status'], $item['detail']);
        }
        if ($item['status'] === 401 || $item['status'] >= 500) {
            echo sprintf("  NOTE  %-48s status=%d %s\n", $item['name'], $item['status'], $item['detail']);
        }
    }
    $headers = array_values(array_unique($versions, SORT_REGULAR));
    $shown = array_map(static fn ($value) => $value === null ? 'null' : (string) $value, $headers);
    echo sprintf(
        "  methods=%d ok=%d reached=%d fail=%d version-headers=%s\n",
        count($results),
        $ok,
        $reached,
        $fail,
        json_encode($shown)
    );
}

function propertyValue(object $target, string $name): mixed
{
    $class = new ReflectionClass($target);
    while ($class !== false) {
        if ($class->hasProperty($name)) {
            $property = $class->getProperty($name);
            $property->setAccessible(true);

            return $property->getValue($target);
        }
        $class = $class->getParentClass();
    }

    return null;
}

function setProperty(object $target, string $name, mixed $value): void
{
    $class = new ReflectionClass($target);
    while ($class !== false) {
        if ($class->hasProperty($name)) {
            $property = $class->getProperty($name);
            $property->setAccessible(true);
            $property->setValue($target, $value);

            return;
        }
        $class = $class->getParentClass();
    }
}

function placeholder(ReflectionType|null $type, int $depth): mixed
{
    if (!$type instanceof ReflectionNamedType || $type->isBuiltin()) {
        $name = $type instanceof ReflectionNamedType ? $type->getName() : 'string';

        return match ($name) {
            'int' => 1,
            'float' => 1.0,
            'bool' => true,
            'array' => [],
            default => 'beta-sdk',
        };
    }
    $class = $type->getName();
    if (enum_exists($class)) {
        return $class::cases()[0];
    }
    if (!class_exists($class)) {
        return 'beta-sdk';
    }
    if (is_subclass_of($class, Enum::class)) {
        $constants = array_values((new ReflectionClass($class))->getConstants());

        return new $class((string) $constants[0]);
    }

    return makeInstance($class, $depth + 1);
}

function makeInstance(string $class, int $depth = 0): object
{
    if ($depth > 4) {
        return new $class();
    }
    $reflection = new ReflectionClass($class);
    $constructor = $reflection->getConstructor();
    $instance = $constructor === null || $constructor->getNumberOfRequiredParameters() === 0
        ? new $class()
        : $reflection->newInstanceArgs(array_map(
            static fn (ReflectionParameter $parameter) => placeholder($parameter->getType(), $depth),
            $constructor->getParameters()
        ));
    fill($instance, $depth);

    return $instance;
}

function fill(object $instance, int $depth): void
{
    if ($instance instanceof ComposedTypeWrapper) {
        $reflection = new ReflectionClass($instance);
        foreach ($reflection->getMethods(ReflectionMethod::IS_PUBLIC) as $method) {
            if (!str_starts_with($method->getName(), 'set') || $method->getNumberOfParameters() !== 1) {
                continue;
            }
            $type = $method->getParameters()[0]->getType();
            if (!$type instanceof ReflectionNamedType || $type->isBuiltin()) {
                continue;
            }
            $child = makeInstance($type->getName(), $depth + 1);
            if (method_exists($child, 'setName')) {
                $child->setName('beta-sdk');
            }
            $method->invoke($instance, $child);

            return;
        }

        return;
    }
    foreach ([
        'setName' => 'beta-sdk',
        'setUrl' => 'https://example.com/beta-sdk',
        'setEmail' => 'beta-sdk@example.com',
        'setGranteeId' => MISSING_ID,
        'setOwner' => MISSING_ID,
        'setValue' => 'beta-sdk',
        'setProductId' => MISSING_ID,
        'setIsActive' => true,
        'setId' => MISSING_ID,
    ] as $method => $value) {
        if (!method_exists($instance, $method)) {
            continue;
        }
        $parameter = (new ReflectionMethod($instance, $method))->getParameters()[0] ?? null;
        $type = $parameter?->getType();
        if ($type instanceof ReflectionNamedType && !$type->isBuiltin() && enum_exists($type->getName())) {
            $instance->{$method}($type->getName()::cases()[0]);
            continue;
        }
        $instance->{$method}($value);
    }
}

function makeBody(ReflectionParameter $parameter): mixed
{
    $type = $parameter->getType();
    if (!$type instanceof ReflectionNamedType) {
        return 'beta-sdk';
    }
    if ($type->getName() === 'array') {
        return [];
    }
    if ($type->getName() === MultiPartBody::class) {
        $body = new MultiPartBody();
        // Kiota's constructor uses random_bytes(), which is not a valid HTTP header token.
        $boundary = new ReflectionProperty(MultiPartBody::class, 'boundary');
        $boundary->setValue($body, 'beta-sdk-boundary');
        $body->addOrReplacePart('file', 'application/yaml', "name: beta-sdk\n");

        return $body;
    }
    if ($type->isBuiltin() || !class_exists($type->getName())) {
        return placeholder($type, 0);
    }

    return makeInstance($type->getName());
}

function queryConfig(object $builder, string $method, ?string $subscriptionId): ?object
{
    $template = (string) propertyValue($builder, 'urlTemplate');
    $reflection = new ReflectionMethod($builder, $method);
    foreach ($reflection->getParameters() as $parameter) {
        $type = $parameter->getType();
        if (!$type instanceof ReflectionNamedType || !str_ends_with($type->getName(), 'RequestConfiguration')) {
            continue;
        }
        $configClass = $type->getName();
        $config = new $configClass();
        if (!property_exists($config, 'queryParameters')) {
            return null;
        }
        $queryProperty = new ReflectionProperty($config, 'queryParameters');
        $queryType = $queryProperty->getType();
        if (!$queryType instanceof ReflectionNamedType || !class_exists($queryType->getName())) {
            return null;
        }
        $query = new ($queryType->getName())();
        $needed = false;
        if ($subscriptionId !== null && str_contains($template, 'invoices') && property_exists($query, 'id')) {
            $query->id = $subscriptionId;
            $needed = true;
        }
        if (preg_match_all('/\{([A-Za-z_][A-Za-z0-9_]*)(\*)?\}/', $template, $matches, PREG_SET_ORDER)) {
            foreach ($matches as $match) {
                if (($match[2] ?? '') === '*' || $match[1] === 'baseurl' || $match[1] === 'id') {
                    continue;
                }
                if (!property_exists($query, $match[1])) {
                    continue;
                }
                $property = new ReflectionProperty($query, $match[1]);
                $query->{$match[1]} = placeholder($property->getType(), 0);
                $needed = true;
            }
        }
        if (!$needed) {
            return null;
        }
        $config->queryParameters = $query;

        return $config;
    }

    return null;
}

function callOperation(object $builder, string $method, ?string $subscriptionId): mixed
{
    $reflection = new ReflectionMethod($builder, $method);
    $args = [];
    $template = (string) propertyValue($builder, 'urlTemplate');
    $previous = propertyValue($builder, 'pathParameters');
    $params = is_array($previous) ? $previous : [];
    $usesListed = $subscriptionId !== null
        && $method === 'get'
        && str_contains($template, '/subscriptions/{id}');
    if (str_contains($template, '{id}')) {
        $params['id'] = $usesListed ? $subscriptionId : (is_string($params['id'] ?? null) && $params['id'] !== '' ? $params['id'] : MISSING_ID);
        setProperty($builder, 'pathParameters', $params);
    }
    try {
        foreach ($reflection->getParameters() as $parameter) {
            $type = $parameter->getType();
            $typeName = $type instanceof ReflectionNamedType ? $type->getName() : '';
            if (str_ends_with($typeName, 'RequestConfiguration')) {
                $args[] = queryConfig($builder, $method, $subscriptionId);
                continue;
            }
            if ($parameter->isOptional() && $parameter->getName() !== 'body') {
                $args[] = $parameter->getDefaultValue();
                continue;
            }
            $args[] = makeBody($parameter);
        }
        $result = $builder->{$method}(...$args);
        if ($result instanceof Promise) {
            return $result->wait();
        }

        return $result;
    } finally {
        if ($usesListed) {
            setProperty($builder, 'pathParameters', $previous);
        }
    }
}

/** @return list<array{0: string, 1: object, 2: string}> */
function discover(object $root): array
{
    $operations = [];
    $seen = [];
    $visit = function (object $builder, string $path) use (&$visit, &$operations, &$seen): void {
        $marker = $builder::class . '|' . (string) propertyValue($builder, 'urlTemplate');
        if (isset($seen[$marker])) {
            return;
        }
        $seen[$marker] = true;
        $reflection = new ReflectionClass($builder);
        foreach ($reflection->getMethods(ReflectionMethod::IS_PUBLIC) as $method) {
            if ($method->isStatic() || $method->getDeclaringClass()->getName() === BaseRequestBuilder::class) {
                continue;
            }
            $name = $method->getName();
            if ($name === 'withUrl' || str_contains($name, 'RequestInformation')) {
                continue;
            }
            $return = $method->getReturnType();
            $returnName = $return instanceof ReflectionNamedType ? $return->getName() : '';
            if (in_array($name, HTTP_METHODS, true) && ($returnName === Promise::class || $returnName === 'mixed')) {
                $operations[] = [$path . '.' . $name, $builder, $name];
                continue;
            }
            $required = array_values(array_filter(
                $method->getParameters(),
                static fn (ReflectionParameter $parameter) => !$parameter->isOptional()
            ));
            if (count($required) > 1 || (isset($required[0]) && $required[0]->getName() !== 'id')) {
                continue;
            }
            if ($method->getNumberOfParameters() > 1) {
                continue;
            }
            try {
                $child = isset($required[0]) ? $builder->{$name}(MISSING_ID) : $builder->{$name}();
            } catch (Throwable) {
                continue;
            }
            if (is_object($child) && str_ends_with($child::class, 'RequestBuilder')) {
                $visit($child, $path . '.' . $name);
            }
        }
    };
    $visit($root, 'api');

    return $operations;
}

function createdId(mixed $value, int $depth = 0): ?string
{
    if ($depth > 6 || !is_object($value)) {
        return null;
    }
    if (method_exists($value, 'getId')) {
        $id = $value->getId();
        if (is_string($id) && $id !== '') {
            return $id;
        }
    }
    if (method_exists($value, 'getData')) {
        $data = $value->getData();
        if (is_array($data)) {
            foreach ($data as $item) {
                $id = createdId($item, $depth + 1);
                if ($id !== null) {
                    return $id;
                }
            }
        } else {
            return createdId($data, $depth + 1);
        }
    }

    return null;
}

/** @param array<string, string> $created */
function cleanup(Salable $client, array $created): void
{
    $paths = [
        'api.products.post' => fn (string $id) => $client->api->products()->byId($id)->delete()->wait(),
        'api.entitlements.post' => fn (string $id) => $client->api->entitlements()->byId($id)->delete()->wait(),
        'api.grantees.post' => fn (string $id) => $client->api->grantees()->byId($id)->delete()->wait(),
        'api.groups.post' => fn (string $id) => $client->api->groups()->byId($id)->delete()->wait(),
        'api.webhooks.post' => fn (string $id) => $client->api->webhooks()->byId($id)->delete()->wait(),
    ];
    foreach ($created as $name => $id) {
        if (!isset($paths[$name])) {
            continue;
        }
        try {
            $paths[$name]($id);
        } catch (Throwable) {
        }
    }
}

function probeClient(bool $strip, array &$versions): Client
{
    $stack = HandlerStack::create();
    $stack->push(static function (callable $handler) use ($strip, &$versions): callable {
        return static function ($request, array $options) use ($handler, $strip, &$versions) {
            if ($strip && $request->hasHeader('version')) {
                $request = $request->withoutHeader('version');
            }
            $versions[] = $request->hasHeader('version') ? $request->getHeaderLine('version') : null;

            return $handler($request, $options);
        };
    });

    return new Client(['handler' => $stack, 'timeout' => 30]);
}

/** @return array{mode: string, apiVersion: string, versions: list<string|null>, results: list<array{name: string, status: int, kind: string, detail: string}>} */
function runMode(string $mode, string $apiKey): array
{
    $versions = [];
    $client = new Salable(
        apiKey: $apiKey,
        httpClient: probeClient($mode === 'no-version-header', $versions),
        version: $mode === 'explicit-v1' ? 'v1' : null,
    );
    $operations = discover($client->api);
    usort($operations, static function (array $left, array $right): int {
        $rank = static fn (string $name): int => match (true) {
            $name === 'api.subscriptions.get' => 0,
            str_contains($name, 'subscriptions.byId') => 2,
            default => 1,
        };

        return [$rank($left[0]), $left[0]] <=> [$rank($right[0]), $right[0]];
    });
    $results = [];
    $created = [];
    $subscriptionId = null;
    foreach ($operations as [$name, $builder, $method]) {
        $listed = $method === 'get' && str_contains($name, 'subscriptions.byId') ? $subscriptionId : null;
        try {
            $value = callOperation($builder, $method, $listed);
            $results[] = ['name' => $name, 'status' => 200, 'kind' => 'ok', 'detail' => ''];
            $id = createdId($value);
            if ($name === 'api.subscriptions.get' && $id !== null) {
                $subscriptionId = $id;
            }
            if ($id !== null && str_ends_with($name, '.post')) {
                $created[$name] = $id;
            }
        } catch (Throwable $error) {
            $status = statusOf($error);
            $results[] = [
                'name' => $name,
                'status' => $status,
                'kind' => $status === 0 ? 'fail' : 'reached',
                'detail' => redact($error->getMessage()),
            ];
        }
    }
    cleanup($client, $created);

    return [
        'mode' => $mode,
        'apiVersion' => $client->apiVersion,
        'versions' => $versions,
        'results' => $results,
    ];
}

/** @param list<array{mode: string, apiVersion: string, versions: list<string|null>, results: list<array{name: string, status: int, kind: string, detail: string}>}> $reports */
function compare(array $reports): array
{
    [$pinned, $explicit, $absent] = $reports;
    $problems = [];
    if ($pinned['apiVersion'] !== Salable::PINNED_API_VERSION || $explicit['apiVersion'] !== 'v1') {
        $problems[] = sprintf(
            'apiVersion pinned=%s explicit=%s',
            $pinned['apiVersion'],
            $explicit['apiVersion']
        );
    }
    $counts = array_map(static fn (array $report) => count($report['results']), $reports);
    if (count(array_unique($counts)) !== 1 || $counts[0] === 0) {
        $problems[] = 'method counts differ: ' . json_encode($counts);
    }
    echo "\nPinned vs explicit v1 status differences:\n";
    $explicitBy = [];
    foreach ($explicit['results'] as $item) {
        $explicitBy[$item['name']] = $item;
    }
    $diffs = 0;
    foreach ($pinned['results'] as $item) {
        $other = $explicitBy[$item['name']] ?? null;
        if ($other === null) {
            $problems[] = 'missing from explicit-v1: ' . $item['name'];
            continue;
        }
        if ($item['kind'] !== $other['kind']) {
            $problems[] = sprintf(
                '%s pinned=%d/%s explicit=%d/%s',
                $item['name'],
                $item['status'],
                $item['kind'],
                $other['status'],
                $other['kind']
            );
        }
        if ($item['status'] !== $other['status']) {
            $diffs++;
            echo sprintf("  %-48s pinned=%d explicit=%d\n", $item['name'], $item['status'], $other['status']);
        }
    }
    if ($diffs === 0) {
        echo "  none\n";
    }
    $forwarded = array_unique($absent['versions'], SORT_REGULAR);
    if ($forwarded !== [null] && $forwarded !== []) {
        $problems[] = 'no-version-header still sent ' . json_encode(array_values($forwarded));
    }
    if (!in_array('v1', $pinned['versions'], true)) {
        $problems[] = 'pinned client did not send version v1, saw ' . json_encode(array_values(array_unique($pinned['versions'], SORT_REGULAR)));
    }
    foreach ($pinned['results'] as $item) {
        if ($item['kind'] === 'fail') {
            $problems[] = sprintf('pinned %s failed (%d) %s', $item['name'], $item['status'], $item['detail']);
        }
    }
    foreach ($explicit['results'] as $item) {
        if ($item['kind'] === 'fail') {
            $problems[] = sprintf('explicit-v1 %s failed (%d) %s', $item['name'], $item['status'], $item['detail']);
        }
    }

    return $problems;
}

$apiKey = loadApiKey();
if ($apiKey === '') {
    fwrite(STDERR, "set SALABLE_API_KEY or put it in .env\n");
    exit(2);
}

$reports = [];
foreach (['pinned', 'explicit-v1', 'no-version-header'] as $mode) {
    echo "\n== {$mode} ==\n";
    $report = runMode($mode, $apiKey);
    echo '  client.apiVersion=' . json_encode($report['apiVersion']) . "\n";
    printReport($report['results'], $report['versions']);
    $reports[] = $report;
}
$problems = compare($reports);
if ($problems !== []) {
    fwrite(STDERR, "\n" . implode("\n", $problems) . "\n");
    exit(1);
}
echo "\nPinned and explicit v1 agree, and every method was exercised.\n";
