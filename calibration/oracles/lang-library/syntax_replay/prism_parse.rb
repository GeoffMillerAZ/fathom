# frozen_string_literal: true

# Judges Ruby files with Prism, the parser `ruby -c` uses, and never runs one:
# one line of accepted or rejected per file. Needs a Ruby that bundles Prism.
require 'prism'
ARGV.each { |f| puts(Prism.parse_file(f).success? ? 'accepted' : 'rejected') }
