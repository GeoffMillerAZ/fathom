<?php

namespace Shapes;

use Countable;

/** An interface. */
interface Named
{
    /** A member. */
    public function name(): string;
}

/** A trait. */
trait Greets
{
    /** Greets. */
    public function greet() {}
}

/** An enum. */
enum Color
{
    /** Red. */
    case Red;
    case Green;
}

/**
 * A class.
 */
#[\AllowDynamicProperties]
final class Shapes
{
    /** A constant. */
    const K = 1;

    /** A property. */
    private $width = 0;

    /** A promoted constructor. */
    public function __construct(
        /** Height. */
        public int $height = 0,
    ) {}

    /** Attributed. */
    #[Deprecated]
    public static function attributed() {}

    // plain line
    public function lineComment() {}

    /* plain block */
    public function plainBlock() {}

    /** Gap. */

    public function gap() {}

    /** Doc above a plain comment. */
    // note
    public function noted() {}

    public $x = 1; /** trailing */
    public function afterTrailing() {}
}

/** A function. */
function top() {}

/** A constant. */
const LIMIT = 2;

/** Closed tag. */
?>
<?php
function afterClose() {}

$s = <<<TXT
/** not a doc */
TXT;
function afterHeredoc() {}
