package main

import "time"

// systemClock is the machine's clock in UTC, the one the runtime hands to
// the packages that take a clock.
type systemClock struct{}

// Now returns the current time in UTC.
func (systemClock) Now() time.Time { return time.Now().UTC() }
