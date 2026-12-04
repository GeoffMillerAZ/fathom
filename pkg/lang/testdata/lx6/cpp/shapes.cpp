// License header with no gap: any comment run binds, so it documents
// the declaration directly below it.
int licensed() { return 0; }

#include <cstddef>

// License-like header with a gap below it binds to nothing.

/// plain_block is a plain block above a function.
int plain_block() { return 0; }

// gap is separated from its function by a blank line.

int gap() { return 0; }

/*
 * multi_line is documented by a block comment
 * over several lines.
 */
static int multi_line() { return 0; }

/** doc form */
// and a plain line comment form one run in C++.
int mixed_run() { return 0; }

int above_trailing; // a trailing comment on the line above
int after_trailing() { return 0; }

int decl_trailing() { return 0; } // trailing on the declaration line

/* on_line ends on the declaration line */ int on_line() { return 0; }

// two_a is the doc of the first of two declarations on one line.
int two_a() { return 1; } int two_b() { return 2; }

// directive_between has a preprocessor line between.
#define DIRECTIVE_GAP 1
int directive_between() { return 0; }

// MAX_ITEMS is a documented macro.
#define MAX_ITEMS 16

// nodiscard_fn has a C++ attribute in its lead.
[[nodiscard]] int nodiscard_fn() { return 0; }

// identity is a function template: template<> is in the lead.
template <typename T>
T identity(T value) { return value; }

template <typename T>
// inside_prefix has a comment inside the declaration prefix.
T inside_prefix(T value) { return value; }

// ns is a documented namespace.
namespace ns {

// Widget is a documented class.
class Widget {
public:
	// size is a documented method.
	int size() const { return 0; }

	/// count_ is a documented field.
	int count_;
	int other_; // only a trailing comment

	// Kind is a nested enum.
	enum class Kind {
		// Small is a documented enumerator.
		Small,
		Large
	};
};

// Point is a documented struct.
struct Point {
	int x, y;
};

}  // namespace ns

// Handle is a documented alias.
using Handle = ns::Widget;

// Legacy is a documented typedef.
typedef int Legacy;

// counter is a documented variable.
int counter = 0;

int undocumented() { return 0; }

// inside_prefix_space reads 0: the indented comment below is inside the prefix.
template <typename T>
  // an own-line comment indented with spaces, inside the prefix
T inside_prefix_space(T value) { return value; }

// inside_prefix_tab reads 0: the indented comment below is inside the prefix.
template <typename T>
	// an own-line comment indented with a tab, inside the prefix
T inside_prefix_tab(T value) { return value; }

// Dangling comment at the end of the file binds to nothing.
