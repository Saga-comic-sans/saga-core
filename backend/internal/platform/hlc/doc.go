// Package hlc is a hybrid logical clock packed in an int64: the high 48 bits
// hold the physical time in Unix milliseconds, the low 16 bits a logical
// counter. Timestamps only grow, even when the wall clock goes backwards.
package hlc
