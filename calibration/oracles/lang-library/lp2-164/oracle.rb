# Reads Kubernetes YAML with Psych (libyaml), a parser fathom does not use. It takes paths on stdin and prints one
# JSON line per file: [first line, last line] of every document root, of every entry of a root `items` list, and of
# every container list entry of the three pod paths. Fact keys carry their own marks by field path.
require "psych"
require "json"

# libyaml's end mark is where the text stops, or, after a block scalar, where the next token starts. The node ends
# on the last line that holds text before the mark.
def mark_line(node, lines)
  return nil if node.is_a?(Psych::Nodes::Scalar) && node.value.empty? && !node.quoted && node.start_line == node.end_line && node.start_column == node.end_column
  line = [node.end_line, lines.size - 1].min
  head = node.end_line < lines.size ? lines[line].to_s[0, node.end_column] : lines[line].to_s
  line -= 1 if head.strip.empty?
  line -= 1 while line > node.start_line && lines[line].to_s.strip.empty?
  line
end

# The last line of a node, zero based.
def last_line(node, lines)
  case node
  when Psych::Nodes::Scalar
    mark_line(node, lines) || node.start_line
  when Psych::Nodes::Alias
    node.start_line
  else
    flow = node.style == node.class::FLOW
    # An empty value has its mark at the next token, so it adds no line to its key.
    ends = node.children.reject { |c| empty?(c) }.map { |c| last_line(c, lines) }
    [flow ? mark_line(node, lines) : node.start_line, *ends].compact.max
  end
end

def empty?(node)
  node.is_a?(Psych::Nodes::Scalar) && node.value.empty? && !node.quoted
end

def get(node, *keys)
  keys.reduce(node) do |n, key|
    break nil unless n.is_a?(Psych::Nodes::Mapping)
    pair = n.children.each_slice(2).to_a.reverse.find { |k, _| k.is_a?(Psych::Nodes::Scalar) && k.value == key }
    pair && pair[1]
  end
end

def entries(node, lines)
  return [] unless node.is_a?(Psych::Nodes::Sequence)
  node.children.map { |c| [c.start_line + 1, last_line(c, lines) + 1] }
end

# LX-28 grades the mapping key, not the extent of its value. Keep only
# identity and marks for the fields the reader models. Never serialize the
# resource values, environment, command, probe headers or arguments.
def fact_key(out, mapping, field, prefix = "")
  return unless mapping.is_a?(Psych::Nodes::Mapping)
  mapping.children.each_slice(2) do |key, value|
    next unless key.is_a?(Psych::Nodes::Scalar) && key.value == field
    (out[prefix + field] ||= []) << [key.start_line + 1, key.end_line + 1]
    yield value if block_given?
  end
end

def container_keys(out, pod)
  %w[containers initContainers].each do |list|
    fact_key(out, pod, list) do |entries|
      next unless entries.is_a?(Psych::Nodes::Sequence)
      entries.children.each do |container|
        name = get(container, "name")
        next unless name.is_a?(Psych::Nodes::Scalar)
        prefix = list + "." + name.value + "."
        %w[requests limits].each do |group|
          values = get(container, "resources", group)
          %w[cpu memory ephemeral-storage].each do |field|
            fact_key(out, values, field, prefix + "resources." + group + ".")
          end
        end
        %w[livenessProbe readinessProbe startupProbe].each do |probe|
          fact_key(out, container, probe, prefix) do |checks|
            at = prefix + probe + "."
            %w[initialDelaySeconds periodSeconds timeoutSeconds successThreshold failureThreshold].each do |field|
              fact_key(out, checks, field, at)
            end
            %w[grpc httpGet tcpSocket].each do |handler|
              action = get(checks, handler)
              fact_key(out, action, "port", at)
              fact_key(out, action, "path", at) if handler == "httpGet"
            end
          end
        end
      end
    end
  end
end

$stdin.each_line(chomp: true) do |path|
  begin
    text = File.read(path, encoding: "UTF-8")
    lines = text.lines
    out = {path: path, documents: [], items: [], containers: [], facts: {}}
    Psych.parse_stream(text).children.each do |doc|
      root = doc.children.first
      next unless root.is_a?(Psych::Nodes::Mapping)
      out[:documents] << [root.start_line + 1, last_line(root, lines) + 1]
      fact_key(out[:facts], get(root, "spec"), "replicas")
      out[:items].concat(entries(get(root, "items"), lines))
      [["spec"], ["spec", "template", "spec"], ["spec", "jobTemplate", "spec", "template", "spec"]].each do |pod|
        container_keys(out[:facts], get(root, *pod))
        ["containers", "initContainers"].each { |list| out[:containers].concat(entries(get(root, *pod, list), lines)) }
      end
    end
    puts JSON.generate(out)
  rescue Psych::SyntaxError, ArgumentError
    puts JSON.generate(path: path, error: "syntax")
  end
end
