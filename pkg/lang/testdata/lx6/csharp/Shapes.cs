// License header with no gap: a plain line comment is not a doc form in C#,
// so it binds to nothing.
using System;

/// <summary>License-like doc header with a gap below it.</summary>

namespace Shapes
{
    /// <summary>Widget is a plain doc block above a class.</summary>
    public class Widget
    {
        /// <summary>PlainBlock is a plain doc block above a method.</summary>
        public int PlainBlock() { return 0; }

        /// <summary>Gap is separated from its method by a blank line.</summary>

        public int Gap() { return 0; }

        /**
         * <summary>MultiLine is documented by a doc block
         * over several lines.</summary>
         */
        public int MultiLine() { return 0; }

        /// <summary>Attributed has an attribute between the doc and the declaration.</summary>
        [Obsolete]
        public int Attributed() { return 0; }

        [Obsolete]
        /// <summary>InsidePrefix has its doc inside the declaration prefix.</summary>
        public int InsidePrefix() { return 0; }

        int aboveTrailing; /// a trailing doc-form comment on the line above
        int AfterTrailing() { return 0; }

        int DeclTrailing() { return 0; } /// trailing on the declaration line

        /** OnLine ends on the declaration line */ int OnLine() { return 0; }

        /// <summary>twoA is the doc of the first of two declarations on one line.</summary>
        int twoA; int twoB;

        /// <summary>DirectiveBetween has a preprocessor line between.</summary>
#if DEBUG
        public int DirectiveBetween() { return 0; }
#endif

        //// QuadSlash is under four slashes, which is not a doc form.
        public int QuadSlash() { return 0; }

        // LineForm is under a plain line comment, which is not a doc form.
        public int LineForm() { return 0; }

        /* BlockForm is under a plain block comment, which is not a doc form. */
        public int BlockForm() { return 0; }

        /// <summary>sharedA and sharedB are two fields of one declaration.</summary>
        int sharedA, sharedB;

        /// <summary>Count is a documented property.</summary>
        public int Count { get; set; }

        /// <summary>Changed is a documented event.</summary>
        public event EventHandler Changed;

        /// <summary>Widget is a documented constructor.</summary>
        public Widget() { }

        /// <summary>Inner is a documented nested struct.</summary>
        public struct Inner
        {
            /// <summary>Value is a documented nested field.</summary>
            public int Value;
        }

        public int Undocumented() { return 0; }
    }

    /// <summary>Color is a documented enum.</summary>
    public enum Color
    {
        /// <summary>Red is a documented member.</summary>
        Red,
        Green
    }

    /// <summary>IApi is a documented interface.</summary>
    public interface IApi
    {
        /// <summary>Call is a documented interface method.</summary>
        void Call();
    }

    /// <summary>Handler is a documented delegate.</summary>
    public delegate void Handler(int value);

    /// <summary>Indented is a documented class.</summary>
    public class Indented
    {
        /// <summary>outer sits directly above the attribute; the doc below is inside the prefix.</summary>
        [Obsolete]
        /// <summary>InsidePrefix has its indented doc inside the declaration prefix.</summary>
        public int InsidePrefix() { return 0; }
    }
}
