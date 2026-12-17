package store

import "context"

// LicenseRow is the stored licence information.
type LicenseRow struct {
	MachineCode    string
	Key            string
	Type           string
	ShopName       string
	IssuedOn       string
	ExpiresOn      string
	TrialStartedOn string
	LastSeenOn     string
}

// GetLicense reads the licence row.
func (s *Store) GetLicense(ctx context.Context) (LicenseRow, error) {
	var l LicenseRow
	err := s.DB.QueryRowContext(ctx, `SELECT machine_code,license_key,type,shop_name,issued_on,expires_on,trial_started_on,last_seen_on FROM license WHERE id=1`).
		Scan(&l.MachineCode, &l.Key, &l.Type, &l.ShopName, &l.IssuedOn, &l.ExpiresOn, &l.TrialStartedOn, &l.LastSeenOn)
	return l, err
}

// SaveLicense writes the licence row.
func (s *Store) SaveLicense(ctx context.Context, l LicenseRow) error {
	now := s.stamp()
	_, err := s.DB.ExecContext(ctx, `INSERT INTO license(id,machine_code,license_key,type,shop_name,issued_on,expires_on,trial_started_on,last_seen_on,created_at,updated_at)
		VALUES(1,?,?,?,?,?,?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET machine_code=excluded.machine_code, license_key=excluded.license_key, type=excluded.type,
		shop_name=excluded.shop_name, issued_on=excluded.issued_on, expires_on=excluded.expires_on, trial_started_on=excluded.trial_started_on,
		last_seen_on=excluded.last_seen_on, updated_at=excluded.updated_at`,
		l.MachineCode, l.Key, l.Type, l.ShopName, l.IssuedOn, l.ExpiresOn, l.TrialStartedOn, l.LastSeenOn, now, now)
	return err
}
