# Reads Taskfiles and workflows with Psych (libyaml), a parser fathom does not use. It takes paths on stdin and
# prints one JSON line per file: [name, first line, last line] of every entry of the root's tasks or jobs mapping,
# from libyaml's node marks. Names and positions only.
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

def last_line(node, lines)
  case node
  when Psych::Nodes::Scalar then mark_line(node, lines)
  when Psych::Nodes::Alias then node.start_line
  else
    flow = node.style == node.class::FLOW
    [flow ? mark_line(node, lines) : node.start_line, *node.children.map { |c| last_line(c, lines) }].max
  end
end

$stdin.each_line(chomp: true) do |path|
  begin
    text = File.read(path, encoding: "UTF-8")
    lines = text.lines
    root = Psych.parse_stream(text).children.first&.children&.first
    entries = []
    if root.is_a?(Psych::Nodes::Mapping)
      section = path.include?(".github/workflows/") ? "jobs" : "tasks"
      root.children.each_slice(2) do |key, value|
        next unless key.is_a?(Psych::Nodes::Scalar) && key.value == section && value.is_a?(Psych::Nodes::Mapping)
        next if value.style == Psych::Nodes::Mapping::FLOW
        value.children.each_slice(2) do |k, v|
          next unless k.is_a?(Psych::Nodes::Scalar)
          entries << [k.value, k.start_line + 1, [last_line(k, lines), last_line(v, lines)].max + 1]
        end
      end
    end
    puts JSON.generate(path: path, entries: entries)
  rescue Psych::SyntaxError, ArgumentError
    puts JSON.generate(path: path, error: "syntax")
  end
end
