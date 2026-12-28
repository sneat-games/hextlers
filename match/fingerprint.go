package match

import "github.com/sneat-games/hextlers/packs"

// StandardRules binds the exact embedded provider scripts and host adapter,
// including code outside the pack archives. Keep the profile in the digest.
func StandardRules(revision, profile string) (*Session, [32]byte, error) {
	return fingerprint("standard,cities-and-knights", revision, profile)
}

func fingerprint(ids, revision, profile string) (*Session, [32]byte, error) {
	selection, err := packs.Compose(ids)
	if err != nil {
		return nil, [32]byte{}, err
	}
	bundle := standardBundle(selection)
	session, err := bind(selection, bundle.Scout, bundle.Bridge)
	return session, bundle.fingerprint(revision, profile), err
}
