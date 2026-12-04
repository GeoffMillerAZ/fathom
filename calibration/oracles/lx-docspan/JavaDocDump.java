// JavaDocDump: LX-6 doc span truth for Java, JavaParser's own comment attribution.
//
//   java -cp javaparser-core-3.28.2.jar JavaDocDump.java FILE.java                  one JSON document
//   java -cp javaparser-core-3.28.2.jar JavaDocDump.java -root DIR -list PATHS      JSON lines, one per path
//
// Every type (class, interface, enum, record, annotation), method, constructor, annotation member, enum
// constant and field variable is {kind, name, line, col, end_line, lead_line, lead_col, doc_line,
// doc_end_line, doc_text}. line and col are the name's, lead the declaration's own begin (its first
// annotation or modifier), doc the JavadocComment JavaParser attributes to the declaration (0 when it
// attributes none or a non-Javadoc comment; other_comment_line is then the first line of the non-Javadoc
// comment it attributes, such as a trailing // comment, 0 when none). A field's variables share their
// declaration's lead and doc.
// The parser runs at the newest language level with comment attribution on and its defaults otherwise
// (it attributes across blank lines: the raw native binding). Nothing here imports pkg/lang or any
// reader code.
import com.github.javaparser.JavaParser;
import com.github.javaparser.ParseResult;
import com.github.javaparser.ParserConfiguration;
import com.github.javaparser.Position;
import com.github.javaparser.ast.CompilationUnit;
import com.github.javaparser.ast.Node;
import com.github.javaparser.ast.body.*;
import com.github.javaparser.ast.comments.Comment;
import com.github.javaparser.ast.comments.JavadocComment;
import com.github.javaparser.ast.nodeTypes.NodeWithSimpleName;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.Comparator;
import java.util.List;

public class JavaDocDump {
    record Decl(String kind, String name, int line, int col, int endLine, int leadLine, int leadCol,
                int docLine, int docEndLine, String docText, int otherCommentLine) {}

    static String q(String s) {
        if (s == null) return "null";
        StringBuilder b = new StringBuilder("\"");
        for (char c : s.toCharArray()) {
            switch (c) {
                case '"' -> b.append("\\\"");
                case '\\' -> b.append("\\\\");
                case '\n' -> b.append("\\n");
                case '\r' -> b.append("\\r");
                case '\t' -> b.append("\\t");
                default -> { if (c < 0x20) b.append(String.format("\\u%04x", (int) c)); else b.append(c); }
            }
        }
        return b.append('"').toString();
    }

    static void add(List<Decl> out, String kind, Node decl, Node name, String nm) {
        Position n = name.getBegin().orElseThrow(), lead = decl.getBegin().orElseThrow();
        int docLine = 0, docEnd = 0, other = 0;
        String text = null;
        if (decl.getComment().isPresent() && decl.getComment().get() instanceof JavadocComment jd) {
            docLine = jd.getBegin().orElseThrow().line;
            docEnd = jd.getEnd().orElseThrow().line;
            text = jd.getContent();
        } else if (decl.getComment().isPresent()) {
            other = decl.getComment().get().getBegin().map(p -> p.line).orElse(0);
        }
        out.add(new Decl(kind, nm, n.line, n.column, decl.getEnd().orElseThrow().line, lead.line, lead.column,
                docLine, docEnd, text, other));
    }

    static String kindOf(TypeDeclaration<?> t) {
        if (t instanceof ClassOrInterfaceDeclaration c) return c.isInterface() ? "interface" : "class";
        if (t instanceof EnumDeclaration) return "enum";
        if (t instanceof RecordDeclaration) return "record";
        if (t instanceof AnnotationDeclaration) return "annotation";
        return "type";
    }

    static String dump(Path file, String rel) {
        StringBuilder sb = new StringBuilder();
        List<Decl> out = new ArrayList<>();
        String err = "";
        try {
            ParserConfiguration cfg = new ParserConfiguration()
                    .setLanguageLevel(ParserConfiguration.LanguageLevel.BLEEDING_EDGE)
                    .setAttributeComments(true);
            ParseResult<CompilationUnit> r = new JavaParser(cfg).parse(
                    new String(Files.readAllBytes(file), StandardCharsets.UTF_8));
            if (!r.isSuccessful() || r.getResult().isEmpty()) {
                err = "parse: " + r.getProblems().size() + " problems";
            }
            r.getResult().ifPresent(cu -> {
                for (BodyDeclaration<?> b : cu.findAll(BodyDeclaration.class)) {
                    if (b instanceof TypeDeclaration<?> t) add(out, kindOf(t), t, t.getName(), t.getNameAsString());
                    else if (b instanceof MethodDeclaration m) add(out, "method", m, m.getName(), m.getNameAsString());
                    else if (b instanceof ConstructorDeclaration c) add(out, "constructor", c, c.getName(), c.getNameAsString());
                    else if (b instanceof CompactConstructorDeclaration c) add(out, "compactConstructor", c, c.getName(), c.getNameAsString());
                    else if (b instanceof AnnotationMemberDeclaration a) add(out, "annotationMember", a, a.getName(), a.getNameAsString());
                    else if (b instanceof EnumConstantDeclaration e) add(out, "enumConstant", e, e.getName(), e.getNameAsString());
                    else if (b instanceof FieldDeclaration f) {
                        for (VariableDeclarator v : f.getVariables()) add(out, "field", f, v.getName(), v.getNameAsString());
                    }
                }
            });
        } catch (Exception e) {
            err = e.getClass().getSimpleName() + ": " + e.getMessage();
        }
        out.sort(Comparator.comparingInt(Decl::line).thenComparingInt(Decl::col).thenComparing(Decl::name));
        sb.append("{\"tool\":\"javaparser\",\"version\":").append(q(JavaParserVersion.get()))
          .append(",\"path\":").append(q(rel)).append(",\"error\":").append(q(err)).append(",\"decls\":[");
        for (int i = 0; i < out.size(); i++) {
            Decl d = out.get(i);
            if (i > 0) sb.append(',');
            sb.append("{\"kind\":").append(q(d.kind())).append(",\"name\":").append(q(d.name()))
              .append(",\"line\":").append(d.line()).append(",\"col\":").append(d.col())
              .append(",\"end_line\":").append(d.endLine()).append(",\"lead_line\":").append(d.leadLine())
              .append(",\"lead_col\":").append(d.leadCol()).append(",\"doc_line\":").append(d.docLine())
              .append(",\"doc_end_line\":").append(d.docEndLine()).append(",\"doc_text\":").append(q(d.docText()))
              .append(",\"other_comment_line\":").append(d.otherCommentLine()).append('}');
        }
        return sb.append("]}").toString();
    }

    static final class JavaParserVersion {
        static String get() {
            String v = JavaParser.class.getPackage().getImplementationVersion();
            return v == null ? "3.28.2" : v;
        }
    }

    public static void main(String[] args) throws Exception {
        if (args.length == 1) {
            System.out.println(dump(Path.of(args[0]), args[0]));
        } else if (args.length == 4 && args[0].equals("-root") && args[2].equals("-list")) {
            for (String rel : Files.readAllLines(Path.of(args[3]))) {
                if (!rel.isEmpty()) System.out.println(dump(Path.of(args[1], rel), rel));
            }
        } else {
            System.err.println("usage: JavaDocDump FILE.java | -root DIR -list PATHS");
            System.exit(2);
        }
    }
}
