// KotlinParse judges Kotlin files by the compiler's own PSI parser: one line of
// accepted, rejected or other per argument. It parses and never runs a file.
// It needs the compiler jars of the kotlinc distribution (unshaded IntelliJ).
//   java -cp '<kotlinc>/lib/*' KotlinParse.java FILE...
import java.nio.charset.StandardCharsets;
import java.nio.file.*;
import org.jetbrains.kotlin.cli.jvm.compiler.EnvironmentConfigFiles;
import org.jetbrains.kotlin.cli.jvm.compiler.KotlinCoreEnvironment;
import com.intellij.openapi.Disposable;
import com.intellij.openapi.util.Disposer;
import com.intellij.psi.PsiErrorElement;
import com.intellij.psi.util.PsiTreeUtil;
import org.jetbrains.kotlin.config.CompilerConfiguration;
import org.jetbrains.kotlin.psi.KtPsiFactory;

public class KotlinParse {
    public static void main(String[] args) {
        Disposable disposable = Disposer.newDisposable();
        KotlinCoreEnvironment env = KotlinCoreEnvironment.createForProduction(
            disposable, new CompilerConfiguration(), EnvironmentConfigFiles.JVM_CONFIG_FILES);
        KtPsiFactory factory = new KtPsiFactory(env.getProject(), false);
        for (String path : args) {
            String verdict;
            try {
                String text = new String(Files.readAllBytes(Paths.get(path)), StandardCharsets.UTF_8)
                    .replace("\r\n", "\n");
                verdict = PsiTreeUtil.findChildOfType(factory.createFile("Judged.kt", text), PsiErrorElement.class) == null
                    ? "accepted" : "rejected";
            } catch (Exception | StackOverflowError e) {
                verdict = "other";
            }
            System.out.println(verdict);
        }
        Disposer.dispose(disposable);
    }
}
