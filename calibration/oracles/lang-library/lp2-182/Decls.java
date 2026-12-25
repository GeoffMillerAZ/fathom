import com.sun.source.tree.*;
import com.sun.source.util.*;
import com.sun.tools.javac.parser.*;
import com.sun.tools.javac.util.Context;
import com.sun.tools.javac.file.JavacFileManager;
import javax.tools.*;
import java.net.URI;
import java.nio.charset.StandardCharsets;
import java.nio.file.*;
import java.security.MessageDigest;
import java.util.*;
import java.io.*;

/**
 * Per file of the list: javac's member and type declarations with byte ranges,
 * a digest of each one's scanner tokens and a digest of the enclosing headers.
 * One line each: F path bad, then D kind start end own heads identity.
 */
public class Decls {
  static List<int[]> toks;
  static byte[] bytes;

  static String digest(List<String> parts) throws Exception {
    var md = MessageDigest.getInstance("SHA-256");
    for (String p : parts) { md.update(p.getBytes(StandardCharsets.UTF_8)); md.update((byte) 0); }
    return HexFormat.of().formatHex(md.digest(), 0, 12);
  }

  static List<String> between(int a, int b) {
    var out = new ArrayList<String>();
    int lo = 0, hi = toks.size();
    while (lo < hi) { int m = (lo + hi) / 2; if (toks.get(m)[0] < a) lo = m + 1; else hi = m; }
    for (int i = lo; i < toks.size() && toks.get(i)[0] < b; i++)
      out.add(new String(bytes, toks.get(i)[0], toks.get(i)[1] - toks.get(i)[0], StandardCharsets.UTF_8));
    return out;
  }

  public static void main(String[] args) throws Exception {
    JavaCompiler c = ToolProvider.getSystemJavaCompiler();
    var out = new PrintStream(new FileOutputStream(args[1]), false, "UTF-8");
    for (String path : Files.readAllLines(Paths.get(args[0]))) {
      bytes = Files.readAllBytes(Paths.get(path));
      String src = new String(bytes, StandardCharsets.UTF_8);
      if (!Arrays.equals(src.getBytes(StandardCharsets.UTF_8), bytes)) { out.println("F\t" + path + "\ttrue"); continue; }
      int[] off = new int[src.length() + 1];
      for (int i = 0, b = 0; i <= src.length(); i++) {
        off[i] = b;
        if (i == src.length()) break;
        char ch = src.charAt(i);
        b += ch < 0x80 ? 1 : ch < 0x800 ? 2 : Character.isSurrogate(ch) ? 2 : 3;
      }
      var diags = new DiagnosticCollector<JavaFileObject>();
      var file = new SimpleJavaFileObject(URI.create("string:///F.java"), JavaFileObject.Kind.SOURCE) {
        public CharSequence getCharContent(boolean x) { return src; }
        public boolean isNameCompatible(String n, JavaFileObject.Kind k) { return true; }
      };
      JavacTask task = (JavacTask) c.getTask(null, null, diags, List.of("-proc:none"), null, List.of(file));
      var units = task.parse();
      boolean bad = diags.getDiagnostics().stream().anyMatch(d -> d.getKind() == Diagnostic.Kind.ERROR);
      out.println("F\t" + path + "\t" + bad);
      if (bad) continue;
      toks = new ArrayList<>();
      Context ctx = new Context();
      ctx.put(DiagnosticListener.class, (DiagnosticListener<JavaFileObject>) d -> {});
      JavacFileManager.preRegister(ctx);
      com.sun.tools.javac.parser.Scanner s = ScannerFactory.instance(ctx).newScanner(src, false);
      for (s.nextToken(); s.token().kind != Tokens.TokenKind.EOF; s.nextToken())
        toks.add(new int[] {off[s.token().pos], off[s.token().endPos]});
      var pos = Trees.instance(task).getSourcePositions();
      for (var u : units) new TreePathScanner<Void, Void>() {
        int at(Tree t, boolean end) {
          long p = end ? pos.getEndPosition(u, t) : pos.getStartPosition(u, t);
          return p < 0 ? -1 : off[(int) p];
        }
        /** The tokens of an enclosing declaration before its body. */
        List<String> head(Tree t) {
          int a = at(t, false), b = at(t, true);
          if (a < 0 || b < 0) return List.of();
          if (t instanceof MethodTree m && m.getBody() != null) b = at(m.getBody(), false);
          if (t instanceof VariableTree v && v.getInitializer() != null) b = at(v.getInitializer(), false);
          var all = between(a, b);
          if (t instanceof ClassTree || t instanceof NewClassTree) {
            int depth = 0;
            for (int i = 0; i < all.size(); i++) {
              String x = all.get(i);
              if (x.equals("(")) depth++;
              if (x.equals(")")) depth--;
              if (x.equals("{") && depth == 0) return all.subList(0, i);
            }
          }
          return all;
        }
        void add(String kind, String name, Tree t) {
          int a = at(t, false), b = at(t, true);
          if (a < 0 || b < 0) return;
          var heads = new ArrayList<String>();
          var names = new ArrayList<String>();
          for (var p = getCurrentPath().getParentPath(); p != null; p = p.getParentPath()) {
            Tree x = p.getLeaf();
            if (x instanceof ClassTree k) names.add(0, k.getSimpleName().toString());
            if (x instanceof ClassTree || x instanceof MethodTree || x instanceof VariableTree || x instanceof NewClassTree) {
              heads.add(0, "|");
              heads.addAll(0, head(x));
            }
          }
          names.add(name);
          try {
            out.println("D\t" + kind + "\t" + a + "\t" + b + "\t" + digest(between(a, b)) + "\t" + digest(heads) + "\t" + String.join(".", names));
          } catch (Exception e) { throw new RuntimeException(e); }
        }
        boolean member() { return getCurrentPath().getParentPath().getLeaf() instanceof ClassTree; }
        public Void visitClass(ClassTree t, Void v) {
          if (!t.getSimpleName().isEmpty()) add("type", t.getSimpleName().toString(), t);
          return super.visitClass(t, v);
        }
        public Void visitMethod(MethodTree t, Void v) { add("method", t.getName().toString(), t); return super.visitMethod(t, v); }
        public Void visitVariable(VariableTree t, Void v) {
          if (member()) add("field", t.getName().toString(), t);
          return super.visitVariable(t, v);
        }
      }.scan(u, null);
    }
    out.close();
  }
}
