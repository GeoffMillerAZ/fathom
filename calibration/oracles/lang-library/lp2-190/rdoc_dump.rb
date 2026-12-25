# The installed Ruby's RDoc parser answers which comment each declaration has.
# Usage: ruby rdoc_dump.rb <root> <filelist>. Prints path, line (0 for a class or module), name, the comment's
# non-blank lines joined by \x01 (- is none) and RDoc's class, tab separated. The text is read to compare and
# is never stored in the repository.
require 'rdoc'
require 'tmpdir'

root, list = ARGV
options = RDoc::Options.new
options.verbosity = 0
File.readlines(list, chomp: true).each do |rel|
  store = RDoc::Store.new
  RDoc::TopLevel.reset if RDoc::TopLevel.respond_to?(:reset)
  top = store.add_file(rel)
  stats = RDoc::Stats.new(store, 1, 0)
  # RDoc's visibility switches hide declarations, they do not move comments: drop them so every
  # declaration is judged.
  switch = '[ \t]*:(?:nodoc|stopdoc|startdoc|enddoc):(?:[ \t]*all)?[ \t]*$'
  text = File.read(File.join(root, rel), encoding: 'UTF-8').scrub
  text = text.gsub(/^([ \t]*[^# \t\n].*?#)#{switch}/, '\1').gsub(/^([ \t]*#)#{switch}/, '\1')
  begin
    RDoc::Parser::Ruby.new(top, File.join(root, rel), text, options, stats).scan
  rescue StandardError, SystemStackError => e
    warn "#{rel}: #{e.class}"
    next
  end
  seen = {}
  walk = lambda do |m|
    next if seen[m.object_id]
    seen[m.object_id] = true
    (m.method_list + m.attributes + m.constants).each do |c|
      next unless c.file == top
      body = c.comment.respond_to?(:text) ? c.comment.text : c.comment.to_s
      puts [rel, c.line || 0, c.name, body.strip.empty? ? '-' : body.lines.map(&:strip).reject(&:empty?).join("\u0001"), c.class.name.split('::').last].join("\t")
    end
    m.classes_and_modules.each do |k|
      parts = k.respond_to?(:comment_location) ? Array(k.comment_location) : []
      mine = parts.select { |_, f| f == top }.map { |c, _| c.respond_to?(:text) ? c.text : c.to_s }
      body = mine.map(&:strip).reject(&:empty?).last
      puts [rel, 0, k.name, body ? body.lines.map(&:strip).reject(&:empty?).join("\u0001") : '-', k.class.name.split('::').last].join("\t")
      walk.call(k)
    end
  end
  walk.call(top)
end
