# Reads Helm chart files with Psych (libyaml), a parser fathom does not use. It takes paths on stdin and prints one
# JSON line per file: [name, first line, last line] of every values key, or of the chart and its dependencies for a
# Chart.yaml. Names are dotted key paths and chart names. No other text of a file is printed.
require "psych"
require "json"

MAPPING = Psych::Nodes::Mapping
SCALAR = Psych::Nodes::Scalar
ALIAS = Psych::Nodes::Alias

def empty?(node)
  node.is_a?(SCALAR) && node.value.empty? && !node.quoted && node.start_line == node.end_line && node.start_column == node.end_column
end

# The zero-based last line that holds text before libyaml's end mark, which after a block scalar is at the next token.
def mark_line(node, lines)
  line = [node.end_line, lines.size - 1].min
  head = node.end_line < lines.size ? lines[line].to_s[0, node.end_column] : lines[line].to_s
  line -= 1 if head.strip.empty?
  line -= 1 while line > node.start_line && lines[line].to_s.strip.empty?
  line
end

def last_line(node, lines)
  return node.start_line if node.is_a?(ALIAS) || empty?(node)
  return mark_line(node, lines) if node.is_a?(SCALAR)
  return mark_line(node, lines) if node.style == node.class::FLOW
  node.children.reject { |c| empty?(c) }.map { |c| last_line(c, lines) }.push(node.start_line).max
end

def anchors(node, out)
  out[node.anchor] = node if !node.is_a?(ALIAS) && node.respond_to?(:anchor) && node.anchor
  (node.children || []).each { |c| anchors(c, out) } unless node.is_a?(SCALAR) || node.is_a?(ALIAS)
  out
end

def resolve(node, names)
  node.is_a?(ALIAS) ? names[node.anchor] : node
end

# The [key, value] pairs of a mapping as Helm sees them: its own, then those a merge key brings in.
def entries(map, names, depth)
  own, merged, seen = [], [], {}
  map.children.each_slice(2) do |k, v|
    if k.is_a?(SCALAR) && k.value == "<<" && !k.quoted
      next if depth > 8
      sources = resolve(v, names)
      sources = sources.is_a?(Psych::Nodes::Sequence) ? sources.children : [sources]
      sources.map { |s| resolve(s, names) }.each { |s| merged.concat(entries(s, names, depth + 1)) if s.is_a?(MAPPING) }
    else
      own << [k, v]
      seen[k.value] = true if k.is_a?(SCALAR)
    end
  end
  merged.each do |k, v|
    next if seen[k.value]
    own << [k, v]
    seen[k.value] = true
  end
  own
end

def walk(map, parent, depth, names, lines, out)
  return if depth > 8 || !map.is_a?(MAPPING)
  entries(map, names, depth).each do |k, v|
    next unless k.is_a?(SCALAR) && !k.value.empty?
    name = parent ? "#{parent}.#{k.value}" : k.value
    out << [name, k.start_line + 1, [k.start_line, empty?(v) ? 0 : last_line(v, lines)].max + 1]
    walk(v, name, depth + 1, names, lines, out)
  end
end

def chart(root, names, lines)
  pairs = root.children.each_slice(2).to_h { |k, v| [k.value, v] }
  return [] unless pairs["name"]
  out = [[resolve(pairs["name"], names).value, root.start_line + 1, last_line(root, lines) + 1]]
  list = resolve(pairs["dependencies"], names)
  return out unless list.is_a?(Psych::Nodes::Sequence)
  list.children.each do |entry|
    fields = resolve(entry, names)
    next unless fields.is_a?(MAPPING)
    name = fields.children.each_slice(2).find { |k, _| k.value == "name" }
    out << [resolve(name[1], names).value, entry.start_line + 1, last_line(entry, lines) + 1] if name
  end
  out
end

$stdin.each_line(chomp: true) do |path|
  text = File.read(path, encoding: "UTF-8")
  lines = text.lines
  begin
    root = Psych.parse_stream(text).children.first&.children&.first
    out = []
    if root.is_a?(MAPPING)
      names = anchors(root, {})
      if File.basename(path) == "Chart.yaml"
        out = chart(root, names, lines)
      else
        walk(root, nil, 1, names, lines, out)
      end
    end
    puts JSON.generate(path: path, symbols: out.sort_by { |n, a, b| [a, n, b] })
  rescue Psych::SyntaxError, ArgumentError
    puts JSON.generate(path: path, error: "syntax")
  end
end
