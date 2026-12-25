# Reads YAML files with Psych (libyaml), a parser fathom does not use. It takes paths on stdin and prints one JSON
# line per file: every key path and list item of every document as [path, first line, last line], from node marks.
require "psych"
require "json"

# libyaml's end mark is where the text stops, or, after a block scalar, where the next token starts. The node ends
# on the last line that holds text before the mark. An empty plain scalar says nothing.
def mark_line(node, lines)
  return nil if node.is_a?(Psych::Nodes::Scalar) && node.value.empty? && !node.quoted && node.start_line == node.end_line && node.start_column == node.end_column
  line = [node.end_line, lines.size - 1].min
  head = node.end_line < lines.size ? lines[line].to_s[0, node.end_column] : lines[line].to_s
  line -= 1 if head.strip.empty?
  line -= 1 while line > node.start_line && lines[line].to_s.strip.empty?
  line
end

def join(prefix, key)
  return "#{prefix}[#{key.dump}]" if key.empty? || key =~ /[.\[\]"[:space:]]|[^[:print:]]/
  prefix.empty? ? key : "#{prefix}.#{key}"
end

# The last line of node, zero based, or nil. Appends the paths under it.
def walk(node, prefix, lines, out)
  case node
  when Psych::Nodes::Scalar then mark_line(node, lines)
  when Psych::Nodes::Alias then throw :refused, "alias"
  else
    ends = [node.style == node.class::FLOW ? mark_line(node, lines) : nil]
    mapping = node.is_a?(Psych::Nodes::Mapping)
    node.children.each_slice(mapping ? 2 : 1).with_index do |part, i|
      key = part.first
      if mapping
        throw :refused, "key" unless key.is_a?(Psych::Nodes::Scalar)
        throw :refused, "merge" if key.value == "<<" && !key.quoted
        name = join(prefix, key.value)
      else
        name = "#{prefix}[#{i}]"
      end
      row = [name, key.start_line + 1, nil]
      out << row
      last = [key.start_line, walk(part.last, name, lines, out)].compact.max
      row[2] = last + 1
      ends << last
    end
    ends.compact.max
  end
end

$stdin.each_line(chomp: true) do |path|
  text = File.read(path, encoding: "UTF-8")
  lines = text.lines
  begin
    out = []
    refused = catch(:refused) do
      Psych.parse_stream(text).children.each { |doc| doc.children.each { |root| walk(root, "", lines, out) } }
      nil
    end
    puts JSON.generate(refused ? { path: path, error: refused } : { path: path, keys: out })
  rescue Psych::SyntaxError, ArgumentError
    puts JSON.generate(path: path, error: "syntax")
  end
end
