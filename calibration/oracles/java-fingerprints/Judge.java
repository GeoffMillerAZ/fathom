import com.sun.source.tree.*;
import com.sun.source.util.*;
import com.sun.tools.javac.parser.*;
import com.sun.tools.javac.util.Context;
import com.sun.tools.javac.file.JavacFileManager;
import javax.tools.*;
import java.io.*;
import java.net.URI;
import java.nio.charset.StandardCharsets;
import java.nio.file.*;
import java.util.*;

/** Per file: javac's scanner tokens and declaration positions, in bytes. */
public class Judge {
  public static void main(String[] args) throws Exception {
    JavaCompiler c = ToolProvider.getSystemJavaCompiler();
    var out = new PrintStream(new FileOutputStream(args[1]), false, "UTF-8");
    for (String path : Files.readAllLines(Paths.get(args[0]))) {
      String src;
      try { src = StandardCharsets.UTF_8.newDecoder().decode(java.nio.ByteBuffer.wrap(Files.readAllBytes(Paths.get(path)))).toString(); }
      catch (Exception e) { continue; }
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
      var toks = new ArrayList<int[]>();
      if (!bad) {
        Context ctx = new Context();
        ctx.put(DiagnosticListener.class, (DiagnosticListener<JavaFileObject>) d -> {});
        JavacFileManager.preRegister(ctx);
        com.sun.tools.javac.parser.Scanner s = ScannerFactory.instance(ctx).newScanner(src, false);
        for (s.nextToken(); s.token().kind != Tokens.TokenKind.EOF; s.nextToken())
          toks.add(new int[] {off[s.token().pos], off[s.token().endPos]});
      }
      var decls = new ArrayList<String>();
      if (!bad) {
        var pos = Trees.instance(task).getSourcePositions();
        for (var u : units) new TreeScanner<Void, Void>() {
          void add(String kind, Tree t, Tree init) {
            long a = pos.getStartPosition(u, t), b = pos.getEndPosition(u, t);
            if (a < 0 || b < 0) return;
            long ia = init == null ? -1 : pos.getStartPosition(u, init), ib = init == null ? -1 : pos.getEndPosition(u, init);
            decls.add("[\"" + kind + "\"," + off[(int) a] + "," + off[(int) b] + "," + (ia < 0 ? -1 : off[(int) ia]) + "," + (ib < 0 ? -1 : off[(int) ib]) + "]");
          }
          public Void visitClass(ClassTree t, Void v) { add("type", t, null); return super.visitClass(t, v); }
          public Void visitMethod(MethodTree t, Void v) { add("method", t, t.getBody()); return super.visitMethod(t, v); }
          public Void visitVariable(VariableTree t, Void v) { add("field", t, t.getInitializer()); return super.visitVariable(t, v); }
        }.scan(u, null);
      }
      var sb = new StringBuilder("{\"path\":\"" + path + "\",\"bad\":" + bad + ",\"tokens\":[");
      for (int i = 0; i < toks.size(); i++) sb.append(i > 0 ? "," : "").append("[" + toks.get(i)[0] + "," + toks.get(i)[1] + "]");
      out.println(sb.append("],\"decls\":[").append(String.join(",", decls)).append("]}"));
    }
    out.close();
  }
}
