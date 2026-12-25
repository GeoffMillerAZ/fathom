# Reads YAML and JSON files with Psych (libyaml), a parser fathom does not use. It takes paths on stdin and prints
# one JSON line per file: [first line, last line] of the first document's root, and of every entry and item of each
# collection the root holds, under the root key that holds it. Positions and key names only.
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
    # An empty value has its mark at the next token, so the entry ends with its key.
    [flow ? mark_line(node, lines) : node.start_line, *node.children.map { |c| last_line(c, lines) }].compact.max
  end
end

# [first, last] of each pair of a mapping or item of a sequence, one based, with its key.
def parts(node, lines)
  case node
  when Psych::Nodes::Mapping
    node.children.each_slice(2).map { |k, v| [k, v, [k.start_line + 1, [last_line(k, lines), last_line(v, lines)].max + 1]] }
  when Psych::Nodes::Sequence
    node.children.map { |c| [nil, c, [c.start_line + 1, last_line(c, lines) + 1]] }
  else
    []
  end
end

$stdin.each_line(chomp: true) do |path|
  begin
    text = File.read(path, encoding: "UTF-8")
    lines = text.lines
    root = Psych.parse_stream(text).children.first&.children&.first
    sections = {}
    at = nil
    if root
      at = [root.start_line + 1, last_line(root, lines) + 1]
      parts(root, lines).each do |key, value, _|
        next unless key.is_a?(Psych::Nodes::Scalar)
        sections[key.value] = parts(value, lines).map { |p| p[2] }
      end
    end
    puts JSON.generate(path: path, root: at, sections: sections)
  rescue Psych::SyntaxError, ArgumentError
    puts JSON.generate(path: path, error: "syntax")
  end
end
