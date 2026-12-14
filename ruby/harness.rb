# frozen_string_literal: true

# Exercise every method on the published salable-sdk gem.
#
# Modes:
#   pinned              Salable::Client.new — SDK pins version v1
#   explicit-v1         version: "v1"
#   no-version-header   same pin, version header removed before the request is sent

require 'faraday'
require 'salable'

MISSING_ID = '00000000-0000-0000-0000-000000000000'
HTTP_METHODS = %w[get post put patch delete].freeze

# Faraday runs this adapter after Salable::VersionHandler, so a strip here
# removes the header the SDK just set.
class HeaderProbe < Faraday::Adapter
  def initialize(app = nil, versions = nil, strip: false)
    super(app)
    @versions = versions
    @strip = strip
    @inner = Faraday::Adapter::NetHttp.new(app)
  end

  def call(env)
    env.request_headers.delete('version') if @strip
    @versions << (env.request_headers['version'] || env.request_headers['Version'])
    @inner.call(env)
  end
end

def load_api_key
  value = ENV.fetch('SALABLE_API_KEY', '').strip
  return value unless value.empty?

  path = File.expand_path('.env', __dir__)
  return '' unless File.file?(path)

  File.foreach(path) do |line|
    line = line.strip
    next if line.empty? || line.start_with?('#') || !line.include?('=')

    key, raw = line.split('=', 2)
    return raw.strip.delete_prefix('"').delete_suffix('"').delete_prefix("'").delete_suffix("'") if key.strip == 'SALABLE_API_KEY'
  end
  ''
end

def redact(text)
  text.to_s.gsub(/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/i, '{id}').gsub(/\s+/, ' ')[0, 180]
end

def status_of(error)
  if error.respond_to?(:response_status_code) && error.response_status_code
    return error.response_status_code.to_i
  end
  response = error.respond_to?(:response) ? error.response : nil
  if response.is_a?(Hash)
    status = response[:status] || response['status']
    return status.to_i if status
  elsif response.respond_to?(:status) && response.status
    return response.status.to_i
  end
  matched = error.message.to_s.match(/\A(\d{3})\b/)
  return matched[1].to_i if matched

  0
end

def url_template(builder)
  builder.instance_variable_get(:@url_template).to_s
end

def path_parameters(builder)
  builder.instance_variable_get(:@path_parameters)
end

def camel_to_snake(name)
  name.gsub(/([A-Z])/, '_\1').downcase
end

def assign(target, name, value)
  [name, camel_to_snake(name)].each do |candidate|
    writer = "#{candidate}="
    next unless target.respond_to?(writer)

    target.public_send(writer, value)
    return true
  end
  false
end

def query_class(builder, verb)
  needle = "#{verb.capitalize}QueryParameters"
  builder.class.constants.filter_map do |constant|
    klass = builder.class.const_get(constant)
    klass if klass.is_a?(Class) && klass.name.to_s.include?(needle)
  end.first
end

def query_config(builder, verb, subscription_id)
  klass = query_class(builder, verb)
  return nil unless klass

  query = klass.new
  template = url_template(builder)
  required = template.scan(/\{([A-Za-z_][A-Za-z0-9_]*)\}/).flatten - %w[baseurl id]
  required.each do |name|
    value = name == 'status' ? 'disable' : 'beta-sdk'
    assign(query, name, value)
  end
  assign(query, 'id', subscription_id) if subscription_id && template.include?('invoices')
  config = Object.new
  config.define_singleton_method(:query_parameters) { query }
  config.define_singleton_method(:headers) { nil }
  config.define_singleton_method(:options) { nil }
  config
end

def model_constant(name)
  const = name.split('_').map(&:capitalize).join
  Salable::SDK::Models.const_get(const)
end

def model_class(builder, verb)
  file = builder.method(verb).source_location&.first
  return nil unless file && File.file?(file)

  text = File.read(file)
  return :multipart if text.include?('multipart/form-data')

  response = text[/Models::(\w+)\.create_from_discriminator_value/, 1]
  names = text.scan(%r{require_relative '.*models/([a-z0-9_]+)'}).flatten
  chosen = names.find { |candidate| candidate.include?('request_schema') && !candidate.include?('error') }
  chosen ||= names.find do |candidate|
    const = candidate.split('_').map(&:capitalize).join
    const != response && const != 'ErrorResponseBody' && !candidate.start_with?('get_') && !candidate.include?('error')
  end
  return nil unless chosen

  model_constant(chosen)
rescue NameError
  nil
end

def fill_model(model)
  assign(model, 'name', 'beta-sdk')
  assign(model, 'url', 'https://example.com/beta-sdk')
  assign(model, 'email', 'beta-sdk@example.com')
  model
end

class JsonObject
  include MicrosoftKiotaAbstractions::Parsable

  def get_field_deserializers
    {}
  end

  def serialize(writer); end
end

def make_body(builder, verb)
  kind = model_class(builder, verb)
  if kind == :multipart
    body = MicrosoftKiotaAbstractions::MultipartBody.new
    boundary = body.instance_variable_get(:@boundary)
    body.instance_variable_set(:@boundary, 'beta-sdk-boundary') unless boundary.is_a?(String) && boundary.match?(/\A[\x21-\x7E]+\z/)
    body.add_or_replace_part('file', 'application/yaml', "name: beta-sdk\n")
    return body
  end
  return fill_model(kind.new) if kind

  JsonObject.new
end

def define_export_binary
  builder = Salable::SDK::Api::Products::Export::Item::ExportItemRequestBuilder
  return if builder.const_defined?(:Binary, false)

  builder.const_set(:Binary, lambda { |node|
    node.get_byte_array_value
  })
end

def uses_listed_subscription?(name, verb, template)
  verb == 'get' && template.include?('/subscriptions/{id}')
end

def call_operation(builder, verb, subscription_id)
  template = url_template(builder)
  params = path_parameters(builder)
  previous = nil
  if template.include?('{id}') && params.is_a?(Hash)
    previous = params['id']
    listed = uses_listed_subscription?(nil, verb, template) ? subscription_id : nil
    params['id'] = listed || (previous.is_a?(String) && !previous.empty? ? previous : MISSING_ID)
  end
  method = builder.method(verb)
  args = []
  method.parameters.each do |kind, name|
    next if kind == :opt && name == :request_configuration && args.any?

    case name
    when :body
      args << make_body(builder, verb)
    when :request_configuration
      config = query_config(builder, verb, subscription_id)
      args << config unless config.nil? && kind == :opt
    else
      args << (subscription_id || MISSING_ID) if kind == :req
    end
  end
  fiber = builder.public_send(verb, *args)
  fiber.resume
ensure
  params['id'] = previous if previous && params.is_a?(Hash)
end

def navigators(builder)
  found = []
  builder.public_methods(false).each do |name|
    label = name.to_s
    next if label.start_with?('to_') || label == 'with_url' || HTTP_METHODS.include?(label)

    method = builder.method(name)
    next if method.parameters.any? { |kind, _| %i[rest keyrest].include?(kind) }

    required = method.parameters.count { |kind, _| kind == :req }
    next if required > 1

    child = required == 1 ? builder.public_send(name, MISSING_ID) : builder.public_send(name)
    next unless child.respond_to?(:instance_variable_get) && child.instance_variable_defined?(:@url_template)

    found << [label, child]
  rescue StandardError
    next
  end
  found
end

def discover(root)
  operations = []
  seen = {}

  visit = lambda do |builder, path|
    key = "#{builder.class.name}|#{url_template(builder)}"
    return if seen[key]

    seen[key] = true
    HTTP_METHODS.each do |verb|
      operations << [path, verb, builder] if builder.respond_to?(verb)
    end
    navigators(builder).each do |name, child|
      visit.call(child, "#{path}.#{name}")
    end
  end
  visit.call(root, 'api')
  operations
end

def created_id(value, seen = {}.compare_by_identity)
  return nil if value.nil? || value.is_a?(String) || value.is_a?(Numeric) || value.is_a?(TrueClass) || value.is_a?(FalseClass)
  return nil if seen[value]

  seen[value] = true
  return value if value.is_a?(String)
  if value.respond_to?(:id)
    identifier = value.id
    return identifier if identifier.is_a?(String) && !identifier.empty?
  end
  if value.respond_to?(:data) && !value.data.equal?(value)
    found = created_id(value.data, seen)
    return found if found
  end
  if value.is_a?(Array)
    value.each do |item|
      found = created_id(item, seen)
      return found if found
    end
  end
  nil
end

def cleanup(client, created)
  deleters = {
    'api.products.post' => ->(id) { client.api.products.by_id(id).delete.resume },
    'api.entitlements.post' => ->(id) { client.api.entitlements.by_id(id).delete.resume },
    'api.grantees.post' => ->(id) { client.api.grantees.by_id(id).delete.resume },
    'api.groups.post' => ->(id) { client.api.groups.by_id(id).delete.resume },
    'api.webhooks.post' => ->(id) { client.api.webhooks.by_id(id).delete.resume }
  }
  created.each do |name, id|
    deleter = deleters[name]
    next unless deleter

    deleter.call(id)
  rescue StandardError
    nil
  end
end

def probe_client(api_key, mode, versions)
  connection = Faraday::Connection.new(nil, request: { timeout: 45, open_timeout: 45 }) do |builder|
    builder.adapter HeaderProbe, versions, strip: mode == 'no-version-header'
  end
  options = { http_client: connection }
  options[:version] = 'v1' if mode == 'explicit-v1'
  Salable::Client.new(api_key, **options)
end

def run_mode(mode, api_key)
  versions = []
  define_export_binary
  client = probe_client(api_key, mode, versions)
  operations = discover(client.api)
  operations.sort_by! do |path, verb, _builder|
    name = "#{path}.#{verb}"
    rank = if name == 'api.subscriptions.get'
             0
           elsif name.include?('subscriptions.by_id')
             2
           else
             1
           end
    [rank, name]
  end
  results = []
  created = {}
  subscription_id = nil
  operations.each do |path, verb, builder|
    name = "#{path}.#{verb}"
    listed = verb == 'get' && name.include?('subscriptions.by_id') ? subscription_id : nil
    begin
      value = call_operation(builder, verb, listed)
      results << { name: name, status: 200, kind: 'ok', detail: '' }
      item_id = created_id(value)
      subscription_id = item_id if name == 'api.subscriptions.get' && item_id
      created[name] = item_id if item_id && name.end_with?('.post')
    rescue StandardError => error
      status = status_of(error)
      results << {
        name: name,
        status: status,
        kind: status.zero? ? 'fail' : 'reached',
        detail: redact(error.message)
      }
    end
  end
  cleanup(client, created)
  { mode: mode, api_version: client.api_version, versions: versions, results: results }
end

def print_report(results, versions)
  ok = results.count { |item| item[:kind] == 'ok' }
  reached = results.count { |item| item[:kind] == 'reached' }
  fail = results.count { |item| item[:kind] == 'fail' }
  results.each do |item|
    puts format('  FAIL  %-48s status=%d %s', item[:name], item[:status], item[:detail]) if item[:kind] == 'fail'
    if item[:status] == 401 || item[:status] >= 500
      puts format('  NOTE  %-48s status=%d %s', item[:name], item[:status], item[:detail])
    end
  end
  shown = versions.uniq.map { |value| value.nil? ? 'null' : value }
  puts format('  methods=%d ok=%d reached=%d fail=%d version-headers=%s', results.length, ok, reached, fail, shown.inspect)
end

def compare(reports)
  pinned, explicit, absent = reports
  problems = []
  unless pinned[:api_version] == Salable::PINNED_API_VERSION && explicit[:api_version] == 'v1'
    problems << "api_version pinned=#{pinned[:api_version]} explicit=#{explicit[:api_version]}"
  end
  counts = reports.map { |report| report[:results].length }
  problems << "method counts differ: #{counts.inspect}" if counts.uniq.length != 1 || counts.first.zero?
  puts "\nPinned vs explicit v1 status differences:"
  explicit_by = explicit[:results].to_h { |item| [item[:name], item] }
  diffs = 0
  pinned[:results].each do |item|
    other = explicit_by[item[:name]]
    if other.nil?
      problems << "missing from explicit-v1: #{item[:name]}"
      next
    end
    if item[:kind] != other[:kind]
      problems << "#{item[:name]} pinned=#{item[:status]}/#{item[:kind]} explicit=#{other[:status]}/#{other[:kind]}"
    end
    next if item[:status] == other[:status]

    diffs += 1
    puts format('  %-48s pinned=%d explicit=%d', item[:name], item[:status], other[:status])
  end
  puts '  none' if diffs.zero?
  forwarded = absent[:versions].uniq
  problems << "no-version-header still sent #{forwarded.inspect}" unless forwarded == [nil] || forwarded.empty?
  problems << "pinned client did not send version v1, saw #{pinned[:versions].uniq.inspect}" unless pinned[:versions].include?('v1')
  [pinned, explicit].each do |report|
    report[:results].each do |item|
      next unless item[:kind] == 'fail'

      problems << "#{report[:mode]} #{item[:name]} failed (#{item[:status]}) #{item[:detail]}"
    end
  end
  problems
end

if __FILE__ == $PROGRAM_NAME
  api_key = load_api_key
  if api_key.empty?
    warn 'set SALABLE_API_KEY or put it in .env'
    exit 2
  end

  reports = %w[pinned explicit-v1 no-version-header].map do |mode|
    puts "\n== #{mode} =="
    report = run_mode(mode, api_key)
    puts "  client.api_version=#{report[:api_version].inspect}"
    print_report(report[:results], report[:versions])
    report
  end
  problems = compare(reports)
  if problems.any?
    warn problems.join("\n")
    exit 1
  end
  puts "\nPinned and explicit v1 agree, and every method was exercised."
end
