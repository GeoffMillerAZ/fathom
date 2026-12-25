# Ripper, Ruby's own parser and lexer, answers where each method's header lies and where its first literal is.
# Usage: ruby ripper_sig_dump.rb <root> <filelist>. Prints one JSON object per method: path, name line, name,
# header (comments as one space, ending before the first literal), cut. The rows hold source text: keep the
# dump in a scratch folder.
require "ripper"
require "json"

LITERALS = %i[on_tstring_beg on_regexp_beg on_heredoc_beg on_CHAR on_backtick on_qwords_beg on_words_beg
              on_qsymbols_beg on_symbols_beg on_tstring_content].freeze
BLANK = %i[on_sp on_comment on_nl on_ignored_nl on_words_sep on_embdoc_beg on_embdoc on_embdoc_end].freeze
OPEN = %i[on_lparen on_lbracket on_lbrace on_tlambeg on_embexpr_beg].freeze
CLOSE = %i[on_rparen on_rbracket on_rbrace on_embexpr_end].freeze

root, list = ARGV
File.readlines(list, chomp: true).each do |rel|
  src = File.read(File.join(root, rel), mode: "rb").force_encoding("UTF-8")
  next unless src.valid_encoding? && Ripper.sexp(src)
  toks = Ripper.lex(src).map { |(pos, kind, text, _)| [pos, kind, text] }
  toks.each_with_index do |(pos, kind, text), i|
    next unless kind == :on_kw && text == "def" && (i.zero? || !%i[on_symbeg on_period].include?(toks[i - 1][1]))
    j = i + 1
    j += 1 while toks[j][1] == :on_sp
    # The name, after an optional receiver.
    j += 2 if %i[on_period on_op].include?(toks[j + 1][1]) && [".", "::"].include?(toks[j + 1][2])
    name = toks[j]
    word = name[2].dup
    k = j + 1
    while !%i[on_lparen on_sp on_nl on_ignored_nl on_semicolon on_comment].include?(toks[k][1])
      word << toks[k][2]
      k += 1
    end
    k += 1 while toks[k][1] == :on_sp
    depth = 0
    if toks[k][1] == :on_lparen
      loop do
        depth += 1 if OPEN.include?(toks[k][1])
        depth -= 1 if CLOSE.include?(toks[k][1])
        k += 1
        break if depth.zero?
      end
    else
      # No parentheses: the parameters end with the line.
      last = nil
      while k < toks.size
        t = toks[k]
        break if depth.zero? && (%i[on_semicolon].include?(t[1]) ||
          (%i[on_nl on_ignored_nl on_comment].include?(t[1]) && last != ","))
        depth += 1 if OPEN.include?(t[1])
        depth -= 1 if CLOSE.include?(t[1])
        last = t[2] unless BLANK.include?(t[1])
        k += 1
      end
    end
    header = +""
    cut = false
    toks[i...k].each do |_, tk, tx|
      if LITERALS.include?(tk) || (tk == :on_symbeg && tx != ":")
        cut = true
        break
      end
      header << (tk == :on_comment ? " " : tx)
    end
    puts JSON.generate(path: rel, line: pos[0], name: word, header: header, cut: cut)
  end
end
