// Exercise every operation on the published Salable.SDK package.
//
// Modes:
//   pinned              new Salable(apiKey) — SDK pins version v1
//   explicit-v1         version: "v1"
//   no-version-header   same pin, version header removed before the request is sent

using System.Collections;
using System.Reflection;
using System.Text;
using System.Text.RegularExpressions;
using Microsoft.Kiota.Abstractions;

const string MissingId = "00000000-0000-0000-0000-000000000000";

var apiKey = LoadApiKey();
if (apiKey.Length == 0)
{
    Console.Error.WriteLine("set SALABLE_API_KEY or put it in .env");
    return 2;
}

var reports = new List<Report>();
foreach (var mode in new[] { "pinned", "explicit-v1", "no-version-header" })
{
    Console.WriteLine($"\n== {mode} ==");
    var report = await RunMode(mode, apiKey);
    Console.WriteLine($"  client.ApiVersion={report.ApiVersion}");
    PrintReport(report);
    reports.Add(report);
}

var problems = Compare(reports);
if (problems.Count > 0)
{
    Console.Error.WriteLine(string.Join('\n', problems));
    return 1;
}

Console.WriteLine("\nPinned and explicit v1 agree, and every method was exercised.");
return 0;

static string LoadApiKey()
{
    var value = Environment.GetEnvironmentVariable("SALABLE_API_KEY")?.Trim() ?? "";
    if (value.Length > 0)
    {
        return value;
    }

    var path = Path.Combine(AppContext.BaseDirectory, ".env");
    if (!File.Exists(path))
    {
        path = Path.Combine(Directory.GetCurrentDirectory(), ".env");
    }

    if (!File.Exists(path))
    {
        return "";
    }

    foreach (var line in File.ReadAllLines(path))
    {
        var trimmed = line.Trim();
        if (trimmed.Length == 0 || trimmed.StartsWith('#') || !trimmed.Contains('='))
        {
            continue;
        }

        var parts = trimmed.Split('=', 2);
        if (parts[0].Trim() == "SALABLE_API_KEY")
        {
            return parts[1].Trim().Trim('"').Trim('\'');
        }
    }

    return "";
}

static async Task<Report> RunMode(string mode, string apiKey)
{
    var probe = new ProbeHandler(mode == "no-version-header");
    var http = new HttpClient(probe);
    var client = mode == "explicit-v1"
        ? new Salable.Salable(apiKey, httpClient: http, version: "v1")
        : new Salable.Salable(apiKey, httpClient: http);
    var report = new Report(mode, client.ApiVersion);
    var operations = Discover(client.Api);
    operations.Sort((left, right) =>
    {
        int Rank(string name)
        {
            if (name == "api.subscriptions.get")
            {
                return 0;
            }

            if (name.Contains("subscriptions.by_id", StringComparison.Ordinal))
            {
                return 2;
            }

            return 1;
        }

        var rank = Rank(left.Name).CompareTo(Rank(right.Name));
        return rank != 0 ? rank : string.Compare(left.Name, right.Name, StringComparison.Ordinal);
    });

    var created = new Dictionary<string, string>();
    string? subscriptionId = null;
    foreach (var operation in operations)
    {
        var listed = operation.Verb == "get" && operation.Name.Contains("subscriptions.by_id", StringComparison.Ordinal)
            ? subscriptionId
            : null;
        try
        {
            var value = await operation.Call(listed);
            report.Results.Add(new Result(operation.Name, 200, "ok", ""));
            var itemId = CreatedId(value);
            if (operation.Name == "api.subscriptions.get" && itemId != null)
            {
                subscriptionId = itemId;
            }

            if (itemId != null && operation.Name.EndsWith(".post", StringComparison.Ordinal))
            {
                created[operation.Name] = itemId;
            }
        }
        catch (Exception error)
        {
            var status = StatusOf(error);
            report.Results.Add(new Result(
                operation.Name,
                status,
                status == 0 ? "fail" : "reached",
                Redact(error.GetBaseException().Message)));
        }
    }

    await Cleanup(client.Api, created);
    report.Versions = probe.Versions;
    return report;
}

static List<Operation> Discover(object root)
{
    var operations = new List<Operation>();
    var seen = new HashSet<string>(StringComparer.Ordinal);

    void Visit(object builder, string path)
    {
        if (!seen.Add(path))
        {
            return;
        }

        foreach (var method in builder.GetType().GetMethods(BindingFlags.Public | BindingFlags.Instance))
        {
            if (method.Name is not ("GetAsync" or "PostAsync" or "PutAsync" or "PatchAsync" or "DeleteAsync") || method.DeclaringType == typeof(object))
            {
                continue;
            }

            if (method.GetParameters().Any(parameter => parameter.GetCustomAttribute<ParamArrayAttribute>() != null))
            {
                continue;
            }

            var verb = method.Name[..^"Async".Length].ToLowerInvariant();
            var captured = method;
            operations.Add(new Operation($"{path}.{verb}", verb, listed => Invoke(builder, captured, listed)));
        }

        foreach (var property in builder.GetType().GetProperties(BindingFlags.Public | BindingFlags.Instance))
        {
            if (property.GetIndexParameters().Length > 0 || !IsRequestBuilder(property.PropertyType))
            {
                continue;
            }

            object? child;
            try
            {
                child = property.GetValue(builder);
            }
            catch (Exception)
            {
                continue;
            }

            if (child != null)
            {
                Visit(child, $"{path}.{Snake(property.Name)}");
            }
        }

        var indexer = builder.GetType().GetProperties(BindingFlags.Public | BindingFlags.Instance)
            .FirstOrDefault(property => property.GetIndexParameters().Length == 1 && IsRequestBuilder(property.PropertyType));
        if (indexer != null)
        {
            try
            {
                var child = indexer.GetValue(builder, [MissingId]);
                if (child != null)
                {
                    Visit(child, $"{path}.by_id");
                }
            }
            catch (Exception)
            {
                // Some indexers need a non-empty id of a different shape. Skip that branch.
            }
        }
    }

    Visit(root, "api");
    return operations;
}

static bool IsRequestBuilder(Type type) => type.Name.EndsWith("RequestBuilder", StringComparison.Ordinal);

static async Task<object?> Invoke(object builder, MethodInfo method, string? subscriptionId)
{
    var previous = SwapPathId(builder, subscriptionId);
    try
    {
        var arguments = new object?[method.GetParameters().Length];
        var parameters = method.GetParameters();
        for (var index = 0; index < parameters.Length; index++)
        {
            var parameter = parameters[index];
            if (parameter.ParameterType == typeof(CancellationToken))
            {
                arguments[index] = CancellationToken.None;
                continue;
            }

            if (parameter.ParameterType.IsGenericType && parameter.ParameterType.GetGenericTypeDefinition() == typeof(Action<>))
            {
                arguments[index] = subscriptionId == null && !NeedsQuery(builder)
                    ? null
                    : BindConfig(parameter.ParameterType, Template(builder), subscriptionId);
                continue;
            }

            if (parameter.HasDefaultValue && parameter.ParameterType != typeof(string))
            {
                arguments[index] = parameter.DefaultValue;
                continue;
            }

            arguments[index] = Body(parameter.ParameterType, method);
        }

        var result = method.Invoke(builder, arguments);
        if (result is Task task)
        {
            await task;
            var resultProperty = task.GetType().GetProperty("Result");
            return resultProperty?.GetValue(task);
        }

        return result;
    }
    finally
    {
        RestorePathId(builder, previous);
    }
}

static bool NeedsQuery(object builder)
{
    var template = Template(builder);
    return Regex.Matches(template, @"\{([A-Za-z_][A-Za-z0-9_]*)\}")
        .Select(match => match.Groups[1].Value)
        .Any(name => name is not "baseurl" and not "id");
}

static string Template(object builder)
{
    return Property(builder, "UrlTemplate")?.GetValue(builder) as string ?? "";
}

static (bool swapped, object? previous) SwapPathId(object builder, string? subscriptionId)
{
    if (subscriptionId == null)
    {
        return (false, null);
    }

    if (Property(builder, "PathParameters")?.GetValue(builder) is not IDictionary parameters)
    {
        return (false, null);
    }

    string? key = null;
    foreach (DictionaryEntry entry in parameters)
    {
        if (entry.Key is string name && entry.Value is string current && current == MissingId)
        {
            key = name;
            break;
        }
    }

    if (key == null)
    {
        return (false, null);
    }

    parameters[key] = subscriptionId;
    return (true, key);
}

static void RestorePathId(object builder, (bool swapped, object? previous) previous)
{
    if (!previous.swapped || previous.previous is not string key)
    {
        return;
    }

    if (Property(builder, "PathParameters")?.GetValue(builder) is IDictionary parameters)
    {
        parameters[key] = MissingId;
    }
}

static PropertyInfo? Property(object builder, string name)
{
    for (var type = builder.GetType(); type != null; type = type.BaseType)
    {
        var property = type.GetProperty(name, BindingFlags.Instance | BindingFlags.Public | BindingFlags.NonPublic | BindingFlags.DeclaredOnly);
        if (property != null)
        {
            return property;
        }
    }

    return null;
}

static Delegate BindConfig(Type actionType, string template, string? subscriptionId)
{
    var configType = actionType.GetGenericArguments()[0];
    var method = typeof(ConfigBinder).GetMethod(nameof(ConfigBinder.Bind), BindingFlags.Public | BindingFlags.Static)!
        .MakeGenericMethod(configType);
    return (Delegate)method.Invoke(null, [template, subscriptionId])!;
}

static object? Body(Type type, MethodInfo method)
{
    var actual = Nullable.GetUnderlyingType(type) ?? type;
    if (actual == typeof(string))
    {
        return "beta-sdk";
    }

    if (actual == typeof(MultipartBody) || actual.Name == "MultipartBody")
    {
        var body = new MultipartBody();
        body.AddOrReplacePart("file", "application/yaml", Encoding.UTF8.GetBytes("name: beta-sdk\n"));
        return body;
    }

    if (actual.IsGenericType && actual.GetGenericTypeDefinition() == typeof(IEnumerable<>))
    {
        return Array.CreateInstance(actual.GetGenericArguments()[0], 0);
    }

    if (typeof(IDictionary).IsAssignableFrom(actual))
    {
        return Activator.CreateInstance(actual);
    }

    var model = Activator.CreateInstance(actual) ?? throw new InvalidOperationException($"cannot construct {actual.Name}");
    FillModel(model);
    _ = method;
    return model;
}

static void FillModel(object model)
{
    foreach (var property in model.GetType().GetProperties(BindingFlags.Public | BindingFlags.Instance))
    {
        if (!property.CanWrite || property.GetIndexParameters().Length > 0)
        {
            continue;
        }

        if ((Nullable.GetUnderlyingType(property.PropertyType) ?? property.PropertyType) != typeof(string))
        {
            continue;
        }

        var lower = property.Name.ToLowerInvariant();
        if (lower is "name" or "email" || lower.Contains("url") || lower.Contains("uri"))
        {
            property.SetValue(model, Placeholder(property.Name));
        }
    }
}

static string Placeholder(string name)
{
    var lower = name.ToLowerInvariant();
    if (lower.Contains("email"))
    {
        return "beta-sdk@example.com";
    }

    if (lower.Contains("url") || lower.Contains("uri"))
    {
        return "https://example.com/beta-sdk";
    }

    return "beta-sdk";
}

static string? CreatedId(object? value)
{
    var seen = new HashSet<object>(ReferenceEqualityComparer.Instance);

    string? Walk(object? node)
    {
        if (node == null || node is string || node is ValueType)
        {
            return null;
        }

        if (!seen.Add(node))
        {
            return null;
        }

        var rawId = node.GetType().GetProperty("Id")?.GetValue(node);
        if (rawId is string identifier && identifier.Length > 0)
        {
            return identifier;
        }

        if (rawId is Guid guid && guid != Guid.Empty)
        {
            return guid.ToString();
        }

        var data = node.GetType().GetProperty("Data")?.GetValue(node);
        if (data != null && !ReferenceEquals(data, node))
        {
            var found = Walk(data);
            if (found != null)
            {
                return found;
            }
        }

        if (node is IEnumerable items)
        {
            foreach (var item in items)
            {
                var found = Walk(item);
                if (found != null)
                {
                    return found;
                }
            }
        }

        return null;
    }

    return Walk(value);
}

static async Task Cleanup(object api, Dictionary<string, string> created)
{
    var deletes = new Dictionary<string, string>
    {
        ["api.products.post"] = "Products",
        ["api.entitlements.post"] = "Entitlements",
        ["api.grantees.post"] = "Grantees",
        ["api.groups.post"] = "Groups",
        ["api.webhooks.post"] = "Webhooks",
    };
    foreach (var (name, id) in created)
    {
        if (!deletes.TryGetValue(name, out var propertyName))
        {
            continue;
        }

        try
        {
            var collection = api.GetType().GetProperty(propertyName)?.GetValue(api);
            var indexer = collection?.GetType().GetProperties().FirstOrDefault(property => property.GetIndexParameters().Length == 1);
            var item = indexer?.GetValue(collection, [id]);
            var delete = item?.GetType().GetMethod("DeleteAsync");
            if (delete?.Invoke(item, delete.GetParameters().Select(parameter => parameter.HasDefaultValue ? parameter.DefaultValue : null).ToArray()) is Task task)
            {
                await task;
            }
        }
        catch (Exception)
        {
            // Cleanup is best-effort. A failed delete does not change the call result.
        }
    }
}

static int StatusOf(Exception error)
{
    var current = error.GetBaseException();
    var code = current.GetType().GetProperty("ResponseStatusCode")?.GetValue(current);
    return code is int status ? status : 0;
}

static string Redact(string text)
{
    var redacted = Regex.Replace(text, "[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}", "{id}");
    redacted = Regex.Replace(redacted, @"\s+", " ");
    return redacted.Length > 180 ? redacted[..180] : redacted;
}

static string Snake(string name)
{
    var builder = new StringBuilder();
    for (var index = 0; index < name.Length; index++)
    {
        var character = name[index];
        if (char.IsUpper(character) && index > 0)
        {
            builder.Append('_');
        }

        builder.Append(char.ToLowerInvariant(character));
    }

    return builder.ToString();
}

static void PrintReport(Report report)
{
    var ok = report.Results.Count(result => result.Kind == "ok");
    var reached = report.Results.Count(result => result.Kind == "reached");
    var fail = report.Results.Count(result => result.Kind == "fail");
    foreach (var result in report.Results)
    {
        if (result.Kind == "fail")
        {
            Console.WriteLine($"  FAIL  {result.Name,-48} status={result.Status} {result.Detail}");
        }

        if (result.Status == 401 || result.Status >= 500)
        {
            Console.WriteLine($"  NOTE  {result.Name,-48} status={result.Status} {result.Detail}");
        }
    }

    var headers = string.Join(", ", report.Versions.Distinct().Select(value => value ?? "null"));
    Console.WriteLine($"  methods={report.Results.Count} ok={ok} reached={reached} fail={fail} version-headers=[{headers}]");
}

static List<string> Compare(List<Report> reports)
{
    var pinned = reports[0];
    var explicitMode = reports[1];
    var absent = reports[2];
    var problems = new List<string>();
    if (pinned.ApiVersion != Salable.Salable.PinnedApiVersion || explicitMode.ApiVersion != "v1")
    {
        problems.Add($"api_version pinned={pinned.ApiVersion} explicit={explicitMode.ApiVersion}");
    }

    var counts = reports.Select(report => report.Results.Count).Distinct().ToList();
    if (counts.Count != 1 || counts[0] == 0)
    {
        problems.Add($"method counts differ: {string.Join(",", reports.Select(report => report.Results.Count))}");
    }

    Console.WriteLine("\nPinned vs explicit v1 status differences:");
    var explicitBy = explicitMode.Results.ToDictionary(result => result.Name);
    var diffs = 0;
    foreach (var item in pinned.Results)
    {
        if (!explicitBy.TryGetValue(item.Name, out var other))
        {
            problems.Add($"missing from explicit-v1: {item.Name}");
            continue;
        }

        if (item.Kind != other.Kind)
        {
            problems.Add($"{item.Name} pinned={item.Status}/{item.Kind} explicit={other.Status}/{other.Kind}");
        }

        if (item.Status == other.Status)
        {
            continue;
        }

        diffs++;
        Console.WriteLine($"  {item.Name,-48} pinned={item.Status} explicit={other.Status}");
    }

    if (diffs == 0)
    {
        Console.WriteLine("  none");
    }

    var forwarded = absent.Versions.Distinct().ToList();
    if (forwarded.Count != 1 || forwarded[0] != null)
    {
        problems.Add($"no-version-header still sent [{string.Join(",", forwarded)}]");
    }

    if (!pinned.Versions.Contains(Salable.Salable.PinnedApiVersion))
    {
        problems.Add($"pinned client did not send version v1, saw [{string.Join(",", pinned.Versions.Distinct())}]");
    }

    foreach (var report in new[] { pinned, explicitMode })
    {
        foreach (var item in report.Results.Where(result => result.Kind == "fail"))
        {
            problems.Add($"{report.Mode} {item.Name} failed ({item.Status}) {item.Detail}");
        }
    }

    return problems;
}

sealed class ProbeHandler : DelegatingHandler
{
    public ProbeHandler(bool strip)
        : base(new HttpClientHandler())
    {
        Strip = strip;
    }

    public bool Strip { get; }

    public List<string?> Versions { get; } = [];

    protected override Task<HttpResponseMessage> SendAsync(HttpRequestMessage request, CancellationToken cancellationToken)
    {
        if (Strip)
        {
            request.Headers.Remove("version");
        }

        Versions.Add(request.Headers.TryGetValues("version", out var values) ? values.FirstOrDefault() : null);
        return base.SendAsync(request, cancellationToken);
    }
}

static class ConfigBinder
{
    public static Action<T> Bind<T>(string template, string? subscriptionId)
        where T : class, new()
    {
        return config =>
        {
            _ = subscriptionId;
            var queryProperty = typeof(T).GetProperty("QueryParameters");
            if (queryProperty == null || !queryProperty.CanWrite)
            {
                return;
            }

            var query = Activator.CreateInstance(queryProperty.PropertyType);
            if (query == null)
            {
                return;
            }

            var required = Regex.Matches(template, @"\{([A-Za-z_][A-Za-z0-9_]*)\}")
                .Select(match => match.Groups[1].Value)
                .Where(name => name is not "baseurl" and not "id")
                .ToHashSet(StringComparer.OrdinalIgnoreCase);
            foreach (var property in query.GetType().GetProperties(BindingFlags.Public | BindingFlags.Instance))
            {
                if (!property.CanWrite || property.PropertyType != typeof(string))
                {
                    continue;
                }

                if (!required.Contains(property.Name))
                {
                    continue;
                }

                property.SetValue(query, property.Name.Equals("status", StringComparison.OrdinalIgnoreCase) ? "disable" : "beta-sdk");
            }

            queryProperty.SetValue(config, query);
        };
    }
}

sealed record Result(string Name, int Status, string Kind, string Detail);

sealed class Report
{
    public Report(string mode, string apiVersion)
    {
        Mode = mode;
        ApiVersion = apiVersion;
    }

    public string Mode { get; }

    public string ApiVersion { get; }

    public List<Result> Results { get; } = [];

    public List<string?> Versions { get; set; } = [];
}

sealed record Operation(string Name, string Verb, Func<string?, Task<object?>> Call);
