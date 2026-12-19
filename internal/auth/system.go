package auth

// SystemAvailable reports whether this binary can check the system's own account passwords:
// through PAM (glibc builds) or /etc/shadow (the musl build, for systems without PAM).
const SystemAvailable = PAMAvailable || ShadowAvailable

// System returns the authenticator for the system's accounts in this build.
func System() Authenticator {
	if PAMAvailable {
		return PAM{}
	}
	return Shadow{}
}
