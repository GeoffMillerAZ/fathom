# Reads YAML files with Psych (libyaml), a parser fathom does not use. It takes paths on stdin and prints one JSON
# line per file: the first and last lines of the first document, and of the outermost mapping entry and sequence item that
# start on each line. "multi" marks a node that holds a string written on more than one line. Lines only.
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

# [last line, holds a string over several lines], zero based.
def extent(node, lines, out)
  case node
  when Psych::Nodes::Scalar
    at = mark_line(node, lines)
    return [node.start_line, false] unless at
    [at, at > node.start_line]
  when Psych::Nodes::Alias
    [node.start_line, false]
  else
    flow = node.style == node.class::FLOW
    ends = [flow ? mark_line(node, lines) : node.start_line]
    multi = false
    node.children.each_slice(node.is_a?(Psych::Nodes::Mapping) ? 2 : 1) do |part|
      slot = nil
      start = part.first.start_line
      table = node.is_a?(Psych::Nodes::Mapping) ? out[:pairs] : out[:items]
      unless table.key?(start)
        table[start] = nil
        slot = start
      end
      got = part.map { |child| extent(child, lines, out) }
      # An empty value has its mark at the next token, so the entry ends with its key.
      last = got.map(&:first).max
      many = got.any? { |g| g[1] }
      table[slot] = [last, many] if slot
      ends << last
      multi ||= many
    end
    [ends.compact.max, multi]
  end
end

$stdin.each_line(chomp: true) do |path|
  text = File.read(path, encoding: "UTF-8")
  lines = text.lines
  begin
    doc = Psych.parse_stream(text).children.first
    root = doc&.children&.first
    out = { pairs: {}, items: {} }
    last, multi = root ? extent(root, lines, out) : [0, false]
    one = ->(t) { t.compact.to_h { |k, v| [k + 1, [v[0] + 1, v[1]]] } }
    puts JSON.generate(path: path, root_start: root && root.start_line + 1, root: [last + 1, multi], pairs: one.(out[:pairs]), items: one.(out[:items]))
  rescue Psych::SyntaxError, ArgumentError
    puts JSON.generate(path: path, error: "syntax")
  end
end
