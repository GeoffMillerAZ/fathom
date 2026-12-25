# Reads Kubernetes YAML with Psych (libyaml), a parser fathom does not use. It takes paths on stdin and prints one
# JSON line per file: [identity, first line, last line, name line] of every document root and every entry of a
# List's `items` that has a kind and a name, from libyaml's node marks. Names and positions only.
require "psych"
require "json"

# libyaml's end mark is where the text stops, or, after a block scalar, where the next token starts.
def mark_line(node, lines)
  line = [node.end_line, lines.size - 1].min
  head = node.end_line < lines.size ? lines[line].to_s[0, node.end_column] : lines[line].to_s
  line -= 1 if head.strip.empty?
  line -= 1 while line > node.start_line && lines[line].to_s.strip.empty?
  line
end

def empty?(node)
  node.is_a?(Psych::Nodes::Scalar) && node.value.empty? && !node.quoted
end

def last_line(node, lines)
  case node
  when Psych::Nodes::Scalar then empty?(node) ? node.start_line : mark_line(node, lines)
  when Psych::Nodes::Alias then node.start_line
  else
    flow = node.style == node.class::FLOW
    ends = node.children.reject { |c| empty?(c) }.map { |c| last_line(c, lines) }
    [flow ? mark_line(node, lines) : node.start_line, *ends].max
  end
end

def pair(node, key)
  return nil unless node.is_a?(Psych::Nodes::Mapping)
  node.children.each_slice(2).to_a.reverse.find { |k, _| k.is_a?(Psych::Nodes::Scalar) && k.value == key }
end

def text(node, key)
  v = pair(node, key)&.last
  v.is_a?(Psych::Nodes::Scalar) && !v.value.empty? ? v.value : nil
end

def entry(node, lines)
  kind = text(node, "kind")
  meta = pair(node, "metadata")&.last
  name = text(meta, "name")
  return nil unless kind && name
  id = [kind, text(meta, "namespace"), name].compact.join("/")
  [id, node.start_line + 1, last_line(node, lines) + 1, pair(meta, "name").last.start_line + 1]
end

$stdin.each_line(chomp: true) do |path|
  begin
    source = File.read(path, encoding: "UTF-8")
    lines = source.lines
    entries = []
    Psych.parse_stream(source).children.each do |doc|
      root = doc.children.first
      next unless root.is_a?(Psych::Nodes::Mapping) && text(root, "apiVersion")
      entries << entry(root, lines)
      items = pair(root, "items")&.last
      entries.concat(items.children.map { |c| entry(c, lines) }) if items.is_a?(Psych::Nodes::Sequence)
    end
    puts JSON.generate(path: path, entries: entries.compact)
  rescue Psych::SyntaxError, ArgumentError
    puts JSON.generate(path: path, error: "syntax")
  end
end
