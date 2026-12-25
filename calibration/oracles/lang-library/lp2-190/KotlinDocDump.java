// The Kotlin compiler's own parser answers which KDoc each declaration has (KtDeclaration.getDocComment).
// Usage: java -cp '<ktc>/*' KotlinDocDump.java <root> <filelist>. Prints path, name line, name, doc first line,
// doc last line, parse errors of the file (0 or 1), tab separated; 0 0 is no doc.
import java.nio.charset.StandardCharsets;
import java.nio.file.*;
import org.jetbrains.kotlin.cli.common.messages.MessageCollector;
import org.jetbrains.kotlin.cli.jvm.compiler.EnvironmentConfigFiles;
import org.jetbrains.kotlin.cli.jvm.compiler.KotlinCoreEnvironment;
import org.jetbrains.kotlin.com.intellij.openapi.util.Disposer;
import org.jetbrains.kotlin.com.intellij.psi.PsiElement;
import org.jetbrains.kotlin.com.intellij.psi.PsiErrorElement;
import org.jetbrains.kotlin.com.intellij.psi.util.PsiTreeUtil;
import org.jetbrains.kotlin.config.CommonConfigurationKeys;
import org.jetbrains.kotlin.config.CompilerConfiguration;
import org.jetbrains.kotlin.psi.*;

public class KotlinDocDump {
    public static void main(String[] args) throws Exception {
        CompilerConfiguration conf = new CompilerConfiguration();
        conf.put(CommonConfigurationKeys.MESSAGE_COLLECTOR_KEY, MessageCollector.Companion.getNONE());
        conf.put(CommonConfigurationKeys.MODULE_NAME, "docs");
        KotlinCoreEnvironment env = KotlinCoreEnvironment.createForProduction(
            Disposer.newDisposable(), conf, EnvironmentConfigFiles.JVM_CONFIG_FILES);
        KtPsiFactory factory = new KtPsiFactory(env.getProject(), false);
        Path root = Paths.get(args[0]);
        for (String rel : Files.readAllLines(Paths.get(args[1]))) {
            String text = new String(Files.readAllBytes(root.resolve(rel)), StandardCharsets.UTF_8).replace("\r\n", "\n");
            if (text.startsWith("\uFEFF")) text = text.substring(1);
            KtFile file = factory.createFile("F.kt", text);
            int bad = PsiTreeUtil.findChildOfType(file, PsiErrorElement.class) != null ? 1 : 0;
            for (KtDeclaration d : PsiTreeUtil.findChildrenOfType(file, KtDeclaration.class)) {
                PsiElement name = null;
                String n = null;
                if (d instanceof KtSecondaryConstructor c) {
                    name = c.getConstructorKeyword();
                    n = "constructor";
                } else if (d instanceof KtNamedDeclaration nd && nd.getNameIdentifier() != null) {
                    name = nd.getNameIdentifier();
                    n = nd.getName();
                }
                if (name == null) continue;
                int s = 0, e = 0;
                PsiElement doc = d.getDocComment();
                if (doc != null) {
                    s = line(text, doc.getTextRange().getStartOffset());
                    e = line(text, doc.getTextRange().getEndOffset() - 1);
                }
                System.out.println(rel + "\t" + line(text, name.getTextRange().getStartOffset()) + "\t" + n + "\t" + s + "\t" + e + "\t" + bad);
            }
        }
    }

    static String last = null;
    static int[] starts;

    static int line(String text, int off) {
        if (text != last) {
            last = text;
            starts = java.util.stream.IntStream.concat(java.util.stream.IntStream.of(0),
                java.util.stream.IntStream.range(0, text.length()).filter(i -> text.charAt(i) == '\n').map(i -> i + 1)).toArray();
        }
        int k = java.util.Arrays.binarySearch(starts, off);
        return k >= 0 ? k + 1 : -k - 1;
    }
}
