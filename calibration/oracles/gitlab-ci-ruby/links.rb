#!/usr/bin/env ruby
# frozen_string_literal: true

# links.rb grades `fathom-lang gitlab` against GitLab's own Ruby. extends: and
# !reference are resolved by GitLab's Extendable and Tags::Resolver, loaded from
# a gitlab-org/gitlab checkout. include:local is expanded here the way
# External::Processor does it (includes in order, then the file, deep_merge);
# that step is this script's reading of GitLab, not GitLab's code. Bench-only.
#
#   ruby links.rb BINARY GITLAB_CHECKOUT ROOT...
require 'yaml'
require 'json'
require 'open3'
require 'active_support'
require 'active_support/core_ext/object/deep_dup'
require 'active_support/core_ext/hash/deep_merge'
require 'active_support/core_ext/object/blank'
require 'active_support/core_ext/hash/keys'

bin, gitlab, *roots = ARGV
abort 'usage: links.rb BINARY GITLAB_CHECKOUT ROOT...' if roots.empty?

module Gitlab
  module Utils
    module StrongMemoize
      def strong_memoize(name)
        @memo ||= {}
        @memo.key?(name) ? @memo[name] : (@memo[name] = yield)
      end
    end

    module Override
      def override(_name) = nil
      def extended(mod) = (super; mod.extend(Gitlab::Utils::Override))
    end
  end

  module Ci
    class Config
    end
  end
end
lib = File.join(gitlab, 'lib/gitlab/ci/config')
%w[yaml/tags yaml/tags/base yaml/tags/reference yaml/tags/resolver extendable/entry extendable].each do |f|
  if f == 'extendable/entry'
    Gitlab::Ci::Config.const_set(:Extendable, Class.new { include Enumerable })
    Gitlab::Ci::Config::Extendable.const_set(:ExtensionError, Class.new(StandardError))
  end
  Gitlab::Ci::Config::Extendable.send(:remove_const, :ExtensionError) if f == 'extendable'
  require File.expand_path("#{f}.rb", lib)
end
Psych.add_tag('!reference', Gitlab::Ci::Config::Yaml::Tags::Reference)

RESERVED = %i[after_script before_script cache default image include services spec stages types variables workflow].freeze

def load_file(path)
  docs = File.read(path, encoding: 'UTF-8').split(/^---\s+/, 3).map do |d|
    YAML.safe_load(d, permitted_classes: [Symbol, Gitlab::Ci::Config::Yaml::Tags::Reference], aliases: true)
  end.compact
  docs.shift if docs.size > 1 && docs.first.key?('spec')
  (docs.first || {}).deep_symbolize_keys
end

def expand(root, name, seen, open = [])
  doc = load_file(File.join(root, name))
  acc = {}
  entries = doc[:include]
  entries = [entries] unless entries.is_a?(Array)
  entries.compact.each do |e|
    local = e.is_a?(String) ? (e unless e.include?('://')) : e[:local]
    ruled = e.is_a?(Hash) && e[:rules]
    raise 'unread' if local.nil? || local.include?('$') || ruled

    local = local.sub(%r{\A/+}, '')
    paths = if local.include?('*')
              re = Regexp.new("\\A#{Regexp.escape(local).gsub('\*\*', '.*').gsub('\*', '[^/]*')}\\z")
              Dir.glob('**/*', File::FNM_DOTMATCH, base: root).sort.grep(re).reject { |p| p == name }
            else
              [local]
            end
    paths.each do |p|
      raise 'unread' unless File.file?(File.join(root, p)) && !open.include?(p)

      seen << p
      acc = acc.deep_merge(expand(root, p, seen, open + [name]))
    end
  end
  acc.deep_merge(doc.except(:include))
end

def list(value) = value.is_a?(Array) ? value : [value].compact

tally = Hash.new(0)
roots.each do |root|
  next unless File.file?(File.join(root, '.gitlab-ci.yml'))

  out, = Open3.capture2(bin, 'gitlab', '-root', root)
  ours = JSON.parse(out)
  begin
    seen = ['.gitlab-ci.yml']
    merged = expand(root, '.gitlab-ci.yml', seen)
    complete = true
  rescue StandardError => e
    complete = false
    warn "#{File.basename(root)}: GitLab side not fully loadable offline (#{e.message[0, 60]})"
  end
  tally[complete ? 'pipelines complete' : 'pipelines with unread parts'] += 1
  unless complete
    tally['unread parts we called complete'] += 1 if ours['complete']
    ours['links'].each { |l| tally[l['state'] == 'unknown' ? 'sites unknown' : 'sites ungraded'] += 1 }
    next
  end

  tally['files agree'] += 1 if (ours['files'] - seen).empty? && (seen.uniq - ours['files']).empty?
  extended = Gitlab::Ci::Config::Extendable.new(merged.deep_dup).to_hash
  jobs = extended.keys.reject { |k| RESERVED.include?(k) || !extended[k].is_a?(Hash) }
  visible = jobs.reject { |k| k.to_s.start_with?('.') }
                .select { |k| (extended[k].keys & %i[script run trigger extends stage]).any? }
  names = ours['jobs'].map { |j| j['name'].to_sym }
  tally['jobs'] += visible.size
  tally['jobs missed'] += (visible - names).size
  tally['jobs invented'] += (names - visible).size

  want = []
  jobs.each do |k|
    list(merged[k][:extends]).each { |b| want << [k.to_s, 'extends', b.to_s] }
    list(extended[k][:needs]).each do |n|
      next if n.is_a?(Hash) && (n[:project] || n[:pipeline])

      target = n.is_a?(Hash) ? n[:job] : n
      want << [k.to_s, 'needs', target.to_s] if target.is_a?(String)
    end
    list(extended[k][:dependencies]).each { |d| want << [k.to_s, 'dependencies', d] if d.is_a?(String) }
  end
  got = ours['links'].select { |l| %w[extends needs dependencies].include?(l['kind']) && l['reason'] !~ /other-/ }
                     .map { |l| l.values_at('from', 'kind', 'target') }.uniq
  want.uniq!
  ours['links'].each do |l|
    graded = %w[extends needs dependencies].include?(l['kind']) && l['reason'] !~ /other-/
    bucket = if graded then want.include?(l.values_at('from', 'kind', 'target')) ? 'agreed' : 'disagreed'
             else l['state'] == 'unknown' ? 'unknown' : 'ungraded'
             end
    tally["sites #{bucket}"] += 1
  end
  tally['links wanted'] += want.size
  tally['links agreed'] += (want & got).size
  tally['links missed'] += (want - got).size
  tally['links invented'] += (got - want).size
  (want - got).first(3).each { |w| warn "#{File.basename(root)} missed #{w.join(' ')}" }
  (got - want).first(3).each { |w| warn "#{File.basename(root)} invented #{w.join(' ')}" }

  resolved = Gitlab::Ci::Config::Yaml::Tags::Resolver.new(extended).to_hash
  visible.each do |k|
    mine = ours['jobs'].find { |j| j['name'] == k.to_s } or next
    job = resolved[k]
    inherit = job[:inherit] || {}
    default = resolved[:default] || {}
    defaults = %i[after_script artifacts before_script cache hooks id_tokens image interruptible retry services tags timeout]
    effective = inherit[:default] == false ? {} : defaults.to_h { |d| [d, default.key?(d) ? default[d] : resolved[d]] }.compact
    effective = effective.merge(job.except(:extends, :needs, :dependencies, :inherit, :variables))
    vars = inherit[:variables] == false ? {} : (resolved[:variables] || {})
    effective[:variables] = vars.merge(job[:variables] || {})
    theirs = []
    walk = lambda do |v|
      case v
      when Hash then v.each_value { |x| walk.call(x) }
      when Array then v.each { |x| walk.call(x) }
      when String then v.scan(/\$([a-zA-Z_][a-zA-Z0-9_]*+)|\$\{([a-zA-Z_][a-zA-Z0-9_]*+)\}|%([a-zA-Z_][a-zA-Z0-9_]*+)%/) { |m| theirs << m.compact.first }
      end
    end
    walk.call(effective)
    theirs.uniq!
    ourv = mine['variables'].map { |x| x['name'] }
    tally['variable names wanted'] += theirs.size
    tally['variable names agreed'] += (theirs & ourv).size
    tally['variable names only in the regexp scan'] += (theirs - ourv).size
    tally['variable names only ours'] += (ourv - theirs).size
    tally['jobs with equal names'] += 1 if (theirs - ourv).empty? && (ourv - theirs).empty?
    (ourv - theirs).each { |v| warn "ONLYOURS #{File.basename(root)} #{k} #{v}" } if ENV['DIFF']
    (theirs - ourv).each { |v| warn "ONLYSCAN #{File.basename(root)} #{k} #{v}" } if ENV['DIFF']
  end
rescue Gitlab::Ci::Config::Extendable::ExtensionError, Gitlab::Ci::Config::Yaml::Tags::TagError => e
  warn "#{File.basename(root)}: #{e.class}"
  tally['pipelines GitLab refuses'] += 1
end
sites = %w[agreed disagreed unknown ungraded].sum { |b| tally["sites #{b}"] }
puts "The `resolved_link_sites` evidence is #{tally['sites agreed']}/#{sites} (#{tally['sites unknown']} unknown, " \
     "#{tally['sites ungraded']} ungraded, #{tally['sites disagreed']} disagreed)."
tally.sort.each { |k, v| puts "#{k}: #{v}" }
