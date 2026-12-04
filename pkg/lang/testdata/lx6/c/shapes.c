/*
 * License header with no gap: under the any-comment rule it binds to the
 * declaration directly below it.
 */
int licensed(void) { return 0; }

#include <stddef.h>

/* License-like header with a gap below it binds to nothing. */

/* plain_block is a plain block above a function. */
int plain_block(void) { return 0; }

/* gap is separated from its function by a blank line. */

int gap(void) { return 0; }

// line_run is documented by a run of line comments,
// two lines long.
int line_run(void) { return 0; }

/*
 * multi_line is documented by a block comment
 * over several lines.
 */
static int multi_line(void) { return 0; }

/* mixed forms: a block comment */
// followed by a line comment form one run.
int mixed_run(void) { return 0; }

int above_trailing; /* a trailing comment on the line above */
int after_trailing(void) { return 0; }

int decl_trailing(void) { return 0; } /* trailing on the declaration line */

/* on_line ends on the declaration line */ int on_line(void) { return 0; }

/* two_a is the doc of the first of two declarations on one line. */
int two_a(void) { return 1; } int two_b(void) { return 2; }

/* directive_between has a preprocessor line between. */
#define DIRECTIVE_GAP 1
int directive_between(void) { return 0; }

/* MAX_ITEMS is a documented macro. */
#define MAX_ITEMS 16

/* attributed carries a GNU attribute before the declaration. */
__attribute__((unused)) static int attributed(void) { return 0; }

/* point is a documented struct. */
struct point {
	/* x is a documented field. */
	int x;
	int y; /* y has only a trailing comment */

	/* z follows a blank line inside the struct. */
	int z;
};

/* color is a documented enum. */
enum color {
	/* RED is a documented enumerator. */
	RED,
	GREEN
};

/* handle_t is a documented typedef. */
typedef struct point handle_t;

/* counter is a documented global variable. */
int counter;

/* first */ /* second on the same line */
int two_on_line_above(void) { return 0; }

int undocumented(void) { return 0; }

#define FX_EXPORT __attribute__((visibility("default")))

/* exported has an export macro alone on the line above it, in its lead. */
FX_EXPORT
int exported(void) { return 0; }

/* tdef_t is a typedef of an anonymous struct with a body. */
typedef struct {
	int a;
	/* b is a documented member inside the typedef's body. */
	int b;
} tdef_t;

/* named_td is the typedef of a named struct: the typedef starts first. */
typedef struct named_td {
	int v;
} named_td_t;

/* uses_tag holds a field whose type is an elaborated struct. */
struct uses_tag {
	/* link has the elaborated struct type, which Clang also declares. */
	struct unseen_tag *link;
};

/* Dangling comment at the end of the file binds to nothing. */
