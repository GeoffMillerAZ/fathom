import com.sun.source.tree.*;
import com.sun.source.util.*;
import java.io.*;
import java.nio.file.*;
import java.util.*;
import javax.tools.*;

// Reads Java paths on stdin and lists what javac parses in each. A "file" row
// says whether the file parsed. A "test" row is an annotated method with its
// character offsets: path, name, start, end, name offset, disabled, and the
// span of one statement that makes an assert, verify or fail call.
public class ListTests {
  static final Set<String> TESTS = Set.of("Test", "ParameterizedTest", "RepeatedTest", "TestFactory", "TestTemplate");

  static String simple(Tree t) {
    String s = t.toString();
    return s.substring(s.lastIndexOf('.') + 1);
  }

  static boolean has(ModifiersTree m, Set<String> names) {
    return m.getAnnotations().stream().anyMatch(a -> names.contains(simple(a.getAnnotationType())));
  }

  static boolean asserting(Tree t) {
    boolean[] found = {false};
    t.accept(new TreeScanner<Void, Void>() {
      public Void visitMethodInvocation(MethodInvocationTree call, Void v) {
        Tree select = call.getMethodSelect();
        String n = select instanceof MemberSelectTree m ? m.getIdentifier().toString() : select.toString();
        if (n.startsWith("assert") || n.startsWith("verify") || n.equals("fail")) found[0] = true;
        return super.visitMethodInvocation(call, v);
      }
    }, null);
    return found[0];
  }

  public static void main(String[] args) throws Exception {
    JavaCompiler compiler = ToolProvider.getSystemJavaCompiler();
    for (String path : new BufferedReader(new InputStreamReader(System.in)).lines().toList()) {
      var errors = new DiagnosticCollector<JavaFileObject>();
      var files = compiler.getStandardFileManager(errors, null, null);
      var task = (JavacTask) compiler.getTask(null, files, errors, List.of("--enable-preview", "--release", "21", "-proc:none"),
          null, files.getJavaFileObjects(Path.of(path)));
      var units = task.parse();
      boolean ok = errors.getDiagnostics().stream().noneMatch(d -> d.getKind() == Diagnostic.Kind.ERROR);
      System.out.println("file\t" + path + "\t" + ok);
      if (!ok) continue;
      var positions = Trees.instance(task).getSourcePositions();
      for (var unit : units) {
        String text = unit.getSourceFile().getCharContent(true).toString();
        new TreeScanner<Void, String>() {
          boolean off;

          public Void visitClass(ClassTree c, String outer) {
            boolean before = off;
            off = off || has(c.getModifiers(), Set.of("Disabled", "Ignore"));
            String name = c.getSimpleName().toString();
            super.visitClass(c, name.isEmpty() ? outer : outer + name + ".");
            off = before;
            return null;
          }

          public Void visitMethod(MethodTree m, String outer) {
            if (has(m.getModifiers(), TESTS)) {
              long start = positions.getStartPosition(unit, m), end = positions.getEndPosition(unit, m);
              long[] drop = {-1, -1};
              if (m.getBody() != null) {
                new TreeScanner<Void, Void>() {
                  public Void visitBlock(BlockTree b, Void v) {
                    for (var s : b.getStatements()) {
                      if (drop[0] < 0 && s instanceof ExpressionStatementTree && asserting(s)) {
                        drop[0] = positions.getStartPosition(unit, s);
                        drop[1] = positions.getEndPosition(unit, s);
                      }
                    }
                    return super.visitBlock(b, v);
                  }
                }.scan(m.getBody(), null);
              }
              // The name is the last identifier before the parameter list.
              var head = java.util.regex.Pattern.compile("\\b" + java.util.regex.Pattern.quote(m.getName().toString()) + "\\s*\\(");
              long from = positions.getEndPosition(unit, m.getReturnType());
              var at = head.matcher(text);
              long name = at.find((int) from) ? at.start() : -1;
              boolean disabled = off || has(m.getModifiers(), Set.of("Disabled", "Ignore"));
              System.out.println(String.join("\t", "test", path, outer + m.getName(), "" + start, "" + end, "" + name,
                  "" + disabled, "" + drop[0], "" + drop[1]));
            }
            return super.visitMethod(m, outer);
          }
        }.scan(unit, "");
      }
    }
  }
}
