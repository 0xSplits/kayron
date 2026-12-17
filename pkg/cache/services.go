package cache

import "slices"

// Services returns all cached service release artifacts, including those of any
// preview deployments. The returned list is a copy, because other operator
// functions may update the cache concurrently.
func (c *Cache) Services() []Object {
	{
		c.mut.Lock()
		defer c.mut.Unlock()
	}

	return slices.Clone(c.ser)
}
