#!/usr/bin/env ruby
# frozen_string_literal: true

# replay.rb grades `fathom-lang check` for one dialect against that language's
# own parser. Bench-only; it copies no subject into the repository: originals are
# read from checkouts and the mutants are written under WORK, both outside it.
#
#   ruby replay.rb BINARY WORK DIALECT GLOB JUDGE CHECKOUT...
#   ruby replay.rb merge RECEIPT WORK...
#
# JUDGE is a command line. It takes files as trailing arguments and prints one
# line of accepted, rejected or other for each, in order. It must not run them.
# Verdicts are saved in WORK batch by batch, so a second start goes on from there.
#
# OBSERVED=1 is for dialects the check names by path or content: each case keeps
# its path, and only files of at most 200 KiB whose original, copied alone, the
# check reads as DIALECT are sampled. SAMPLE sets the sample for a trial.
require 'json'
require 'digest'
require 'fileutils'
require 'open3'
require 'shellwords'

SAMPLE = Integer(ENV.fetch('SAMPLE', 256))
MAX_OBSERVED = 200 * 1024
PROCESSES = 3
BATCH = 40

# The four edit classes, at up to two sites each, chosen by digest.
def mutants(src)
  pick = lambda do |sites, kind|
    sites.sort_by { |s| Digest::SHA256.hexdigest("#{kind}:#{s}:#{src.bytesize}") }.first(2)
  end
  at = ->(re) { src.enum_for(:scan, re).map { Regexp.last_match.begin(0) } }
  out = []
  pick.call(at.call(/["'\)\]\}]/), 'close').each { |i| out << ['close', src[0...i] + src[(i + 1)..]] }
  pick.call(at.call(/(?<=\w)\w(?=\w)/), 'trunc').each { |i| out << ['trunc', src[0...i]] }
  pick.call(at.call(/^[ \t]*[A-Za-z_]\w*/), 'stray').each_with_index do |i, n|
    j = i + src[i..][/\A[ \t]*\w+/].length
    out << ['stray', src[0...j] + [' ]', ' @'][n] + src[j..]]
  end
  operator = /->|=>|::|&&|\|\||==|!=|<=|>=|\+=|-=|[=+*\/%,:]/
  pick.call(at.call(operator), 'op').each do |i|
    op = src[i..][/\A(?:#{operator})/]
    out << ['op', src[0...(i + op.length)] + ' ' + op + src[(i + op.length)..]]
  end
  out
end

# The table internal/langcapgen renders from the same counts.
def table(dialects)
  rows = dialects.sort.map do |dialect, letters|
    c = letters.join.scan(/.../)
    n = { cases: c.size, accepted: c.count { |x| x.start_with?('oa') },
          original_rejected: c.count { |x| x.start_with?('or') },
          alarms: c.count('oad'), mutant_errors: c.count('mad'),
          rejected: c.count { |x| x.start_with?('mr') }, detected: c.count('mrd'),
          uncovered: c.count { |x| x[1] == 'u' || x[2] == 'u' } }
    state = if n[:rejected].zero? then 'unmeasured'
            elsif n[:alarms] > n[:accepted] / 100 then 'ceiling'
            elsif n[:mutant_errors].zero? && n[:accepted] >= 200 && n[:rejected] >= 500 && n[:alarms].zero? &&
                  n[:uncovered].zero? && n[:detected] >= n[:rejected] - n[:rejected] / 10 then 'proven'
            else 'partial'
            end
    [dialect, n, state]
  end
  sum = ->(k) { rows.sum { |_, n, _| n[k] } }
  head = "Replay population: #{sum[:cases]} cases, #{sum[:cases]} applicable, 0 with no edit site, " \
         "#{sum[:accepted]} accepted originals, #{sum[:original_rejected]} rejected originals, " \
         "#{sum[:rejected]} rejected mutants."
  ['<!-- lx3-syntax-table:begin -->', head, '',
   '| Dialect | Accepted originals | False alarms | Accepted mutants with an error | Raw detected / rejected mutants | Uncovered | State |',
   '|---|---:|---:|---:|---:|---:|---|',
   *rows.map do |d, n, state|
     "| #{d} | #{n[:accepted]} | #{n[:alarms]} | #{n[:mutant_errors]} | #{n[:detected]} / #{n[:rejected]} | #{n[:uncovered]} | #{state} |"
   end,
   '<!-- lx3-syntax-table:end -->'].join("\n")
end

if ARGV.first == 'merge'
  _, out, *works = ARGV
  parts = works.map { |w| JSON.parse(File.read(File.join(w, 'part.json'))) }.sort_by { |p| p['dialect'] }
  dialects = parts.to_h { |p| [p['dialect'], [p['letters']]] }
  full = parts.map { |p| p['full'] }.join
  receipt = JSON.generate(schema_version: 1, aggregate_sha256: Digest::SHA256.hexdigest(full),
                          dialects: dialects) + "\n"
  File.write(out, receipt)
  puts table(dialects)
  puts "Per-case receipt SHA-256 `#{Digest::SHA256.hexdigest(full)}`"
  puts "Count receipt SHA-256 `#{Digest::SHA256.hexdigest(receipt)}`"
  exit
end

bin, work, dialect, glob, judge, *roots = ARGV
abort 'usage: replay.rb BINARY WORK DIALECT GLOB JUDGE CHECKOUT...' if roots.empty?

files = roots.sort.flat_map do |root|
  Dir.glob(glob, File::FNM_DOTMATCH, base: root).sort.map { |f| [File.join(root, f), File.join(File.basename(root), f)] }
end
files.select! { |f, _| File.file?(f) && !File.symlink?(f) && File.binread(f).force_encoding('UTF-8').valid_encoding? }
observed = ENV['OBSERVED'] == '1'
if observed
  alone = File.join(work, 'alone')
  files.select! { |f, _| File.size(f) <= MAX_OBSERVED }
  files.each do |f, key|
    FileUtils.mkdir_p(File.dirname(File.join(alone, key)))
    File.binwrite(File.join(alone, key), File.binread(f))
  end
  kept = files.map(&:last).each_slice(BATCH).flat_map do |keys|
    out, = Open3.capture2(bin, 'check', '-root', alone, *keys)
    JSON.parse(out)['files'].select { |r| r['checked'] && r['dialect'] == dialect }.map { |r| r['path'] }
  end
  kept = kept.to_h { |k| [k, true] }
  files.select! { |_, key| kept[key] }
end
population = files.size
files = files.sort_by { |_, key| Digest::SHA256.hexdigest(key) }.first(SAMPLE).sort_by(&:last)

tree = File.join(work, 'cases')
FileUtils.mkdir_p(tree)
cases = []
files.each do |f, key|
  src = File.binread(f).force_encoding('UTF-8')
  id = Digest::SHA256.hexdigest(key)[0, 12]
  [['original', src], *mutants(src)].each_with_index do |(kind, body), n|
    name = observed ? "#{id}-#{n}/#{key}" : "#{id}-#{n}#{File.extname(f)}"
    FileUtils.mkdir_p(File.dirname(File.join(tree, name)))
    File.binwrite(File.join(tree, name), body)
    cases << { name: name, kind: kind, source: key, saved: "#{name}:#{Digest::SHA256.hexdigest(body)}" }
  end
end

# Run one saved-as-you-go pass: the block maps a batch of names to values.
def pass(log, cases, processes)
  done = File.exist?(log) ? File.readlines(log, chomp: true).to_h { |l| l.split("\t", 2) } : {}
  todo = Queue.new
  cases.reject { |c| done.key?(c[:saved]) }.each_slice(BATCH) { |b| todo << b }
  todo.close
  lock = Mutex.new
  File.open(log, 'a') do |io|
    Array.new(processes) do
      Thread.new do
        while (batch = todo.pop)
          values = yield(batch.map { |c| c[:name] })
          lock.synchronize do
            batch.zip(values) { |c, v| io.puts("#{c[:saved]}\t#{done[c[:saved]] = v}") }
            io.flush
          end
        end
      end
    end.each(&:join)
  end
  done
end

command = Shellwords.split(judge)
native = pass(File.join(work, 'native.tsv'), cases, PROCESSES) do |names|
  out, status = Open3.capture2(*command, *names.map { |n| File.join(tree, n) })
  lines = out.split("\n")
  unless status.success? && lines.size == names.size && (lines - %w[accepted rejected other]).empty?
    abort "judge failed on the batch that starts at #{names.first}"
  end
  lines
end

# check saves three values a case: checked, dialect and the error count.
seen = pass(File.join(work, 'check.tsv'), cases, 1) do |names|
  out, = Open3.capture2(bin, 'check', '-root', tree, *names)
  rows = JSON.parse(out)['files'].to_h { |r| [r['path'], r] }
  names.map { |n| rows.fetch(n).values_at('checked', 'dialect', 'syntax_error_count').join(' ') }
end

full = +''
letters = +''
odd = []
cases.each do |c|
  says = native.fetch(c[:saved])
  checked, as, errors = seen.fetch(c[:saved]).split
  saw = if checked != 'true' || as != dialect then 'u'
        elsif errors.to_i.positive? then 'd'
        else 'c'
        end
  full << "#{c[:name]} #{c[:kind]} #{says} #{errors}\n"
  letters << (c[:kind] == 'original' ? 'o' : 'm') << { 'accepted' => 'a', 'rejected' => 'r', 'other' => 'u' }.fetch(says) << saw
  bad = saw == 'u' || says == 'other' || (says == 'accepted' && saw == 'd') || (says == 'rejected' && saw == 'c')
  odd << [c[:kind], says, saw, c[:name], c[:source]] if bad
end
File.write(File.join(work, 'part.json'), JSON.generate(dialect: dialect, letters: letters, full: full))
File.write(File.join(work, 'disagreements.tsv'), odd.map { |r| r.join("\t") }.join("\n"))
puts "#{dialect}: matched files #{population} sampled #{files.size} cases #{cases.size}"
puts table(dialect => [letters])
