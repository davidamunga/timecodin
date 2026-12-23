package store

import "context"

// LockedOut says whether an account can only be opened with its API key: it
// has no password, outside sign-in or passkey yet.
func LockedOut(ctx context.Context, st Store, u User) (bool, error) {
	_, hash, err := st.UserForLogin(ctx, u.Username)
	if err != nil || hash != "" {
		return false, err
	}
	if ids, err := st.Identities(ctx, u.ID); err != nil || len(ids) > 0 {
		return false, err
	}
	keys, err := st.Passkeys(ctx, u.ID)
	return err == nil && len(keys) == 0, err
}
