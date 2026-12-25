package shapes

import kotlin.math.abs

/** Shapes is documented. */
class Shapes(
    /** The width. */
    val width: Int,
    val height: Int,
) {
    /**
     * Area is documented.
     */
    fun area(): Int = width * height

    /** Annotated is documented. */
    @Deprecated("x")
    fun annotated() {}

    /** Own line annotation, same line modifiers. */
    @JvmStatic private fun modifiers() {}

    // plain line
    fun lineComment() {}

    /* plain block */
    fun plainBlock() {}

    /** Gap. */

    fun gap() {}

    val x = 1 /** trailing */
    fun afterTrailing() {}

    /** A property. */
    var counter: Int = 0

    /** A secondary constructor. */
    constructor() : this(0, 0)

    /** Companion. */
    companion object Factory {
        /** A constant. */
        const val K = 1
    }

    /** Doc above a plain comment. */
    // note
    fun noted() {}
}

/** An interface. */
interface Named {
    /** A member. */
    fun name(): String
}

/** An object. */
object Single

/** An enum. */
enum class Color {
    /** Red. */
    RED,
    GREEN,
}

/** An alias. */
typealias Id = String

/** A top function. */
fun <T> top(t: T): T = t

/** An extension. */
fun Int.double() = this * 2

/** An annotation class. */
annotation class Tag
