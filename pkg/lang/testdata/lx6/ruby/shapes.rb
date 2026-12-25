#!/usr/bin/env ruby
# frozen_string_literal: true

require "set"

# A module.
module Shapes
  # A constant.
  K = 1

  # A class.
  class Square
    # An accessor.
    attr_reader :side

    # A constructor.
    def initialize(side)
      @side = side
    end

    # An area,
    # on two lines.
    def area
      side * side
    end

    # A class method.
    def self.unit
      new(1)
    end

    # Gap.

    def gap; end

    x = 1 # trailing
    def after_trailing; end

=begin
A block doc.
=end
    def block_doc; end

    # Private.
    private def hidden; end

    # An alias.
    alias surface area

    class << self
      # Inside singleton.
      def make; end
    end
  end
end

# encoding: utf-8
def magic_only; end

# A top method.
def top; end

s = <<~TXT
# not a doc
TXT
def after_heredoc; end
