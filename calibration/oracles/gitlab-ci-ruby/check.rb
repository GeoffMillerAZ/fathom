#!/usr/bin/env ruby
# frozen_string_literal: true

# check.rb grades `fathom-lang check` on GitLab CI files against libyaml as
# GitLab's loader drives it (lib/gitlab/config/loader/yaml.rb: Psych.safe_load,
# aliases on, the !reference tag). Bench-only; it copies no subject into the
# repository: the originals are read from checkouts and the mutants are written
# under -w, both outside the repository.
#
#   ruby check.rb BINARY WORK CHECKOUT...
require 'yaml'
require 'json'
require 'digest'
require 'fileutils'
require 'open3'

bin, work, *roots = ARGV
abort 'usage: check.rb BINARY WORK CHECKOUT...' if roots.empty?

class Reference
  def init_with(_coder) = nil
end
Psych.add_tag('!reference', Reference)

# accepted, rejected (a parse failure) or other (parsed, then refused by the
# safe loader: not a syntax verdict).
def judge(src)
  Psych.parse_stream(src)
  src.split(/^---\s+/, 3).each do |doc|
    YAML.safe_load(doc, permitted_classes: [Symbol, Reference], permitted_symbols: [], aliases: true)
  end
  'accepted'
rescue Psych::SyntaxError, Psych::AnchorNotDefined
  'rejected'
rescue Psych::Exception, ArgumentError, TypeError
  'other'
end

# The four LX-3 edit classes, at up to two sites each, chosen by digest.
def mutants(src)
  pick = lambda do |sites, kind|
    sites.sort_by { |s| Digest::SHA256.hexdigest("#{kind}:#{s}:#{src.bytesize}") }.first(2)
  end
  at = ->(re) { src.enum_for(:scan, re).map { Regexp.last_match.begin(0) } }
  out = []
  pick.call(at.call(/["'\]\}]/), 'close').each { |i| out << ['close', src[0...i] + src[(i + 1)..]] }
  pick.call(at.call(/(?<=\w)\w(?=\w)/), 'trunc').each { |i| out << ['trunc', src[0...i]] }
  pick.call(at.call(/^\s*[\w.-]+:/), 'stray').each_with_index do |i, n|
    j = src.index(':', i)
    out << ['stray', src[0..j] + [' ]', ' @'][n] + src[(j + 1)..]]
  end
  pick.call(at.call(/: |^\s*- /), 'op').each do |i|
    op = src[i..][/\A(\s*- |: )/]
    out << ['op', src[0...i] + op + op.lstrip + src[(i + op.length)..]]
  end
  out
end

files = roots.sort.flat_map do |root|
  Dir.glob(['**/.gitlab-ci.{yml,yaml}', '**/*.gitlab-ci.{yml,yaml}', '.gitlab/ci/**/*.{yml,yaml}'],
           File::FNM_DOTMATCH, base: root).uniq.sort.map { |f| [File.join(root, f), File.join(File.basename(root), f)] }
end
files.select! { |f, _| File.file?(f) && !File.symlink?(f) }

FileUtils.mkdir_p(work)
cases = []
files.each do |f, key|
  src = File.binread(f).force_encoding('UTF-8')
  next unless src.valid_encoding?

  id = Digest::SHA256.hexdigest(key)[0, 12]
  [['original', src], *mutants(src)].each_with_index do |(kind, body), n|
    name = "#{id}-#{n}.gitlab-ci.yml"
    File.binwrite(File.join(work, name), body)
    cases << { name: name, kind: kind, native: judge(body), source: key }
  end
end

verdicts = {}
cases.map { |c| c[:name] }.each_slice(200) do |names|
  out, = Open3.capture2(bin, 'check', '-root', work, *names)
  JSON.parse(out)['files'].each { |r| verdicts[r['path']] = r }
end

n = Hash.new(0)
odd = []
cases.each do |c|
  v = verdicts.fetch(c[:name])
  saw = if !v['checked'] || v['dialect'] != 'gitlab-ci' then 'uncovered'
        elsif v['syntax_error_count'].positive? then 'error'
        else 'clear'
        end
  side = c[:kind] == 'original' ? 'original' : 'mutant'
  n["#{side} #{c[:native]} #{saw}"] += 1
  bad = saw == 'uncovered' || (c[:native] == 'accepted' && saw == 'error') || (c[:native] == 'rejected' && saw == 'clear')
  odd << [c[:kind], c[:native], saw, c[:name], c[:source]] if bad
end
puts "files #{files.size} cases #{cases.size} libyaml #{Psych::LIBYAML_VERSION} psych #{Psych::VERSION}"
n.sort.each { |k, v| puts "#{k}: #{v}" }
File.write(File.join(work, 'disagreements.tsv'), odd.map { |r| r.join("\t") }.join("\n"))

# The case receipt internal/langcapgen counts: three letters a case (original
# or mutant; native accepted, rejected or unknown; clear, diagnosed or unread).
full = cases.map { |c| "#{c[:name]} #{c[:kind]} #{c[:native]} #{verdicts[c[:name]]['syntax_error_count']}\n" }.join
letters = cases.map do |c|
  v = verdicts[c[:name]]
  (c[:kind] == 'original' ? 'o' : 'm') + { 'accepted' => 'a', 'rejected' => 'r', 'other' => 'u' }[c[:native]] +
    (!v['checked'] ? 'u' : v['syntax_error_count'].positive? ? 'd' : 'c')
end.join
receipt = JSON.generate(schema_version: 1, aggregate_sha256: Digest::SHA256.hexdigest(full),
                        dialects: { 'gitlab-ci' => [letters] }) + "\n"
File.write(File.join(work, 'receipt.json'), receipt)
puts "Per-case receipt SHA-256 #{Digest::SHA256.hexdigest(full)}"
puts "Count receipt SHA-256 #{Digest::SHA256.hexdigest(receipt)}"
