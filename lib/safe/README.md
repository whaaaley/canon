# safe

Turns a panic into an error at a call boundary, synchronously or in a goroutine.

It leaves out logging and recovery policy; the caller decides what the error means.
