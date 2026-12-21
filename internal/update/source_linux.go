//go:build linux

package update

// CheckoutVersion reports whether v is a version a checkout build links.
func CheckoutVersion(v string) bool {
	return v == unlinkedVersion || describeSuffix.MatchString(v)
}
