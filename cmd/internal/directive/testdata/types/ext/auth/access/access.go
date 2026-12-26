// Package access stands in for github.com/epistemer/auth/access in the
// types cases: only *Perm's identity matters.
package access

type Perm struct{ key string }

func Permission(key, text string) *Perm { return &Perm{key: key} }

func (p *Perm) Key() string { return p.key }
