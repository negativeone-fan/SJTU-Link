#!/bin/sh
set -eu
umask 077
cd "$(dirname "$0")/.."
export GOWORK=off GOENV=off GOPROXY=off GOTOOLCHAIN=local CGO_ENABLED=0
case " $* " in *" -race "*) export CGO_ENABLED=1 ;; esac
tmp=$(mktemp -d "${TMPDIR:-/tmp}/sjtu-ike.XXXXXX")
trap 'rm -rf "$tmp"' EXIT
mkdir -p "$tmp/third_party"
cp go.mod go.sum "$tmp/"
cp -R internal "$tmp/"
cp -R third_party/swan "$tmp/third_party/"
cp offline/*.go.in "$tmp/"
cd "$tmp"
for f in *.go.in; do mv "$f" "internal/profile/${f%.in}"; done
# Substitute only the source of trusted roots in a disposable copy. Chain,
# hostname, transcript signature and TLS verification remain enabled.
for file in control/auth.go eap/peap/tls.go; do
 f=third_party/swan/$file
 test "$(grep -c 'x509.SystemCertPool()' "$f")" = 1
 sed 's/x509.SystemCertPool()/offlineRoots()/' "$f" > "$f.tmp"
 mv "$f.tmp" "$f"
 cat >> "$f" <<'GO'

var OfflineCA *x509.Certificate
func offlineRoots() (*x509.CertPool,error) {
 pool:=x509.NewCertPool()
 if OfflineCA!=nil {pool.AddCert(OfflineCA)}
 return pool,nil
}
GO
done
# Reuse only the two pure MSCHAPv2 primitives, fixed to fake fixture values.
cat >> third_party/swan/eap/mschapv2/mschapv2.go <<'GO'

func FixtureProof(peer,challenge [16]byte)([24]byte,string,error){
 u:=[]byte("offline"); const p="test-only"
 nt,err:=generateNTResponse(&peer,&challenge,u,p)
 if err!=nil{return nt,"",err}
 proof,err:=generateAuthenticatorResponse(&peer,&challenge,u,p,&nt)
 return nt,proof,err
}
GO
go test -mod=readonly -timeout=60s -count=1 -v ./internal/profile "$@"
