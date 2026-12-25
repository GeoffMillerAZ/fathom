import com.sun.source.util.JavacTask;
import java.io.IOException;
import java.net.URI;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.List;
import javax.tools.Diagnostic;
import javax.tools.DiagnosticCollector;
import javax.tools.JavaCompiler;
import javax.tools.JavaFileObject;
import javax.tools.SimpleJavaFileObject;
import javax.tools.ToolProvider;

/** The replay.rb judge for Java: javac's parser alone, one verdict a file. */
public class JavaParse {
  public static void main(String[] args) {
    JavaCompiler compiler = ToolProvider.getSystemJavaCompiler();
    for (String path : args) {
      System.out.println(verdict(compiler, path));
    }
  }

  static String verdict(JavaCompiler compiler, String path) {
    try {
      String source = new String(Files.readAllBytes(Path.of(path)), StandardCharsets.UTF_8);
      var diagnostics = new DiagnosticCollector<JavaFileObject>();
      var file = new SimpleJavaFileObject(URI.create("string:///F.java"), JavaFileObject.Kind.SOURCE) {
        @Override public CharSequence getCharContent(boolean ignore) { return source; }
        @Override public boolean isNameCompatible(String n, JavaFileObject.Kind k) { return true; }
      };
      var task = (JavacTask) compiler.getTask(null, null, diagnostics, List.of("-proc:none"), null, List.of(file));
      task.parse();
      boolean bad = diagnostics.getDiagnostics().stream().anyMatch(d -> d.getKind() == Diagnostic.Kind.ERROR);
      return bad ? "rejected" : "accepted";
    } catch (IOException | RuntimeException | StackOverflowError e) {
      return "other";
    }
  }
}
