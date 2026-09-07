package settings

import "testing"

func TestBuildInvoiceSellerSnapshotCopiesOptionalValues(t *testing.T) {
	uid, key := "CHE-123", "seller/logo.png"
	hash := [32]byte{1, 2, 3}
	source := SellerSettings{LegalName: "A", UID: &uid, LogoPath: &key, LogoSHA256: &hash}
	snapshot := BuildInvoiceSellerSnapshot(source)
	uid = "changed"
	key = "seller/new.png"
	hash[0] = 9
	if snapshot.LegalName != "A" || snapshot.UID == nil || *snapshot.UID != "CHE-123" ||
		snapshot.LogoPath == nil || *snapshot.LogoPath != "seller/logo.png" || snapshot.LogoSHA256 == nil || snapshot.LogoSHA256[0] != 1 {
		t.Fatal("le snapshot a suivi les mutations des settings")
	}
}
