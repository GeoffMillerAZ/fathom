import com.github.javaparser.JavaParser;
import com.github.javaparser.ParserConfiguration;
import java.nio.file.Path;
import java.util.ArrayList;

class NativeJava {
    public static void main(String[] args) throws Exception {
        var config = new ParserConfiguration()
            .setLanguageLevel(ParserConfiguration.LanguageLevel.BLEEDING_EDGE);
        var parser = new JavaParser(config);
        var results = new ArrayList<Boolean>();
        for (String path : args) {
            results.add(parser.parse(Path.of(path)).isSuccessful());
        }
        System.out.println(results);
    }
}
