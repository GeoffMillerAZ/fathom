# usage: ruby writers.rb ROOT. Prints path, line, key and owner of every written environment key.
require "psych"

def map(n)
  return {} unless n.is_a?(Psych::Nodes::Mapping)
  n.children.each_slice(2).map { |k, v| [k.respond_to?(:value) ? k.value : "", [k, v]] }.to_h
end

def val(n, key)
  map(n).dig(key, 1)
end

def text(n)
  n.is_a?(Psych::Nodes::Scalar) ? n.value : ""
end

def items(n)
  n.is_a?(Psych::Nodes::Sequence) ? n.children : []
end

$sets = Hash.new { |h, k| h[k] = [] }
$from = []
$out = []

def walk(path, n, owner)
  if n.is_a?(Psych::Nodes::Mapping)
    owner = text(val(val(n, "metadata"), "name")) unless text(val(val(n, "metadata"), "name")).empty?
    items(val(n, "env")).each do |e|
      name = val(e, "name")
      $out << [path, name.start_line + 1, name.value, owner] if name
    end
    items(val(n, "envFrom")).each do |e|
      %w[configMapRef secretRef].each do |ref|
        name = val(val(e, ref), "name")
        $from << [path, name.start_line + 1, name.value, owner] if name
      end
    end
    if %w[ConfigMap Secret].include?(text(val(n, "kind")))
      %w[data stringData].each { |d| map(val(n, d)).each_key { |k| $sets[owner] << k } }
    end
  end
  (n.children || []).each { |c| walk(path, c, owner) } if n.respond_to?(:children)
end

def compose(path, doc)
  map(val(doc, "services")).each do |service, (_, body)|
    env = val(body, "environment")
    map(env).each { |k, (node, _)| $out << [path, node.start_line + 1, k, service] }
    items(env).each { |e| $out << [path, e.start_line + 1, text(e).split("=", 2)[0].to_s, service] }
  end
end

Dir.chdir(ARGV[0])
`git ls-files`.split("\n").sort.each do |path|
  next if path =~ %r{(^|/)(node_modules|vendor)/}
  if path =~ /\.ya?ml$/
    begin
      docs = Psych.parse_stream(File.read(path, encoding: "UTF-8")).children
    rescue StandardError
      next
    end
    docs.each do |d|
      compose(path, d.root) if d.root && val(d.root, "services")
      walk(path, d.root, "") if d.root
    end
  elsif File.basename(path) =~ /^(Dockerfile|Containerfile)|\.dockerfile$/
    cont = false
    File.read(path, encoding: "UTF-8").scrub.each_line.with_index(1) do |line, i|
      env = cont || line =~ /^\s*ENV\s/i
      next cont = false unless env
      body = line.sub(/^\s*ENV\s+/i, "").sub(/\\\s*$/, "")
      keys = body.scan(/(?:^|\s)([A-Za-z_]\w*)=(?:"[^"]*"|'[^']*'|\S*)/).flatten
      keys = [body[/^\s*([A-Za-z_]\w*)\s/, 1]].compact if keys.empty? && !cont
      keys.each { |k| $out << [path, i, k, ""] }
      cont = !!(line =~ /\\\s*$/)
    end
  end
end
$from.each { |path, line, set, owner| $sets[set].each { |k| $out << [path, line, k, owner] } }
$out.uniq.sort.each { |r| puts r.join("\t") if r[2] =~ /\A[A-Za-z_]\w*\z/ }
