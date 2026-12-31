package linkage

import (
 "errors"
 "testing"
 "time"
)

func TestPairingAcceptsBothValuesAndConsumesCode(t *testing.T) {
 m:=NewManager(); now:=time.Date(2026,12,31,12,0,0,0,time.UTC)
 code,expires,err:=m.NewPairingCode(now); if err!=nil { t.Fatal(err) }
 if len(code)!=PairingCodeDigits || !expires.Equal(now.Add(PairingCodeTTL)) { t.Fatalf("invalid code/expiry: %q %v",code,expires) }
 s,err:=m.ApplyPairing(code," watch-123 "," fcm-secret ",now.Add(time.Second)); if err!=nil { t.Fatal(err) }
 if !s.Linked || s.Version!=1 || s.NetworkID=="" { t.Fatalf("unexpected snapshot: %+v",s) }
 if m.WatchID()!="watch-123" || m.FCMToken()!="fcm-secret" { t.Fatal("trimmed values not installed") }
 if _,err=m.ApplyPairing(code,"watch-123","fcm-secret",now.Add(2*time.Second)); !errors.Is(err,ErrPairingUnavailable) { t.Fatalf("code not consumed: %v",err) }
}

func TestPairingExpiresAndLocksAfterFiveFailures(t *testing.T) {
 now:=time.Now(); m:=NewManager(); code,_,err:=m.NewPairingCode(now); if err!=nil { t.Fatal(err) }
 if _,err=m.ApplyPairing(code,"watch","token",now.Add(PairingCodeTTL)); !errors.Is(err,ErrPairingUnavailable) { t.Fatalf("expected expiry, got %v",err) }
 _,_,err=m.NewPairingCode(now); if err!=nil { t.Fatal(err) }
 for i:=0;i<MaxPairingAttempts;i++ { _,err=m.ApplyPairing("00000000","watch","token",now.Add(time.Second)) }
 if !errors.Is(err,ErrPairingLocked) { t.Fatalf("expected lock, got %v",err) }
}

func TestNetworkIDStableAcrossTokenRotation(t *testing.T) {
 m:=NewManager(); first,err:=m.replace("same-watch","token-one",time.Now()); if err!=nil { t.Fatal(err) }
 second,err:=m.replace("same-watch","token-two",time.Now().Add(time.Second)); if err!=nil { t.Fatal(err) }
 if first.NetworkID!=second.NetworkID { t.Fatal("FCM rotation changed Watch-ID namespace") }
 if second.Version!=first.Version+1 || m.FCMToken()!="token-two" { t.Fatal("replacement did not advance version and token") }
}

func TestNetworkIDChangesWithWatchID(t *testing.T) {
 m:=NewManager(); first,err:=m.replace("watch-one","secret-token",time.Now()); if err!=nil { t.Fatal(err) }
 second,err:=m.replace("watch-two","secret-token",time.Now().Add(time.Second)); if err!=nil { t.Fatal(err) }
 if first.NetworkID==second.NetworkID { t.Fatal("different Watch IDs produced same namespace") }
 if got:=m.Snapshot(); got.NetworkID!=second.NetworkID { t.Fatalf("unexpected snapshot: %+v",got) }
}
