// Decls reads Kotlin files with the compiler's parser and lexer
// (kotlin-compiler-embeddable 2.3.20, see ../../kotlin-psi/README.md). For
// each path in the list file it writes "F path rejected", then one line per
// declaration: "D name line own heads id layout". own is a digest of the lexer
// tokens of the declaration without whitespace and comments. heads is a
// digest of the package, the imports and the enclosing headers. layout is a
// digest of where the lines of both break, and ends each line.
//
//	java -cp '<ktc>/*' Decls.java LIST OUT
import java.nio.charset.StandardCharsets;
import java.nio.file.*;
import java.security.MessageDigest;
import java.util.*;

import org.jetbrains.kotlin.cli.common.messages.MessageCollector;
import org.jetbrains.kotlin.cli.jvm.compiler.EnvironmentConfigFiles;
import org.jetbrains.kotlin.cli.jvm.compiler.KotlinCoreEnvironment;
import org.jetbrains.kotlin.com.intellij.openapi.util.Disposer;
import org.jetbrains.kotlin.com.intellij.psi.PsiElement;
import org.jetbrains.kotlin.com.intellij.psi.PsiErrorElement;
import org.jetbrains.kotlin.com.intellij.psi.PsiFileFactory;
import org.jetbrains.kotlin.com.intellij.psi.util.PsiTreeUtil;
import org.jetbrains.kotlin.config.CommonConfigurationKeys;
import org.jetbrains.kotlin.config.CompilerConfiguration;
import org.jetbrains.kotlin.idea.KotlinLanguage;
import org.jetbrains.kotlin.lexer.KotlinLexer;
import org.jetbrains.kotlin.lexer.KtTokens;
import org.jetbrains.kotlin.psi.*;

public class Decls {
    public static void main(String[] args) throws Exception {
        CompilerConfiguration cfg = new CompilerConfiguration();
        cfg.put(CommonConfigurationKeys.MESSAGE_COLLECTOR_KEY, MessageCollector.Companion.getNONE());
        cfg.put(CommonConfigurationKeys.MODULE_NAME, "decls");
        KotlinCoreEnvironment env = KotlinCoreEnvironment.createForProduction(
                Disposer.newDisposable(), cfg, EnvironmentConfigFiles.JVM_CONFIG_FILES);
        PsiFileFactory factory = PsiFileFactory.getInstance(env.getProject());
        StringBuilder out = new StringBuilder();
        for (String path : Files.readAllLines(Path.of(args[0]))) {
            String text = new String(Files.readAllBytes(Path.of(path)), StandardCharsets.UTF_8).replace("\r\n", "\n");
            PsiElement file = factory.createFileFromText("f.kt", KotlinLanguage.INSTANCE, text);
            boolean bad = !PsiTreeUtil.findChildrenOfType(file, PsiErrorElement.class).isEmpty();
            out.append("F\t").append(path).append('\t').append(bad).append('\n');
            String top = "";
            if (file instanceof KtFile kf) {
                top = tokens(kf.getPackageDirective() == null ? "" : kf.getPackageDirective().getText())
                        + tokens(kf.getImportList() == null ? "" : kf.getImportList().getText())
                        + tokens(kf.getFileAnnotationList() == null ? "" : kf.getFileAnnotationList().getText());
            }
            for (KtNamedDeclarationOrCtor d : declarations(file)) {
                PsiElement node = d.node;
                StringBuilder heads = new StringBuilder(top);
                StringBuilder id = new StringBuilder(d.kind);
                StringBuilder layout = new StringBuilder(lines(own(node)));
                List<String> owners = new ArrayList<>();
                for (PsiElement p = node.getParent(); p != null && p != file; p = p.getParent()) {
                    if (!(p instanceof KtDeclaration)) continue;
                    heads.append(tokens(header((KtDeclaration) p)));
                    layout.append('|').append(lines(header((KtDeclaration) p)));
                    if (p instanceof KtNamedDeclaration n && n.getName() != null) owners.add(0, n.getName());
                }
                id.append(' ').append(String.join(".", owners)).append(' ').append(d.name);
                int line = 1;
                for (int i = 0; i < d.nameOffset; i++) if (text.charAt(i) == '\n') line++;
                out.append("D\t").append(d.name).append('\t').append(line).append('\t')
                        .append(digest(tokens(own(node)))).append('\t')
                        .append(digest(heads.toString())).append('\t').append(id).append('\t')
                        .append(digest(layout.toString())).append('\n');
            }
        }
        Files.writeString(Path.of(args[1]), out.toString());
        System.exit(0);
    }

    record KtNamedDeclarationOrCtor(PsiElement node, String kind, String name, int nameOffset) {}

    static List<KtNamedDeclarationOrCtor> declarations(PsiElement file) {
        List<KtNamedDeclarationOrCtor> out = new ArrayList<>();
        for (PsiElement e : PsiTreeUtil.findChildrenOfType(file, PsiElement.class)) {
            if (e instanceof KtSecondaryConstructor c) {
                out.add(new KtNamedDeclarationOrCtor(e, "constructor", "constructor",
                        c.getConstructorKeyword().getTextRange().getStartOffset()));
                continue;
            }
            if (!(e instanceof KtNamedDeclaration n) || n.getName() == null || n.getNameIdentifier() == null) continue;
            String kind;
            if (e instanceof KtEnumEntry) kind = "enumEntry";
            else if (e instanceof KtClassOrObject) kind = "type";
            else if (e instanceof KtNamedFunction) kind = "function";
            else if (e instanceof KtTypeAlias) kind = "typealias";
            else if (e instanceof KtProperty p && !p.isLocal()) kind = "property";
            else if (e instanceof KtParameter p && p.hasValOrVar()) kind = "property";
            else continue;
            out.add(new KtNamedDeclarationOrCtor(e, kind, n.getName().replace("`", ""),
                    n.getNameIdentifier().getTextRange().getStartOffset()));
        }
        return out;
    }

    // own is the text of a declaration. The parser keeps the separator after
    // an enum entry inside it, which is no token of the entry.
    static String own(PsiElement node) {
        String text = node.getText();
        if (node instanceof KtEnumEntry) {
            for (PsiElement c = node.getLastChild(); c != null; c = c.getPrevSibling()) {
                String t = c.getNode().getElementType() == KtTokens.COMMA || c.getNode().getElementType() == KtTokens.SEMICOLON ? c.getText() : null;
                if (t != null) return text.substring(0, c.getStartOffsetInParent());
            }
        }
        return text;
    }

    static String header(KtDeclaration d) {
        PsiElement body = null;
        if (d instanceof KtClassOrObject c) body = c.getBody();
        else if (d instanceof KtNamedFunction f) body = f.getBodyExpression();
        else if (d instanceof KtProperty p) body = p.getInitializer();
        String text = d.getText();
        return body == null ? text : text.substring(0, body.getTextRange().getStartOffset() - d.getTextRange().getStartOffset());
    }

    static String tokens(String text) {
        KotlinLexer lexer = new KotlinLexer();
        lexer.start(text);
        StringBuilder b = new StringBuilder();
        for (; lexer.getTokenType() != null; lexer.advance()) {
            if (lexer.getTokenType() == KtTokens.WHITE_SPACE || KtTokens.COMMENTS.contains(lexer.getTokenType())) continue;
            String t = lexer.getTokenText();
            b.append(lexer.getTokenType()).append(':').append(t.length()).append(':').append(t);
        }
        return b.toString();
    }

    // lines is the tokens of text with a mark where a line breaks between two.
    static String lines(String text) {
        KotlinLexer lexer = new KotlinLexer();
        lexer.start(text);
        StringBuilder b = new StringBuilder();
        boolean broken = false;
        for (; lexer.getTokenType() != null; lexer.advance()) {
            if (lexer.getTokenType() == KtTokens.WHITE_SPACE || KtTokens.COMMENTS.contains(lexer.getTokenType())) {
                broken |= lexer.getTokenText().indexOf('\n') >= 0;
                continue;
            }
            if (broken && !b.isEmpty()) b.append("\n");
            broken = false;
            b.append(tokens(lexer.getTokenText()));
        }
        return b.toString();
    }

    static String digest(String s) throws Exception {
        return HexFormat.of().formatHex(MessageDigest.getInstance("SHA-256").digest(s.getBytes(StandardCharsets.UTF_8)));
    }
}
