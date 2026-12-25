# frozen_string_literal: true

# Judges YAML with libyaml 0.2.5 through Psych.parse_stream and JSON with
# encoding/json (JSONVALID names the built ./jsonvalid). An alias with no
# anchor before it in its document is rejected, as libyaml's composer does.
# Tags are not resolved, so an unknown tag is no error. It loads no object.
gem 'psych', '3.3.4'
require 'psych'
abort "libyaml #{Psych::LIBYAML_VERSION}, want 0.2.5" unless Psych::LIBYAML_VERSION == '0.2.5'

def aliases_bound?(document)
  anchors = {}
  document.each do |node|
    next unless node.respond_to?(:anchor) && node.anchor
    return false if node.is_a?(Psych::Nodes::Alias) && !anchors[node.anchor]

    anchors[node.anchor] = true
  end
  true
end

ARGV.each do |f|
  if f.end_with?('.json')
    puts IO.popen([ENV.fetch('JSONVALID'), f], &:read)
    next
  end
  begin
    stream = Psych.parse_stream(File.binread(f).force_encoding('UTF-8'))
    puts(stream.children.all? { |d| aliases_bound?(d) } ? 'accepted' : 'rejected')
  rescue Psych::SyntaxError
    puts 'rejected'
  end
end
