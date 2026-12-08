// Package clock tells the time of the machine.
package clock

import "time"

// System is the system clock in UTC.
type System struct{}

// Now returns the current time in UTC.
func (System) Now() time.Time { return time.Now().UTC() }
