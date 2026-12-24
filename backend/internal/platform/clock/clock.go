package clock

import "time"

// Clock provee la hora oficial del servidor en UTC (spec 05 TIME-02).
type Clock interface {
	Now() time.Time
}

// RealClock devuelve la hora real del sistema en UTC.
type RealClock struct{}

func (RealClock) Now() time.Time {
	return time.Now().UTC()
}

// FixedClock devuelve una hora fija configurable para pruebas deterministas.
type FixedClock struct {
	Current time.Time
}

func (c *FixedClock) Now() time.Time {
	return c.Current.UTC()
}

func (c *FixedClock) Advance(d time.Duration) {
	c.Current = c.Current.Add(d)
}
