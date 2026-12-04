/*
 * License header with no gap: a plain block comment is not a doc form
 * in Java, so it binds to nothing.
 */
package shapes;

import java.util.List;

/** Shapes is the fixture class: a plain Javadoc block above a class. */
public class Shapes {

    /** plainBlock is a plain Javadoc block above a method. */
    public int plainBlock() { return 0; }

    /** gap is separated from its method by a blank line. */

    public int gap() { return 0; }

    /**
     * multiLine is documented by a Javadoc block
     * over several lines.
     */
    public int multiLine() { return 0; }

    /** annotated has an annotation between the doc and the declaration. */
    @Deprecated
    public int annotated() { return 0; }

    @Deprecated
    /** insidePrefix has its doc inside the declaration prefix. */
    public int insidePrefix() { return 0; }

    int aboveTrailing; /** a trailing doc-form comment on the line above */
    int afterTrailing() { return 0; }

    int declTrailing() { return 0; } /** trailing on the declaration line */

    /** onLine ends on the declaration line */ int onLine() { return 0; }

    /** twoA is the doc of the first of two declarations on one line. */
    int twoA; int twoB;

    /* plainForm is under a plain block comment, which is not a doc form. */
    int plainForm() { return 0; }

    // lineForm is under a line comment, which is not a doc form.
    int lineForm() { return 0; }

    /** docThenLine has a line comment between its doc and itself. */
    // a line comment directly above
    int docThenLine() { return 0; }

    /** sharedA and sharedB are two fields of one declaration. */
    int sharedA, sharedB;

    /** count is a documented field. */
    private int count;

    /** Inner is a documented nested class. */
    static class Inner {
        /** innerMethod is a documented nested method. */
        void innerMethod() {}
    }

    /** Color is a documented enum. */
    enum Color {
        /** RED is a documented constant. */
        RED,
        GREEN
    }

    /** Api is a documented interface. */
    interface Api {
        /** call is a documented interface method. */
        void call();
    }

    /** Pair is a documented record. */
    record Pair(int left, int right) {}

    /** Shapes is a documented constructor. */
    public Shapes() {}

    /**/
    int emptyBlock() { return 0; }

    int undocumented() { return 0; }
}

/** Marker is a documented annotation type. */
@interface Marker {}

/*
 * Licensed-style header directly above a top-level class: not a doc form.
 */
class Licensed {}

/**
 * Licensed-style Javadoc header with a gap below it.
 */

class LicensedGap {}

/** Indented is a documented class. */
class Indented {
    /** outer sits directly above the annotation; the doc below is inside the prefix. */
    @Deprecated
    /** insidePrefix has its indented doc inside the declaration prefix. */
    public int insidePrefix() { return 0; }
}
