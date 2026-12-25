// The Kotlin compiler's own parser answers where each named function's header lies and where its first literal is.
// Usage: java -cp '<ktc>/*' KotlinSigDump.java <root> <filelist>. Prints one JSON object per function: path, name
// line, name, header (comments as one space, ending before the first literal), cut. The rows hold source text:
// keep the dump in a scratch folder.
import java.nio.charset.StandardCharsets;
import java.nio.file.*;
import org.jetbrains.kotlin.cli.common.messages.MessageCollector;
import org.jetbrains.kotlin.cli.jvm.compiler.EnvironmentConfigFiles;
import org.jetbrains.kotlin.cli.jvm.compiler.KotlinCoreEnvironment;
import org.jetbrains.kotlin.com.intellij.openapi.util.Disposer;
import org.jetbrains.kotlin.com.intellij.psi.PsiComment;
import org.jetbrains.kotlin.com.intellij.psi.PsiElement;
import org.jetbrains.kotlin.com.intellij.psi.PsiErrorElement;
import org.jetbrains.kotlin.com.intellij.psi.util.PsiTreeUtil;
import org.jetbrains.kotlin.config.CommonConfigurationKeys;
import org.jetbrains.kotlin.config.CompilerConfiguration;
import org.jetbrains.kotlin.psi.*;

public class KotlinSigDump {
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
            if (bad == 1) continue;
            for (KtNamedFunction f : PsiTreeUtil.findChildrenOfType(file, KtNamedFunction.class)) {
                PsiElement name = f.getNameIdentifier();
                if (name == null) continue;
                // The header runs to the "=" or the block of the body.
                PsiElement body = f.getEqualsToken() != null ? f.getEqualsToken() : f.getBodyBlockExpression();
                int start = f.getTextRange().getStartOffset();
                int end = body != null ? body.getTextRange().getStartOffset() : f.getTextRange().getEndOffset();
                boolean cut = false;
                for (PsiElement p : PsiTreeUtil.findChildrenOfAnyType(f, KtStringTemplateExpression.class, KtConstantExpression.class)) {
                    if (p instanceof KtConstantExpression && p.getText().charAt(0) != 39) continue;
                    int at = p.getTextRange().getStartOffset();
                    if (at < end) {
                        end = at;
                        cut = true;
                    }
                }
                StringBuilder header = new StringBuilder();
                for (PsiElement leaf = PsiTreeUtil.getDeepestFirst(f); leaf != null && leaf.getTextRange().getStartOffset() < end;
                        leaf = PsiTreeUtil.nextLeaf(leaf)) {
                    if (leaf.getTextRange().getStartOffset() < start) continue;
                    header.append(PsiTreeUtil.getParentOfType(leaf, PsiComment.class, false) != null ? " " : leaf.getText());
                }
                System.out.println("{\"path\":" + json(rel) + ",\"line\":" + line(text, name.getTextRange().getStartOffset())
                    + ",\"name\":" + json(f.getName()) + ",\"header\":" + json(header.toString()) + ",\"cut\":" + cut + "}");
            }
        }
    }

    static String json(String s) {
        StringBuilder b = new StringBuilder("\"");
        for (char c : s.toCharArray()) {
            if (c == '"' || c == '\\') b.append('\\').append(c);
            else if (c < 32) b.append(String.format("\\u%04x", (int) c));
            else b.append(c);
        }
        return b.append('"').toString();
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
