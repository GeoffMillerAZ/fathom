// Write JavaParser's identifier token ranges, one JSON object per line.
//
// Run as: java -cp javaparser-core-3.28.2.jar TokenDump.java CORPUS NAME:SCOPE:FILES... > rows.jsonl
// CORPUS holds one git checkout per subject, named as in
// calibration/oracles/deps-java/pins.json. A file that does not parse is not
// native-accepted and has no ranges. A name is an identifier token, or the
// token of a SimpleName or Name node. An inferred var is not a name. Ranges are byte offsets into the file.
import com.github.javaparser.GeneratedJavaParserConstants;
import com.github.javaparser.JavaParser;
import com.github.javaparser.JavaToken;
import com.github.javaparser.ParserConfiguration;
import com.github.javaparser.ast.expr.Name;
import com.github.javaparser.ast.expr.SimpleName;
import com.github.javaparser.ast.type.VarType;
import java.nio.charset.StandardCharsets;
import java.nio.file.*;
import java.util.*;

public class TokenDump {
    public static void main(String[] args) throws Exception {
        JavaParser parser = new JavaParser(new ParserConfiguration()
            .setLanguageLevel(ParserConfiguration.LanguageLevel.BLEEDING_EDGE));
        for (int i = 1; i < args.length; i++) {
            String[] subject = args[i].split(":");
            Path root = Paths.get(args[0], subject[0]);
            Process git = new ProcessBuilder("git", "-C", root.toString(), "ls-files", "-s", "-z", "--", subject[1]).start();
            String listed = new String(git.getInputStream().readAllBytes(), StandardCharsets.UTF_8);
            List<String> names = Arrays.stream(listed.split("\0"))
                .filter(e -> e.startsWith("100") && e.endsWith(".java"))
                .map(e -> e.substring(e.indexOf('\t') + 1)).sorted().toList();
            if (names.size() != Integer.parseInt(subject[2])) throw new IllegalStateException(subject[0] + ": selection changed");
            for (String name : names) dump(parser, subject[0] + "/" + name, Files.readAllBytes(root.resolve(name)));
        }
    }

    static void dump(JavaParser parser, String path, byte[] source) {
        String text = new String(source, StandardCharsets.UTF_8);
        var result = parser.parse(text);
        StringBuilder spans = new StringBuilder();
        if (result.isSuccessful()) {
            var unit = result.getResult().orElseThrow();
            Set<JavaToken> named = Collections.newSetFromMap(new IdentityHashMap<>());
            unit.walk(SimpleName.class, n -> named.add(n.getTokenRange().orElseThrow().getEnd()));
            unit.walk(Name.class, n -> named.add(n.getTokenRange().orElseThrow().getEnd()));
            Set<JavaToken> inferred = Collections.newSetFromMap(new IdentityHashMap<>());
            unit.walk(VarType.class, n -> inferred.add(n.getTokenRange().orElseThrow().getEnd()));
            // Line starts and the byte offset of each character.
            List<Integer> lines = new ArrayList<>(List.of(0));
            int[] bytes = new int[text.length() + 1];
            for (int i = 0; i < text.length(); i++) {
                char c = text.charAt(i);
                int width = c < 0x80 ? 1 : c < 0x800 ? 2 : Character.isSurrogate(c) ? 2 : 3;
                bytes[i + 1] = bytes[i] + width;
                if (c == '\n' || c == '\r' && (i + 1 == text.length() || text.charAt(i + 1) != '\n')) lines.add(i + 1);
            }
            for (JavaToken t = unit.getTokenRange().orElseThrow().getBegin(); t != null; t = t.getNextToken().orElse(null)) {
                if (inferred.contains(t) || t.getKind() != GeneratedJavaParserConstants.IDENTIFIER && !named.contains(t)) continue;
                var range = t.getRange().orElseThrow();
                int start = lines.get(range.begin.line - 1) + range.begin.column - 1;
                int end = lines.get(range.end.line - 1) + range.end.column;
                if (!spans.isEmpty()) spans.append(',');
                spans.append('[').append(bytes[start]).append(',').append(bytes[end]).append(']');
            }
        }
        System.out.println("{\"path\":\"" + path + "\",\"source\":\"" + Base64.getEncoder().encodeToString(source)
            + "\",\"accepted\":" + result.isSuccessful() + ",\"names\":[" + spans + "]}");
    }
}
