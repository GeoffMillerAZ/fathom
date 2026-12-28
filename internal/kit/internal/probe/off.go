// Copied from app-kit. Return a fix with: slipstock back app-kit

//go:build !appkitdev

// Package probe says whether this program is one that somebody works on, which appkit dev builds with the
// tag appkitdev. Everything for developers stands inside of if probe.On, so the compiler leaves it out of
// every other program.
package probe

// On is true in a program that somebody works on.
const On = false
